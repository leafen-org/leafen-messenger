package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Inviting someone of an organization already connected, by name: no link —
// their server is sent the invitation (invite.direct), it waits among their
// invitations (listConnectInvites' incoming) and they accept it there by its
// ID; an app's bot invited so hears of it (shared_channel_invite_received).

// inviteByName invites a person of another server, known here, to a channel.
func (w *web) inviteByName(ctx context.Context, me caller, channel store.Channel, who string, call *slackapi.Call) (slackapi.Result, error) {
	if _, _, err := me.data.RemotePerson(ctx, who); err != nil {
		return nil, slackapi.Refuse("user_not_found")
	}
	invitee, _, err := me.data.UserPK(ctx, who)
	if err != nil {
		return nil, slackapi.Refuse("user_not_found")
	}
	// Sent to their own server, though another introduced them; never to one
	// of an organization connected no more.
	home, theirs, err := w.reachHome(ctx, me, invitee)
	if err != nil {
		return nil, err
	}
	sealed, err := me.data.Seal(newSecret("", 16))
	if err != nil {
		return nil, err
	}
	made := w.now()
	invite := store.ConnectInvite{ID: newSecret("I", 8), Conversation: channel.PK, Server: home.ID, InvitedBy: me.user.PK, Status: "pending", CreatedAt: made.Unix(),
		MadeMs: made.UnixMilli(), Secret: sealed, Limited: postsOnly(call), Direction: "outgoing", Note: strings.TrimSpace(arg(call, "message")), Invitee: invitee}
	if invite.Requested, err = w.asksFirst(ctx, me, channel); err != nil {
		return nil, err
	}
	// Made ready before it is kept: one that can't be sent leaves none.
	job, err := w.directJob(ctx, me, channel, invite, theirs)
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.AddConnectInvite(invite); err != nil {
			return err
		}
		return auditShared(writer, me, channel.PK, "external_shared_channel_invite_created", home.ID, nil, w.now())
	}); err != nil {
		return nil, err
	}
	if invite.Requested == 1 {
		w.tellAsked(ctx, me, invite, map[string]any{"invite_id": invite.ID, "user_id": who})
		return slackapi.Answer(inviteSharedAnswer{InviteID: invite.ID, Requested: true}), nil
	}
	w.sendDirect(me.data, home.ID, job)
	return slackapi.Answer(inviteSharedAnswer{InviteID: invite.ID}), nil
}

// asksFirst is what an invitation of the caller's to a channel begins as:
// waiting on its administrators (1), with nothing sent yet, where a workspace
// it is in has them look at a member's first; else nothing to wait for.
func (w *web) asksFirst(ctx context.Context, me caller, channel store.Channel) (int, error) {
	set, err := sharingOf(ctx, me.data, channel)
	if err != nil || !set.ConnectRequests {
		return 0, err
	}
	if decides, err := decidesSharing(ctx, me, channel); err != nil || decides {
		return 0, err
	}
	return 1, nil
}

// tellAsked tells the workspace's administrators an invitation waits on them
// (askToShare), and its apps, and whom it is for.
func (w *web) tellAsked(ctx context.Context, me caller, invite store.ConnectInvite, target map[string]any) {
	w.tellInvite(ctx, me.data, invite.ID, "shared_channel_invite_requested", map[string]any{"actor": w.callerSaid(ctx, me, true),
		"is_external_limited": invite.Limited, "target_users": []map[string]any{target}})
	w.askToShare(ctx, me, invite)
}

// directJob is an invitation made by name as its person's server is sent it
// (sendDirect), by the ID they have there (theirs), as its inviter's (by).
func (w *web) directJob(ctx context.Context, by caller, channel store.Channel, invite store.ConnectInvite, theirs string) (map[string]any, error) {
	secret, err := by.data.Unseal(invite.Secret)
	if err != nil {
		return nil, err
	}
	return map[string]any{"op": "invite.direct", "invite_id": invite.ID, "secret": secret, "user": theirs, "message": invite.Note, "expires": w.now().Add(shareLinkLife).Unix(),
		"channel":       sharedName(channel),
		"inviting_team": map[string]any{"id": by.workspace.ID, "name": by.workspace.Name}, "inviting_user": map[string]any{"id": by.user.ID, "name": w.callerName(ctx, by)}}, nil
}

func (w *web) sendDirect(data *store.Store, server string, job map[string]any) {
	w.outbox.putSealed(data, serverTarget+server, job)
	w.federation.send(server)
}

// directInvite is an invitation of another server's to someone here by name:
// what it says of itself, and no more of it, is kept.
type directInvite struct {
	Invite  string `json:"invite_id"`
	Secret  string `json:"secret"`
	User    string `json:"user"`
	Channel struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Private bool   `json:"is_private"`
	} `json:"channel"`
	Team struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"inviting_team"`
	Inviter struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"inviting_user"`
	Note string `json:"message"`
	// Expires is until when its server lets it be taken, in Unix seconds; one of
	// before says none.
	Expires int64 `json:"expires"`
}

