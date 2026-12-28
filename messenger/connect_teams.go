package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// The organizations of other servers this one shares channels with: listed with
// their channels (team.externalTeams.list), disconnected from every channel at
// once (team.externalTeams.disconnect) or from one
// (admin.conversations.disconnectShared), their people moved between posting
// only and inviting too (conversations.externalInvitePermissions.set); and
// whether someone of theirs is reachable by email
// (users.discoverableContacts.lookup). A server cut from a channel has its copy
// archived (channel.unshared), the history kept.

func (w *web) registerConnectTeams(api *slackapi.API) {
	api.Handle(teamExternalTeamsListMethod, reading(w.externalTeamsList))
	api.Handle(teamExternalTeamsDisconnectMethod, changing(w.externalTeamsDisconnect))
	api.Handle("admin.conversations.disconnectShared", changing(w.disconnectShared))
	api.Handle(conversationsExternalInvitePermissionsSetMethod, changing(w.externalInvitePermissions))
	api.Handle("users.discoverableContacts.lookup", reading(w.discoverableContacts))
}

// connectAdmin is a call's caller as an administrator of what is shared with
// other organizations. Anyone else, an app's bot too, is told
// restricted_action, the name these methods have for it in the Web API.
func (w *web) connectAdmin(ctx context.Context, call *slackapi.Call) (caller, error) {
	me, err := w.adminOf(ctx, call)
	return me, errorsAs(errorsAs(err, "not_an_admin", "restricted_action"), "user_is_restricted", "restricted_action")
}

func (w *web) externalTeamsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.connectAdmin(ctx, call)
	if err != nil {
		return nil, err
	}
	teams, err := me.data.ExternalTeams(ctx)
	if err != nil {
		return nil, err
	}
	status := arg(call, "connection_status_filter")
	organizations := []externalTeamWire{}
	for _, team := range teams {
		// A copy cut off from its host is shared no more: the invitation it
		// was taken by is revoked with it.
		counts, _, err := me.data.TeamChannels(ctx, me.workspace.Org, team.ID)
		if err != nil {
			return nil, err
		}
		state := "CONNECTED"
		if team.Ended != 0 {
			state = "DISCONNECTED"
		}
		if team.Waits {
			state = "IN_REVIEW"
		}
		if status != "" && status != state {
			continue
		}
		organization := externalTeamWire{TeamID: team.ID, TeamName: team.Name,
			PublicChannelCount: counts["public"], PrivateChannelCount: counts["private"],
			ConnectedWorkspaces: []connectedWorkspaceWire{{WorkspaceID: me.workspace.ID, WorkspaceName: me.workspace.Name}}, SlackConnectPrefs: map[string]any{},
			ConnectionStatus: state, LastActiveTimestamp: team.ConnectedAt}
		// Leafen's own: why a connection goes nowhere now (federation_plain.go).
		if stopped := w.stoppedWith(ctx, me.data, team.Server); stopped != "" && state != "DISCONNECTED" {
			organization.Stopped = stopped
		}
		organizations = append(organizations, organization)
	}
	return slackapi.Answer(externalTeamsAnswer{Organizations: organizations, TotalCount: len(organizations), Stopped: w.plainWith("")}), nil
}

// unshare cuts a server from a channel kept here: its invitations end, its
// people leave, and the server is told to archive its copy.
func (w *web) unshare(ctx context.Context, me caller, channel store.Channel, server, team string) error {
	if err := w.letGo(ctx, me, channel, server, team); err != nil {
		return err
	}
	w.outbox.put(serverTarget+server, map[string]any{"op": "channel.unshared", "channel": channel.ID})
	w.federation.send(server)
	return nil
}

