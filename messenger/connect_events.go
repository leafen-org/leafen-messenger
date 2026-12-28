package messenger

import (
	"context"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What apps hear of a channel shared with another organization, as Slack's
// Events API tells it: what became of an invitation to it, with who sent it
// and who answered (shared_channel_invite_*), and the channel shared or
// shared no more (channel_shared, channel_unshared), on either server. What
// this server doesn't know of another's organization or person — when it was
// made, their address — is left out, not made up.

// tellInvite tells the apps of the channel's workspace what became of an
// invitation. Who asked for one to be sent (requested) is told with the
// channel's fields beside it too: both ways are documented.
func (w *web) tellInvite(ctx context.Context, data *store.Store, id, kind string, more map[string]any) {
	invite, err := data.ConnectInviteByID(ctx, id)
	if err != nil {
		return
	}
	channel, err := data.ChannelByPK(ctx, 0, invite.Conversation)
	if err != nil {
		return
	}
	shown := connectChannelSaid(channel.ID, channel.Name, channel.Kind == "private")
	event := realtime.Event{"type": kind, "channel": shown, "teams_in_channel": w.teamsSaid(ctx, data, channel), placesKey: channel.Workspaces}
	if kind == "shared_channel_invite_requested" {
		shown["date_created"] = channel.CreatedAt
		event["event_type"], event["channel_id"], event["channel_name"] = "slack#/events/"+kind, channel.ID, channel.Name
		event["channel_type"], event["channel_date_created"] = channel.Kind, channel.CreatedAt
	} else {
		event["invite"] = w.inviteSaid(ctx, data, channel, invite)
	}
	for name, value := range more {
		event[name] = value
	}
	w.apps.hear(event)
}

// tellDMAccepted tells the apps of the workspace of whoever sent it that an
// invitation to direct messages was taken, as one to a channel (is_im). The two
// alone see what they have, so only an app that acts for its sender hears it.
func (w *web) tellDMAccepted(ctx context.Context, data *store.Store, invite store.DMInvite, taker int64, team string) {
	channel, err := data.ChannelByPK(ctx, 0, invite.Conversation)
	if err != nil {
		return
	}
	place, err := workspaceNamed(ctx, data, invite.Workspace)
	if err != nil {
		return
	}
	said := map[string]any{"id": invite.ID, "date_created": invite.CreatedAt, "date_invalid": 0, "recipient_email": invite.Email, "inviting_team": w.teamSaid(ctx, data, place)}
	if by, err := personAt(ctx, data, place, invite.InvitedBy); err == nil {
		said["inviting_user"] = w.personSaid(ctx, data, place, by, "")
	}
	event := realtime.Event{"type": "shared_channel_invite_accepted", "channel": map[string]any{"id": channel.ID, "name": "", "is_private": true, "is_im": true}, "invite": said,
		"approval_required": false, placesKey: []string{place.ID}}
	teams := []map[string]any{w.teamSaid(ctx, data, place)}
	if others, err := data.TeamsOn(ctx, channel.PK); err == nil {
		for _, other := range others {
			teams = append(teams, otherTeamSaid(other.ID, other.Name))
		}
	}
	event["teams_in_channel"] = teams
	if person, err := personAt(ctx, data, place, taker); err == nil {
		event["accepting_user"] = w.personSaid(ctx, data, place, person, team)
	}
	w.apps.hear(event)
}

// inviteSaid is an invitation sent from here as those events tell it.
func (w *web) inviteSaid(ctx context.Context, data *store.Store, channel store.Channel, invite store.ConnectInvite) map[string]any {
	said := map[string]any{"id": invite.ID, "date_created": invite.CreatedAt, "date_invalid": inviteEnds(invite)}
	if by, place, err := w.inviterOf(ctx, data, channel, invite); err == nil {
		said["inviting_team"], said["inviting_user"] = w.teamSaid(ctx, data, place), w.personSaid(ctx, data, place, by, "")
	}
	if invite.Email != "" {
		said["recipient_email"] = invite.Email
	}
	if invite.Invitee != 0 {
		if asked, err := personAt(ctx, data, store.Workspace{Org: channel.Org}, invite.Invitee); err == nil {
			said["recipient_user_id"] = asked.ID
		}
	}
	return said
}

// inviterOf is who sent an invitation, and the workspace they sent it as
// someone of; one here no more, the channel's.
func (w *web) inviterOf(ctx context.Context, data *store.Store, channel store.Channel, invite store.ConnectInvite) (store.Person, store.Workspace, error) {
	id := firstWorkspace(channel)
	if by, err := w.callerOfConversation(ctx, data, invite); err == nil {
		id = by.workspace.ID
	}
	place, err := workspaceNamed(ctx, data, id)
	if err != nil {
		return store.Person{}, place, err
	}
	by, err := personAt(ctx, data, place, invite.InvitedBy)
	return by, place, err
}

// personAt is someone as a workspace knows them, by their row.
func personAt(ctx context.Context, data *store.Store, place store.Workspace, user int64) (store.Person, error) {
	people, err := data.PeopleByPK(ctx, place, []int64{user})
	if err != nil {
		return store.Person{}, err
	}
	person, known := people[user]
	if !known {
		return person, store.ErrNotFound
	}
	return person, nil
}

// workspaceNamed is a workspace here by its ID.
func workspaceNamed(ctx context.Context, data *store.Store, id string) (store.Workspace, error) {
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return store.Workspace{}, err
	}
	for _, one := range workspaces {
		if one.ID == id {
			return one, nil
		}
	}
	return store.Workspace{}, store.ErrNotFound
}

