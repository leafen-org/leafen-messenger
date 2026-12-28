package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"strings"

	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// An invitation its host's administrators approve first (the workspace's
// slack_connect_approval_required): accepted, it waits; approved, its
// person comes into the channel and their server is sent it; declined,
// their server's copy is archived. The apps hear of each.

func (w *web) registerConnectApproval(api *slackapi.API) {
	api.Handle(conversationsApproveSharedInviteMethod, changing(w.decideSharedInvite(true)))
	api.Handle(conversationsDeclineSharedInviteMethod, changing(w.decideSharedInvite(false)))
	api.Handle(conversationsRequestSharedInviteListMethod, reading(w.inviteRequestsList))
	api.Handle(conversationsRequestSharedInviteApproveMethod, changing(w.decideInviteRequest(true)))
	api.Handle(conversationsRequestSharedInviteDenyMethod, changing(w.decideInviteRequest(false)))
}

// inviteRequestsList are a member's invitations waiting on the workspace's
// administrators (the Web API's invite requests), and, asked, those decided.
func (w *web) inviteRequestsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.connectAdmin(ctx, call)
	if err != nil {
		return nil, err
	}
	requests, err := me.data.ConnectRequests(ctx, me.workspace.Org, flag(call, "include_approved"), flag(call, "include_denied"))
	if err != nil {
		return nil, err
	}
	who := arg(call, "user_id")
	listed := []connectInviteRequestWire{}
	for _, one := range requests {
		people, _ := me.data.PeopleByPK(ctx, me.workspace, []int64{one.InvitedBy, one.Invitee})
		if who != "" && people[one.InvitedBy].ID != who {
			continue
		}
		// Those the caller decides on: the others' are other administrators'.
		channel, err := me.data.ChannelByPK(ctx, 0, one.Conversation)
		if err != nil {
			return nil, err
		}
		if decides, err := decidesSharing(ctx, me, channel); err != nil {
			return nil, err
		} else if !decides {
			continue
		}
		im := false
		item := connectInviteRequestWire{ID: one.ID, DateCreated: one.CreatedAt, DateLastUpdated: max(one.CreatedAt, one.DecidedAt),
			InvitingTeam: connectTeamWire{ID: me.workspace.ID, Name: me.workspace.Name}, InvitingUser: connectUserWire{ID: people[one.InvitedBy].ID, Name: people[one.InvitedBy].RealName},
			IsExternalLimited: one.Limited, RecipientEmail: one.Email, TargetUser: connectTargetUserWire{RecipientEmail: &one.Email},
			Channel: connectChannelWire{ID: channel.ID, Name: channel.Name, IsPrivate: channel.Kind == "private", IsIM: &im, DateCreated: channel.CreatedAt}}
		if asked, named := people[one.Invitee]; named && one.Invitee != 0 {
			item.TargetUser = connectTargetUserWire{ID: asked.ID, Name: asked.Name()}
		}
		if one.Requested == 3 {
			item.DateDenied = one.DecidedAt
		}
		listed = append(listed, item)
	}
	return slackapi.Answer(inviteRequestsListAnswer{InviteRequests: listed}), nil
}

// decideInviteRequest approves an invite request — its link becomes the
// inviter's, listed among their invitations — or denies it.
func (w *web) decideInviteRequest(approve bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.connectAdmin(ctx, call)
		if err != nil {
			return nil, err
		}
		invite, err := me.data.ConnectInviteByID(ctx, arg(call, "invite_id"))
		if err != nil {
			return nil, refusedFor(err, "invite_not_found")
		}
		channel, err := me.data.ChannelByPK(ctx, 0, invite.Conversation)
		if err != nil {
			return nil, found(err, "invite_not_found")
		}
		if err := refuseDeciding(ctx, me, channel); err != nil {
			return nil, err
		}
		if err := requestWaits(invite.Requested); err != nil {
			return nil, err
		}
		if approve {
			if err := refuseClosed(ctx, me.data, channel); err != nil {
				return nil, err
			}
			if invite.Note, err = approvedNote(call, invite.Note); err != nil {
				return nil, err
			}
		} else if len([]rune(arg(call, "message"))) > mostInviteNote {
			return nil, slackapi.Refuse("message_too_long")
		}
		limited := invite.Limited
		if _, given := call.Args["is_external_limited"]; given {
			limited = flag(call, "is_external_limited")
		}
		// Made ready before it is approved, so one that can't be sent waits
		// still, to be denied.
		var direct func()
		if approve {
			if direct, err = w.readyToSend(ctx, me.data, invite); err != nil {
				return nil, err
			}
		}
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			if err := writer.DecideRequest(invite.ID, approve, limited, invite.Note, w.now()); err != nil {
				return err
			}
			action := map[bool]string{true: "external_shared_channel_invite_approved", false: "external_shared_channel_invite_declined"}[approve]
			return auditShared(writer, me, invite.Conversation, action, invite.Server, map[string]any{"email": invite.Email}, w.now())
		}); err != nil {
			// Another administrator decided it meanwhile: theirs stands.
			if errors.Is(err, store.ErrMoved) {
				now, _ := me.data.ConnectInviteByID(ctx, invite.ID)
				if err := requestWaits(now.Requested); err != nil {
					return nil, err
				}
				return nil, slackapi.Refuse("invite_not_found")
			}
			return nil, err
		}
		w.settleShare(ctx, me, invite, approve)
		if approve {
			direct()
		}
		return slackapi.Answer(inviteRequestDecidedAnswer{InviteID: invite.ID}), nil
	}
}