// letGo ends a channel's sharing with a server here: its organization
// (team), or "" for the one there that shares it.
func (w *web) letGo(ctx context.Context, me caller, channel store.Channel, server, team string) error {
	if team == "" {
		var err error
		if team, err = me.data.TeamSharing(ctx, channel.PK, server); err != nil {
			return err
		}
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.Unshare(channel.PK, server, w.now()); err != nil {
			return err
		}
		return auditShared(writer, me, channel.PK, "external_shared_channel_disconnected", server, nil, w.now())
	}); err != nil {
		return err
	}
	// Direct messages with them are archived for everyone in them, their
	// history kept: nobody leaves them.
	if channel.Kind == "im" || channel.Kind == "mpim" {
		w.federation.forget()
		if channel.Archived {
			return nil
		}
		by := ""
		if me.user.PK == 0 {
			known, err := me.data.RemoteServerByID(ctx, server)
			if err != nil {
				return err
			}
			by = known.Name
		}
		return w.archiveBy(ctx, me, channel, true, by, true)
	}
	theirs, err := me.data.OwnIDs(ctx, server)
	if err != nil {
		return err
	}
	// One more of its people who waited on an approval waits no more.
	w.endShares(ctx, me)
	// The servers still sharing it hear each of them leave, as a copy keeps
	// its members by its host's word; the one let go hears of it whole.
	w.federation.forget()
	for here := range theirs {
		if pk, _, err := me.data.UserPK(ctx, here); err == nil {
			left := false
			_ = me.data.Write(ctx, func(writer *store.Writer) error {
				var failed error
				if left, failed = writer.Leave(channel.PK, pk); failed != nil || !left {
					return failed
				}
				return recordLeft(writer, channel.PK, pk, me.user.PK, w.now())
			})
			w.canvases.recheckPerson(pk)
			if left {
				w.federation.hear(realtime.Event{"type": "member_left_channel", "user": here, "channel": channel.ID,
					"channel_type": memberChannelType(channel.Kind), "team": me.workspace.ID})
			}
		}
	}
	still, _ := me.data.SharedServers(ctx, channel.PK)
	w.tellUnshared(ctx, me.data, channel, team, len(still) > 0)
	return nil
}

// unshareAll cuts every server from a channel about to be deleted, so none
// goes on with a copy that looks alive.
func (w *web) unshareAll(ctx context.Context, me caller, channel store.Channel) error {
	servers, err := me.data.SharedServers(ctx, channel.PK)
	if err != nil {
		return err
	}
	for _, server := range servers {
		if err := w.unshare(ctx, me, channel, server.ID, ""); err != nil {
			return err
		}
	}
	// Those that wait on an approval have a copy too.
	waiting, err := me.data.ConnectWaiting(ctx, "", channel.PK)
	if err != nil || len(waiting) == 0 {
		return err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		for _, one := range waiting {
			if err := writer.EndConnectWaiting(one.ID, w.now()); err != nil && !errors.Is(err, store.ErrMoved) {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	w.turnAway(ctx, me, waiting)
	return nil
}

func (w *web) externalTeamsDisconnect(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.connectAdmin(ctx, call)
	if err != nil {
		return nil, err
	}
	team := arg(call, "target_team")
	teams, err := me.data.ExternalTeams(ctx)
	if err != nil {
		return nil, err
	}
	server, name := "", ""
	for _, one := range teams {
		if one.ID == team {
			server, name = one.Server, one.Name
		}
	}
	if server == "" {
		return nil, slackapi.Refuse("invalid_target_team")
	}
	_, pks, err := me.data.TeamChannels(ctx, me.workspace.Org, team)
	if err != nil {
		return nil, err
	}
	for _, pk := range pks {
		if channel, err := me.data.ChannelByPK(ctx, me.user.PK, pk); err == nil {
			if host, _ := me.data.HostOf(ctx, pk); host == "" {
				if err := w.unshare(ctx, me, channel, server, team); err != nil {
					return nil, err
				}
			} else {
				// A copy of theirs here is kept as it was, archived and
				// frozen, and its host sends it nothing more.
				_ = w.freezeCopy(ctx, me, channel, "")
				w.outbox.put(serverTarget+host, map[string]any{"op": "channel.left", "channel": channel.ID})
				w.federation.send(host)
			}
		}
	}
	waiting, err := me.data.ConnectWaiting(ctx, server, 0)
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.EndTeam(team, w.now()); err != nil {
			return err
		}
		return w.audit(writer, me, "external_organization_disconnected", placeEntity(me.workspace), map[string]any{"organization": map[string]any{"id": team, "name": name}})
	}); err != nil {
		return nil, err
	}
	// What waited on an approval, here or there, is over.
	w.turnAway(ctx, me, waiting)
	if err := w.putCopiesAway(ctx, me, server, ""); err != nil {
		return nil, err
	}
	// The other side is cut off too, after what it was told of each channel.
	w.outbox.put(serverTarget+server, map[string]any{"op": "team.disconnected"})
	w.federation.send(server)
	w.canvases.recheckPasses(server)
	w.forgetProfiles(ctx, me.data, server)
	return slackapi.Result{}, nil
}

// takeTeamCut is a server's word that its organization disconnected from
// this one: disconnecting ends it for both, so its organizations are
// disconnected here too, until a new invitation connects them again. What it
// kept of each channel it told before, but for those that waited on an
// approval: their copies are put away here.
func (w *web) takeTeamCut(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, _ []byte) (map[string]any, error) {
	server := "S" + strings.ToUpper(fingerprint(key))
	teams, err := data.ExternalTeams(ctx)
	if err != nil {
		return nil, err
	}
	name := ""
	for _, team := range teams {
		// One not connected may wait on an approval here: that is over too.
		if team.Server == server && (team.Ended == 0 || team.Waits) {
			name = team.Name
			if err := data.Write(ctx, func(writer *store.Writer) error { return writer.TeamCutThere(team.ID, w.now()) }); err != nil {
				return nil, err
			}
		}
	}
	w.canvases.recheckPasses(server)
	w.forgetProfiles(ctx, data, server)
	me := caller{data: data}
	if err := w.putCopiesAway(ctx, me, server, name); err != nil {
		return nil, err
	}
	if workspaces, err := data.Workspaces(ctx); err == nil && len(workspaces) > 0 {
		me.workspace = workspaces[0]
		w.endShares(ctx, me)
	}
	return map[string]any{}, nil
}

// takeLeft is a server's word that its organization ended its copy of a
// channel kept here: the channel is shared with it no more.
func (w *web) takeLeft(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	channel, server, ok, err := w.sharedWith(ctx, data, key, body, &struct{}{})
	if err != nil || !ok {
		return map[string]any{}, err
	}
	me := caller{data: data, workspace: store.Workspace{ID: firstWorkspace(channel), Org: channel.Org}}
	return map[string]any{}, w.letGo(ctx, me, channel, server, "")
}

// takeMemberLeft is a server's word that one of its people is in their copy
// of a channel kept here no more.
func (w *web) takeMemberLeft(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var told struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
		// Quiet is one taken out of their workspace there, or of its channels, whom
		// no line says left; their place is kept for when they are back.
		Quiet bool `json:"quiet"`
	}
	channel, server, ok, err := w.sharedWith(ctx, data, key, body, &told)
	if err != nil || !ok {
		return map[string]any{}, err
	}
	user, err := data.RemoteUserOf(ctx, server, told.User.ID)
	if err != nil {
		return map[string]any{}, nil
	}
	me := caller{data: data, workspace: store.Workspace{ID: firstWorkspace(channel), Org: channel.Org}, remote: server}
	err = w.takeOutBy(ctx, me, channel, store.Person{PK: user.PK, ID: user.ID}, told.Quiet)
	if refusal := (*slackapi.Error)(nil); err != nil && !asRefusal(err, &refusal) {
		return nil, err
	}
	return map[string]any{}, nil
}