func connectChannelSaid(id, name string, private bool) map[string]any {
	return map[string]any{"id": id, "name": name, "is_private": private, "is_im": false}
}

// teamsSaid are the organizations in a channel: this server's workspaces it
// is in, then the others it is shared with.
func (w *web) teamsSaid(ctx context.Context, data *store.Store, channel store.Channel) []map[string]any {
	teams := []map[string]any{}
	for _, id := range w.channelPlaces(ctx, caller{data: data, workspace: store.Workspace{Org: channel.Org}}, channel) {
		if place, err := workspaceNamed(ctx, data, id); err == nil {
			teams = append(teams, w.teamSaid(ctx, data, place))
		}
	}
	others, err := data.TeamsOn(ctx, channel.PK)
	if err != nil {
		return teams
	}
	for _, other := range others {
		teams = append(teams, otherTeamSaid(other.ID, other.Name))
	}
	return teams
}

// teamSaid is a workspace here as those events tell it.
func (w *web) teamSaid(ctx context.Context, data *store.Store, place store.Workspace) map[string]any {
	said := map[string]any{"id": place.ID, "name": place.Name, "domain": place.Domain, "icon": slackapi.Fields(teamIcon(place)), "is_verified": false}
	if made, err := data.WorkspaceMade(ctx, place.ID); err == nil {
		said["date_created"] = made
	}
	return said
}

// otherTeamSaid is another server's organization as those events tell it.
func otherTeamSaid(id, name string) map[string]any {
	return map[string]any{"id": id, "name": name, "domain": "", "icon": slackapi.Fields(teamIconWire{ImageDefault: true}), "is_verified": false}
}

// connectProfileFields are what those events tell of a profile: an app needs
// no scope to hear them, so no more than is documented of one.
var connectProfileFields = strings.Fields("real_name real_name_normalized display_name display_name_normalized team avatar_hash email image_24 image_32 image_48 image_72 image_192 image_512")