// readyToSend is an approved invite request's sending: to its person's
// server, for one by name, else by mail. One whose inviter is here no more
// lets nobody in (mayAccept), and isn't sent.
func (w *web) readyToSend(ctx context.Context, data *store.Store, invite store.ConnectInvite) (func(), error) {
	by, err := w.callerOfConversation(ctx, data, invite)
	if isRefusal(err) {
		return nil, slackapi.Refuse("invite_not_found")
	} else if err != nil {
		return nil, err
	}
	if invite.Invitee == 0 {
		return func() { w.mailConnect(ctx, invite) }, nil
	}
	home, theirs, err := w.reachHome(ctx, by, invite.Invitee)
	if err != nil {
		return nil, err
	}
	channel, err := data.ChannelByPK(ctx, 0, invite.Conversation)
	if err != nil {
		return nil, err
	}
	job, err := w.directJob(ctx, by, channel, invite, theirs)
	return func() { w.sendDirect(data, home.ID, job) }, err
}

// approvedNote is the note an invitation goes out with once its request is
// approved: what its inviter wrote, or, where the approval says something
// (message), that in its place (is_override) or under it.
func approvedNote(call *slackapi.Call, wrote string) (string, error) {
	var said struct {
		Text     *string `json:"text"`
		Override *bool   `json:"is_override"`
	}
	if given, err := structured(call, "message", &said); err != nil || !given {
		return wrote, err
	}
	var missing []string
	if said.Text == nil {
		missing = append(missing, slackapi.MissingField("text"))
	}
	if said.Override == nil {
		missing = append(missing, slackapi.MissingField("is_override"))
	}
	if missing != nil {
		return wrote, &slackapi.Error{Code: "invalid_arguments", Messages: missing}
	}
	note := strings.TrimSpace(*said.Text)
	if !*said.Override && wrote != "" {
		note = strings.TrimSpace(wrote + "\n" + note)
	}
	if len([]rune(note)) > mostInviteNote {
		return wrote, slackapi.Refuse("message_too_long")
	}
	return note, nil
}

// requestWaits is nil for an invite request waiting on the administrators,
// else why it can't be decided now.
func requestWaits(requested int) error {
	switch requested {
	case 1:
		return nil
	case 2:
		return slackapi.Refuse("invite_already_approved")
	case 3:
		return slackapi.Refuse("invite_already_denied")
	}
	return slackapi.Refuse("invite_not_found")
}

// awaitsApproval is nil for an invitation waiting on its host's
// administrators, else why it can't be approved or declined now.
func awaitsApproval(status string, approve bool) error {
	switch status {
	case "accepted":
		return nil
	case "approved":
		return slackapi.Refuse(map[bool]string{true: "already_approved", false: "approval_inactive"}[approve])
	}
	return slackapi.Refuse("approval_not_found")
}