// sharedWith is the channel kept here a server's word names, where it is
// shared with that server.
func (w *web) sharedWith(ctx context.Context, data *store.Store, key ed25519.PublicKey, body []byte, into any) (store.Channel, string, bool, error) {
	channel, server, shared, err := w.sharedBefore(ctx, data, key, body, into)
	if err != nil || !shared {
		return channel, server, shared, err
	}
	keeper, err := data.HostOf(ctx, channel.PK)
	return channel, server, err == nil && keeper == "", err
}

// sharedBefore is one shared with that server as this one opened it, though
// another that opened it too may keep it since (connect_openings.go).
func (w *web) sharedBefore(ctx context.Context, data *store.Store, key ed25519.PublicKey, body []byte, into any) (store.Channel, string, bool, error) {
	var told struct {
		Channel string `json:"channel"`
	}
	if json.Unmarshal(body, &told) != nil || json.Unmarshal(body, into) != nil {
		return store.Channel{}, "", false, slackapi.Refuse("invalid_arguments")
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	pk, err := data.ConversationPK(ctx, told.Channel)
	if err != nil {
		return store.Channel{}, server, false, nil
	}
	shared, err := data.SharedServers(ctx, pk)
	if err != nil || !slices.ContainsFunc(shared, func(one store.RemoteServer) bool { return one.ID == server }) {
		return store.Channel{}, server, false, err
	}
	channel, err := data.ChannelByPK(ctx, 0, pk)
	return channel, server, err == nil, err
}

func (w *web) disconnectShared(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	pk, err := me.data.ConversationPK(ctx, arg(call, "channel_id"))
	if err != nil {
		return nil, slackapi.Refuse("channel_not_found")
	}
	channel, err := me.data.ChannelByPK(ctx, me.user.PK, pk)
	if err != nil || channel.Org != me.workspace.Org {
		return nil, slackapi.Refuse("channel_not_found")
	}
	if host, _ := me.data.HostOf(ctx, pk); host != "" {
		// Another organization's channel: this one takes itself off it — its
		// copy here kept archived, frozen —, never its host.
		if leaving := listed(call, "leaving_team_ids"); len(leaving) != 1 || leaving[0] != me.workspace.ID || channel.Frozen {
			return nil, slackapi.Refuse("cannot_kick_home_team")
		}
		if err := w.freezeCopy(ctx, me, channel, ""); err != nil {
			return nil, err
		}
		w.outbox.put(serverTarget+host, map[string]any{"op": "channel.left", "channel": channel.ID})
		w.federation.send(host)
		return slackapi.Result{}, nil
	}
	servers, err := me.data.SharedServers(ctx, pk)
	if err != nil {
		return nil, err
	}
	if len(servers) == 0 {
		return nil, slackapi.Refuse("no_teams_to_disconnect")
	}
	leaving := listed(call, "leaving_team_ids")
	if len(leaving) > 1 {
		return nil, slackapi.Refuse("leaving_team_required")
	}
	teams, err := me.data.ExternalTeams(ctx)
	if err != nil {
		return nil, err
	}
	for _, server := range servers {
		team := ""
		for _, one := range teams {
			if one.Server == server.ID {
				team = one.ID
			}
		}
		if len(leaving) == 1 && leaving[0] != team {
			continue
		}
		if err := w.unshare(ctx, me, channel, server.ID, team); err != nil {
			return nil, err
		}
	}
	return slackapi.Result{}, nil
}

func (w *web) externalInvitePermissions(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.connectAdmin(ctx, call)
	if err != nil {
		return nil, err
	}
	action := arg(call, "action")
	if action != "upgrade" && action != "downgrade" {
		return nil, slackapi.Refuse("invalid_action")
	}
	pk, err := me.data.ConversationPK(ctx, arg(call, "channel"))
	if err != nil {
		return nil, slackapi.Refuse("channel_not_found")
	}
	channel, err := me.data.ChannelByPK(ctx, 0, pk)
	if err != nil {
		return nil, err
	}
	// What another organization may do in it is decided as sharing it is.
	if err := refuseDeciding(ctx, me, channel); err != nil {
		return nil, err
	}
	teams, err := me.data.ExternalTeams(ctx)
	if err != nil {
		return nil, err
	}
	server := ""
	for _, one := range teams {
		if one.ID == arg(call, "target_team") {
			server = one.Server
		}
	}
	if server == "" {
		return nil, slackapi.Refuse("invalid_target_team")
	}
	var changed int64
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		if changed, err = writer.SetInviteLimited(pk, server, action == "downgrade"); err != nil || changed == 0 {
			return err
		}
		return auditShared(writer, me, pk, "external_shared_channel_permission_changed", server, map[string]any{"new_value": action}, w.now())
	}); err != nil {
		return nil, err
	}
	if changed == 0 {
		return nil, slackapi.Refuse("invalid_target_team")
	}
	w.federation.tellNobodyMore(ctx, me.data, server, channel.ID)
	return slackapi.Result{}, nil
}

