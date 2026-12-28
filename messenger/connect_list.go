package messenger

import (
	"context"
	"encoding/json"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// The invitations to share a channel with another organization, as the
// directory's "초대" tab and Slack's conversations.listConnectInvites list
// them: those sent here — by email, or a share link — and those taken here.

// inviteObject is an invitation as listConnectInvites says it.
func (w *web) inviteObject(ctx context.Context, me caller, invite store.ConnectInvite) connectInviteWire {
	channel, _ := me.data.ChannelByPK(ctx, me.user.PK, invite.Conversation)
	people, _ := me.data.PeopleByPK(ctx, me.workspace, []int64{invite.InvitedBy})
	inviter := connectUserWire{ID: people[invite.InvitedBy].ID, Name: people[invite.InvitedBy].RealName}
	// Who took it, as their server told it (the ID it keeps it by is the
	// two servers' own, and isn't said), and, of one taken here, who sent it.
	accepting, taken := connectAcceptanceWire{}, struct {
		Inviter connectUserWire `json:"inviting_user"`
	}{}
	if invite.Accepting != "" {
		_ = json.Unmarshal([]byte(invite.Accepting), &accepting)
		_ = json.Unmarshal([]byte(invite.Accepting), &taken)
	}
	if invite.Direction == "incoming" {
		// The one here is who took it.
		inviter = taken.Inviter
	}
	status := map[string]string{"pending": "sent", "accepted": "accepted", "approved": "approved", "declined": "declined", "revoked": "revoked"}[invite.Status]
	if invite.Requested == 1 && invite.Status == "pending" {
		status = "requested"
	}
	over, changed := inviteOver(invite, w.now()), max(invite.DecidedAt, invite.CreatedAt)
	// One that was taken stays so, though the sharing it began ended since.
	took, since := inviteTook(invite)
	if took {
		status, changed = "approved", since
	}
	// One says until when it is taken, and that it ran out.
	if over {
		status = "expired"
	}
	// A share link's secret is kept as a hash: it is given once, as it is made.
	// One no longer waiting — declined, revoked, taken — opens nothing, and
	// isn't given again.
	link := ""
	if private, err := w.identity(ctx, me.data); err == nil && invite.Direction == "outgoing" && invite.Status == "pending" && invite.Requested != 1 && !over && invite.Secret.Kept() {
		if secret, err := me.data.Unseal(invite.Secret); err == nil {
			link = inviteLink(w.issuer(), invite.ID, secret, private)
		}
	}
	// One taken here was the other organization's: its server's, as known.
	team := connectTeamWire{ID: me.workspace.ID, Name: me.workspace.Name}
	if teams, err := me.data.ExternalTeams(ctx); err == nil && invite.Direction == "incoming" {
		for _, one := range teams {
			if one.Server == invite.Server {
				team = connectTeamWire{ID: one.ID, Name: one.Name}
				break
			}
		}
	}
	im := false
	object := connectInviteWire{Direction: invite.Direction, Status: status, InviteType: "channel", DateLastUpdated: changed,
		Invite: connectInviteDetailWire{ID: invite.ID, DateCreated: invite.CreatedAt, InvitingTeam: &team, InvitingUser: &inviter,
			RecipientEmail: &invite.Email, Link: &link},
		Channel: &connectChannelWire{ID: channel.ID, Name: channel.Name, IsPrivate: channel.Kind == "private", IsIM: &im}}
	if invite.Direction == "outgoing" && invite.Status == "accepted" {
		object.MayDecide, _ = decidesSharing(ctx, me, channel)
	}
	// One sent by name says to whom, by the ID they have here.
	if invite.Invitee != 0 {
		if asked, err := personAt(ctx, me.data, me.workspace, invite.Invitee); err == nil {
			object.Invite.RecipientUserID = &asked.ID
		}
	}
	if invite.Status == "pending" || invite.ExpiresAt > 0 {
		object.Invite.DateExpire = inviteEnds(invite)
	}
	if accepting.AcceptingUser != nil {
		accepting.ApprovalStatus = map[string]string{"accepted": "pending_approval", "approved": "approved", "declined": "declined"}[object.Status]
		accepting.DateAccepted = changed
		object.Acceptances = []connectAcceptanceWire{accepting}
	}
	return object
}

func (w *web) listConnectInvites(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	// The Web API's method lists those still waiting; the directory's "초대"
	// tab lists every one, decided or turned off too (include_decided, ours).
	invites, err := me.data.ConnectInvites(ctx, me.workspace.Org, !flag(call, "include_decided"))
	if err != nil {
		return nil, err
	}
	listed := []connectInviteWire{}
	for _, invite := range invites {
		// One's own, and an administrator's every one. To the Web API one
		// waiting on its administrators is a request, not yet an invitation,
		// and one run out waits on nothing: the tab lists both.
		if !flag(call, "include_decided") && (invite.Requested == 1 || inviteOver(invite, w.now())) {
			continue
		}
		// Direct messages shared with another server are no invitation.
		if channel, err := me.data.ChannelByPK(ctx, me.user.PK, invite.Conversation); err == nil && channel.Kind == "im" {
			continue
		}
		if invite.InvitedBy == me.user.PK || w.isAdminCaller(ctx, me) {
			listed = append(listed, w.inviteObject(ctx, me, invite))
		}
	}
	listed = append(listed, w.incomingObjects(ctx, me, w.isAdminCaller(ctx, me), flag(call, "include_decided"))...)
	return slackapi.Answer(listConnectInvitesAnswer{Invites: listed}), nil
}