func (w *web) decideSharedInvite(approve bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.connectAdmin(ctx, call)
		if err != nil {
			return nil, err
		}
		invite, err := me.data.ConnectInviteByID(ctx, arg(call, "invite_id"))
		if err != nil || invite.Direction != "outgoing" {
			return nil, refusedFor(err, "invite_not_found")
		}
		channel, err := me.data.ChannelByPK(ctx, 0, invite.Conversation)
		if err != nil || channel.Org != me.workspace.Org {
			return nil, slackapi.Refuse("invite_not_found")
		}
		if err := refuseDeciding(ctx, me, channel); err != nil {
			return nil, err
		}
		if err := awaitsApproval(invite.Status, approve); err != nil {
			return nil, err
		}
		// Decided or revoked by another meanwhile, it stays as they left it.
		decidedSince := func(err error) error {
			if !errors.Is(err, store.ErrMoved) {
				return wordsRefused(err)
			}
			now, _ := me.data.ConnectInviteByID(ctx, invite.ID)
			if err := awaitsApproval(now.Status, approve); err != nil {
				return err
			}
			return slackapi.Refuse("approval_not_found")
		}
		if approve && channel.Archived {
			return nil, slackapi.Refuse("is_archived")
		}
		if approve {
			if err := refuseClosed(ctx, me.data, channel); err != nil {
				return nil, err
			}
		}
		known, err := me.data.RemoteServerByID(ctx, invite.Server)
		if err != nil {
			return nil, slackapi.Refuse("approval_not_found")
		}
		var accepting struct {
			Team struct{ ID, Name string } `json:"accepting_team"`
		}
		if err := json.Unmarshal([]byte(invite.Accepting), &accepting); err != nil {
			return nil, slackapi.Refuse("approval_not_found")
		}
		if !approve {
			if err := me.data.Write(ctx, func(writer *store.Writer) error {
				if err := writer.DecideConnectInvite(invite.ID, "accepted", "declined", "", "", "", w.now()); err != nil {
					return err
				}
				return auditShared(writer, me, invite.Conversation, "external_shared_channel_invite_declined", invite.Server, nil, w.now())
			}); err != nil {
				return nil, decidedSince(err)
			}
			w.settleShare(ctx, me, invite, false)
			w.tellInvite(ctx, me.data, invite.ID, "shared_channel_invite_declined", map[string]any{"declining_team_id": me.workspace.ID, "declining_user": w.callerSaid(ctx, me, false)})
			w.outbox.put(serverTarget+known.ID, map[string]any{"op": "invite.declined", "invite_id": keptAs(invite)})
			w.federation.send(known.ID)
			return slackapi.Result{}, nil
		}
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			// Still waiting where it is written: one whose organization was
			// cut off meanwhile was revoked with it, and stays so.
			if err := writer.DecideConnectInvite(invite.ID, "accepted", "approved", "", "", "", w.now()); err != nil {
				return err
			}
			// Connected from here on.
			if err := writer.KnowTeam(accepting.Team.ID, invite.Server, accepting.Team.Name, w.now()); err != nil {
				return err
			}
			return auditShared(writer, me, invite.Conversation, "external_shared_channel_invite_approved", invite.Server, nil, w.now())
		}); err != nil {
			return nil, decidedSince(err)
		}
		w.settleShare(ctx, me, invite, true)
		sent, err := w.admit(ctx, me.data, invite.ID, me)
		if err != nil {
			return nil, err
		}
		w.tellInvite(ctx, me.data, invite.ID, "shared_channel_invite_approved", map[string]any{"approving_team_id": me.workspace.ID, "approving_user": w.callerSaid(ctx, me, false)})
		sent["op"] = "invite.approved"
		w.outbox.put(serverTarget+known.ID, sent)
		w.federation.send(known.ID)
		return slackapi.Result{}, nil
	}
}

func refusedFor(err error, code string) error {
	if err == nil {
		return slackapi.Refuse(code)
	}
	return found(err, code)
}