func (w *web) discoverableContacts(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	email := strings.TrimSpace(arg(call, "email"))
	if email == "" || len(email) > 254 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	found, err := me.data.AcceptedBy(ctx, me.workspace.Org, email)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"is_discoverable": found}, nil
}

// takeUnshared is a host's word that this server was cut from a channel:
// the copy here is archived, its history kept.
func (w *web) takeUnshared(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var told struct {
		Channel string `json:"channel"`
	}
	if err := json.Unmarshal(body, &told); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	pk, err := data.ConversationPK(ctx, told.Channel)
	if err != nil {
		return map[string]any{}, nil
	}
	host, err := data.HostOf(ctx, pk)
	if err != nil || host != "S"+strings.ToUpper(fingerprint(key)) {
		return nil, slackapi.Refuse("not_host")
	}
	channel, err := data.ChannelByPK(ctx, 0, pk)
	if err != nil || channel.Frozen {
		return map[string]any{}, nil
	}
	// Its line says which organization did it.
	me := caller{data: data, workspace: store.Workspace{ID: firstWorkspace(channel), Org: channel.Org}}
	known, err := data.RemoteServerByID(ctx, host)
	if err != nil {
		return nil, err
	}
	return map[string]any{}, w.freezeCopy(ctx, me, channel, known.Name)
}