// personSaid is someone as those events tell them, in a workspace; of
// another organization (team), as they are known here. Their address goes
// only to an app that may read addresses (addressesTold).
func (w *web) personSaid(ctx context.Context, data *store.Store, place store.Workspace, person store.Person, team string) map[string]any {
	record := ofTeam(userRecord(place, person), team)
	whole, profile := slackapi.Fields(record.Profile), map[string]any{}
	for _, name := range connectProfileFields {
		if value, said := whole[name]; said {
			profile[name] = value
		}
	}
	said := map[string]any{"id": record.ID, "team_id": record.TeamID, "name": record.Name, "profile": profile}
	changed := person.Bot.Updated
	if person.Kind != "bot" {
		changed, _ = data.ProfileChanged(ctx, place.Org, person.PK)
	}
	if changed != 0 {
		said["updated"] = changed
	}
	return said
}

// callerSaid is whoever calls as those events tell them; as the one who asks
// for an invitation (asks), with what is documented of an actor beside it.
func (w *web) callerSaid(ctx context.Context, me caller, asks bool) map[string]any {
	person, err := personAt(ctx, me.data, me.workspace, me.user.PK)
	if err != nil {
		return map[string]any{"id": me.user.ID, "team_id": me.workspace.ID}
	}
	said := w.personSaid(ctx, me.data, me.workspace, person, "")
	if asks {
		said["is_bot"], said["timezone"] = person.Kind == "bot", userRecord(me.workspace, person).TZ
		said["real_name"], said["display_name"] = person.RealName, person.DisplayName
	}
	return said
}

// tellReceived tells an app's bot, invited by name from another server, of
// the invitation: its app alone, where it is installed (the channel is the
// other server's, of no workspace here).
func (w *web) tellReceived(ctx context.Context, data *store.Store, bot int64, server string, told directInvite) {
	inviter := store.Person{ID: told.Inviter.ID, Kind: "remote", RealName: store.RemoteName(told.Inviter.Name)}
	places := w.homeOf(ctx, data, bot)
	place := store.Workspace{}
	if len(places) > 0 {
		place, _ = workspaceNamed(ctx, data, places[0])
	}
	// Met here before, by the ID and the face they are known by here.
	if known, err := data.RemoteUserOf(ctx, server, told.Inviter.ID); err == nil {
		if met, err := personAt(ctx, data, place, known.PK); err == nil {
			inviter = met
		}
	}
	w.apps.hear(realtime.Event{"type": "shared_channel_invite_received", "channel": connectChannelSaid(told.Channel.ID, store.RemoteName(told.Channel.Name), told.Channel.Private),
		"invite": map[string]any{"id": told.Invite, "date_created": w.now().Unix(), "date_invalid": told.Expires, "inviting_team": otherTeamSaid(told.Team.ID, store.RemoteName(told.Team.Name)),
			"inviting_user": w.personSaid(ctx, data, place, inviter, told.Team.ID), "recipient_user_id": told.User},
		placesKey: places, selfKey: told.User})
}

// tellShared tells of a channel an organization was connected in: of one
// kept here, the other's; of a copy, its host's.
func (w *web) tellShared(ctx context.Context, data *store.Store, channel store.Channel, team string) {
	w.tellChannel(ctx, caller{data: data}, channel, sharingEvent(channel, realtime.Event{"type": "channel_shared", "connected_team_id": team, "channel": channel.ID}))
}

// tellUnshared tells of a channel an organization is no longer connected in,
// the same; still says whether others are.
func (w *web) tellUnshared(ctx context.Context, data *store.Store, channel store.Channel, team string, still bool) {
	w.tellChannel(ctx, caller{data: data}, channel, sharingEvent(channel,
		realtime.Event{"type": "channel_unshared", "previously_connected_team_id": team, "channel": channel.ID, "is_ext_shared": still}))
}

// sharingEvent is a channel shared, or no more, as the apps hear it: a private
// channel's by the scope that reads private channels, as everything of one.
func sharingEvent(channel store.Channel, event realtime.Event) realtime.Event {
	if channel.Kind == "private" {
		event[scopeKey] = "groups:read"
	}
	return event
}