// takeApproved is a host's word that an invitation accepted here waiting on
// its administrators was approved: the copy is filled.
func (w *web) takeApproved(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	told := sharedChannel{}
	if err := json.Unmarshal(body, &told); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	invite, err := data.ConnectInviteByID(ctx, told.Invite)
	server := "S" + strings.ToUpper(fingerprint(key))
	if err != nil || invite.Direction != "incoming" || invite.Server != server {
		return nil, slackapi.Refuse("invite_not_found")
	}
	if invite.Status == "approved" {
		return map[string]any{}, nil
	}
	// One revoked here since — its organization cut off — stays so.
	if invite.Status != "accepted" {
		return nil, slackapi.Refuse("invite_not_found")
	}
	channel, err := data.ChannelByPK(ctx, 0, invite.Conversation)
	if err != nil {
		return nil, err
	}
	team, before, err := data.CopyShared(ctx, invite.Conversation)
	if err != nil {
		return nil, err
	}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		// Read again where it is written: one revoked meanwhile stays so.
		if err := writer.DecideConnectInvite(invite.ID, "accepted", "approved", "", "", "", w.now()); err != nil {
			return err
		}
		if _, err := writer.LetNobodyMore(invite.Conversation, told.Limited != nil && *told.Limited); err != nil {
			return err
		}
		return w.fillCopy(writer, channel.Org, invite.Conversation, server, told)
	}); errors.Is(err, store.ErrMoved) {
		// Told twice at once, the copy is filled once.
		if now, err := data.ConnectInviteByID(ctx, invite.ID); err == nil && now.Status == "approved" {
			return map[string]any{}, nil
		}
		return nil, slackapi.Refuse("invite_not_found")
	} else if err != nil {
		return nil, wordsRefused(err)
	}
	w.federation.fill(invite.Conversation)
	if !before {
		w.tellShared(ctx, data, channel, team)
	}
	// Whoever accepted it may have left since: the copy is the others' too.
	me, err := w.callerOf(ctx, data, firstWorkspace(channel), invite.InvitedBy)
	if err != nil {
		return map[string]any{}, nil
	}
	if copy, err := data.ConversationByID(ctx, me.user.PK, me.workspace, channel.ID); err == nil {
		w.live.Send([]string{me.account.UserID}, realtime.Event{"type": "channel_joined", "channel": conversationObject(me, copy, nil)})
	}
	w.tellTaker(ctx, me, server, channel, meant.CardChannelOpened)
	return map[string]any{}, nil
}

// tellTaker has the messenger's bot tell whoever took another organization's
// invitation what its administrators decided.
func (w *web) tellTaker(ctx context.Context, me caller, server string, channel store.Channel, line func(channel, organization meant.Value) meant.Line) {
	host, err := me.data.RemoteServerByID(ctx, server)
	if err != nil {
		return
	}
	w.tellAsker(ctx, me, me.user.PK, line(channelInWords(channel), meant.Name(host.Name)))
	w.live.Send([]string{me.account.UserID}, realtime.Event(slackapi.Fields(connectInvitesChangedEventWire{Type: connectInvitesChangedEvent})))
}

// takeDeclined is a host's word that an invitation accepted here was
// declined: the copy is archived.
func (w *web) takeDeclined(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var told struct {
		Invite string `json:"invite_id"`
	}
	if err := json.Unmarshal(body, &told); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	invite, err := data.ConnectInviteByID(ctx, told.Invite)
	server := "S" + strings.ToUpper(fingerprint(key))
	if err != nil || invite.Direction != "incoming" || invite.Server != server {
		return nil, slackapi.Refuse("invite_not_found")
	}
	channel, err := data.ChannelByPK(ctx, 0, invite.Conversation)
	if err != nil {
		return nil, err
	}
	me, err := w.callerOf(ctx, data, firstWorkspace(channel), invite.InvitedBy)
	if err != nil {
		me = caller{data: data, workspace: store.Workspace{ID: firstWorkspace(channel), Org: channel.Org}}
	}
	// One declined or revoked already stays so; its copy is put away still.
	err = data.Write(ctx, func(writer *store.Writer) error {
		return writer.DecideConnectInvite(invite.ID, "accepted", "declined", "", "", "", w.now())
	})
	if err != nil && !errors.Is(err, store.ErrMoved) {
		return nil, err
	}
	if err == nil && me.user.PK != 0 {
		w.tellTaker(ctx, me, server, channel, meant.CardChannelClosed)
	}
	// Shared still by others' invitations here, the copy stays theirs: only
	// the one declined goes (connect_links.go).
	if takers, err := data.Takers(ctx, invite.Conversation); err != nil || len(takers) > 0 {
		if err == nil && !takers[invite.InvitedBy] {
			err = w.declinedLeaves(ctx, me, channel)
		}
		return map[string]any{}, err
	}
	// Its line says which organization did it.
	if copy, err := data.ConversationByID(ctx, me.user.PK, me.workspace, channel.ID); err == nil && !copy.Frozen {
		host, err := data.RemoteServerByID(ctx, server)
		if err != nil {
			return nil, err
		}
		return map[string]any{}, w.freezeCopy(ctx, me, copy, host.Name)
	}
	return map[string]any{}, nil
}