// takeDirect is an invitation of another server's to someone here by name.
func (w *web) takeDirect(ctx context.Context, data *store.Store, from string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	told := directInvite{}
	if err := json.Unmarshal(body, &told); err != nil || !store.RemoteInviteOK(told.Invite) || !store.RemoteInviteOK(told.Secret) || !store.RemoteIDOK(told.Channel.ID) {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	if theirs, err := data.TeamOf(ctx, told.Team.ID, server); err != nil || !theirs {
		return nil, errors.Join(err, slackapi.Refuse("not_connected"))
	}
	pk, kind, err := data.UserPK(ctx, told.User)
	if err != nil || kind == "remote" {
		return nil, slackapi.Refuse("user_not_found")
	}
	// A guest is sent none they couldn't answer; an app's bot hears of it.
	var where store.Workspace
	var ok bool
	if kind == "bot" {
		where, ok = w.personWorkspace(ctx, data, told.User)
	} else if where, ok, err = w.connectingWorkspace(ctx, data, told.User); err != nil {
		return nil, err
	}
	if ok {
		if set, err := settingsOf(ctx, data, where.ID); err != nil || !set.ConnectOn {
			return nil, slackapi.Refuse("restricted_action")
		}
	}
	if !store.RemoteIDOK(told.Inviter.ID) {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	// One whose sender they blocked never reaches them, and its sender isn't
	// told (connect_ignored.go).
	if blocked, err := blocksInviter(ctx, data, pk, server, told.Inviter.ID); err != nil || blocked {
		return map[string]any{}, err
	}
	about := map[string]any{"invite_id": told.Invite, "user": told.User,
		"channel":       map[string]any{"id": told.Channel.ID, "name": store.RemoteName(told.Channel.Name), "is_private": told.Channel.Private},
		"inviting_team": map[string]any{"id": told.Team.ID, "name": store.RemoteName(told.Team.Name)},
		"inviting_user": map[string]any{"id": told.Inviter.ID, "name": store.RemoteName(told.Inviter.Name)}}
	// Its note, no longer than one written here may be.
	if note := []rune(strings.TrimSpace(told.Note)); len(note) > 0 {
		about["message"] = string(note[:min(len(note), mostInviteNote)])
	}
	if told.Expires > 0 {
		about["date_expire"] = told.Expires
	}
	raw, _ := json.Marshal(about)
	came := w.now()
	secret, err := data.Seal(told.Secret)
	if err != nil {
		return nil, err
	}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		return writer.AddIncomingInvite(store.IncomingInvite{ID: told.Invite, Host: from, Server: server, Secret: secret, User: pk, About: string(raw),
			CreatedAt: came.Unix(), MadeMs: came.UnixMilli()})
	}); err != nil {
		return nil, err
	}
	// Taken at once where the workspace says so and asks no approval.
	if workspace, ok := w.personWorkspace(ctx, data, told.User); ok && kind != "bot" {
		if set, err := settingsOf(ctx, data, workspace.ID); err == nil && set.ConnectAutoAccept && !set.ConnectApproval {
			guard.Go("shared channel taken at once", func() { w.autoAccept(workspace.ID, pk, told.Invite, set.ConnectAutoPrivate) })
			return map[string]any{}, nil
		}
	}
	// An app's bot hears of it; a person sees it among their invitations.
	if kind == "bot" {
		w.tellReceived(ctx, data, pk, server, told)
	} else if accounts, err := data.AccountsOf(ctx, []int64{pk}); err == nil {
		for _, account := range accounts {
			w.live.Send([]string{account}, inviteReceivedEvent(told.Invite))
		}
	}
	return map[string]any{}, nil
}

// incomingObjects are the invitations other servers sent to people here,
// as listConnectInvites says them: with those that ran out (over), or not.
func (w *web) incomingObjects(ctx context.Context, me caller, all, over bool) []connectInviteWire {
	// A guest or a frontline member may answer none (connectingWorkspace), so
	// is shown none, those sent before they were one too.
	if !all {
		person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
		if err != nil || isGuest(person.Role) || keptFromConnect(ctx, me.data, me.workspace.Org, me.user.PK) != nil {
			return nil
		}
	}
	invites, err := me.data.IncomingInvites(ctx, me.user.PK, all)
	if err != nil {
		return nil
	}
	listed := []connectInviteWire{}
	for _, one := range invites {
		// What its server told of it as it came (takeDirect).
		var about struct {
			Channel      *connectChannelWire `json:"channel"`
			InvitingTeam *connectTeamWire    `json:"inviting_team"`
			InvitingUser *connectUserWire    `json:"inviting_user"`
			Message      string              `json:"message"`
			Expires      int64               `json:"date_expire"`
		}
		_ = json.Unmarshal([]byte(one.About), &about)
		status := "sent"
		if about.Expires > 0 && w.now().Unix() >= about.Expires {
			if status = "expired"; !over {
				continue
			}
		}
		people, _ := me.data.PeopleByPK(ctx, me.workspace, []int64{one.User})
		recipient := people[one.User].ID
		listed = append(listed, connectInviteWire{Direction: "incoming", Status: status, InviteType: "channel", DateLastUpdated: one.CreatedAt,
			Invite: connectInviteDetailWire{ID: one.ID, DateCreated: one.CreatedAt, DateExpire: about.Expires, InvitingTeam: about.InvitingTeam, InvitingUser: about.InvitingUser,
				RecipientUserID: &recipient, Message: &about.Message}, Channel: about.Channel})
	}
	return listed
}

// inviteReceivedEvent tells one an invitation of another organization's
// waits among theirs.
func inviteReceivedEvent(invite string) realtime.Event {
	return realtime.Event(slackapi.Fields(connectInviteReceivedEventWire{Type: connectInviteReceivedEvent, InviteID: invite}))
}

// autoAccept takes an invitation for its person, once the server that sent
// it has its answer.
func (w *web) autoAccept(workspace string, user int64, invite string, private bool) {
	ctx := context.Background()
	data := w.service.Data()
	if data == nil {
		return
	}
	me, err := w.callerOf(ctx, data, workspace, user)
	if err != nil {
		return
	}
	args := map[string]any{"invite_id": invite}
	if private {
		args["is_private"] = "true"
	}
	if _, err := w.api.Do(ctx, conversationsAcceptSharedInviteMethod, me, w.origin(), args); err != nil {
		// It waits among their invitations, for them to take: under another
		// name, for one.
		w.live.Send([]string{me.account.UserID}, inviteReceivedEvent(invite))
	}
}
