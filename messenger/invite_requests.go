package messenger

import (
	"context"
	"errors"
	"slices"
	"strconv"

	"leafen.org/leafen/leafen-messenger/messenger/ids"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Inviting where only administrators may: a member asks, the administrators
// hear of it from the messenger's bot (invite_request_cards.go), and one says
// yes (the invitation goes out as the member's, or an account with no address,
// or whoever asked to join themselves, is in: invite_request_people.go) or no
// (admin.inviteRequests.*).

func (w *web) registerInviteRequests(api *slackapi.API) {
	api.Handle(adminInviteRequestsListMethod, reading(w.inviteRequests("")))
	api.Handle(adminInviteRequestsApprovedListMethod, reading(w.inviteRequests("approved")))
	api.Handle(adminInviteRequestsDeniedListMethod, reading(w.inviteRequests("denied")))
	api.Handle(adminInviteRequestsApproveMethod, changing(w.inviteDecided("approved")))
	api.Handle(adminInviteRequestsDenyMethod, changing(w.inviteDecided("denied")))
}

// askInvite asks the administrators to invite an address, or to let an account
// of the server in, to the caller's workspace.
func (w *web) askInvite(ctx context.Context, me caller, request store.InviteRequest) error {
	id, err := ids.Named("Ir", 10)
	if err != nil {
		return err
	}
	request.ID, request.Workspace, request.RequestedBy, request.CreatedAt = id, me.workspace.ID, me.user.PK, w.now().Unix()
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.AskInvite(request) }); err != nil {
		return err
	}
	asked, err := w.whoseRequests(ctx, me, request)
	if err != nil {
		return err
	}
	w.tellInviteRequest(ctx, me, asked[0])
	w.toAdministrators(ctx, me, realtime.Event{"type": "invite_requested", "invite_request": map[string]any{"id": id, "email": request.Email}})
	w.tellInviteRequested(ctx, me, asked[0])
	return nil
}

// tellInviteRequested tells the administrators' apps — those installed in the
// workspace, or over the organization — of a member's request to invite someone
// there, as the Events API's invite_requested.
func (w *web) tellInviteRequested(ctx context.Context, me caller, request askedFor) {
	told := slackapi.Fields(inviteRequest(ctx, me, request))
	delete(told, "is_resend")
	told["date_expire"] = nil
	if request.Role == "member" {
		told["invite_type"] = "full_member"
	}
	w.tellOrgApps(ctx, me, realtime.Event{"type": "invite_requested", "invite_request": told}, hearing{scope: readsInvites, where: around(me.workspace.ID)})
}

// inviteRequest is a request to invite someone, as the Web API lists it, the
// channels it asks for by their IDs: account is the server's account of one
// with no address, and real_name what they are called.
func inviteRequest(ctx context.Context, me caller, one askedFor) inviteRequestWire {
	channels := []string{}
	for _, pk := range one.Channels {
		if channel, err := me.data.ChannelByPK(ctx, me.user.PK, pk); err == nil {
			channels = append(channels, channel.ID)
		}
	}
	request := inviteRequestWire{ID: one.ID, ChannelIDs: channels, Email: one.Email, DateCreated: one.CreatedAt, RequesterIDs: []string{one.asker.ID},
		InviteType: one.Role, RequestReason: one.Reason, Account: one.Account,
		Team: inviteRequestTeamWire{ID: me.workspace.ID, Name: me.workspace.Name, Domain: me.workspace.Domain}}
	if one.name != "" {
		request.RealName = &one.name
	}
	return request
}

// toAdministrators sends an event to those who look after a workspace.
func (w *web) toAdministrators(ctx context.Context, me caller, event realtime.Event) {
	w.toAdministratorsAnd(ctx, me, nil, event)
}

// toAdministratorsAnd tells some of the workspace's people too.
func (w *web) toAdministratorsAnd(ctx context.Context, me caller, others []int64, event realtime.Event) {
	members, err := me.data.Members(ctx, me.workspace)
	if err != nil {
		return
	}
	accounts := []string{}
	for _, one := range members {
		if (isAdmin(one.Role) || slices.Contains(others, one.PK)) && !one.Deactivated {
			accounts = append(accounts, one.AccountID)
		}
	}
	w.live.Send(accounts, event)
}

func (w *web) inviteRequests(decision string) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.adminIn(ctx, call)
		if err != nil {
			return nil, err
		}
		after, _ := strconv.Atoi(arg(call, "cursor"))
		limit, err := number(call, "limit", 100)
		if err != nil || limit < 1 || limit > 1000 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		list, err := me.data.InviteRequests(ctx, me.workspace.ID, decision, max(0, after), limit+1)
		if err != nil {
			return nil, err
		}
		next := ""
		if len(list) > limit {
			list, next = list[:limit], strconv.Itoa(max(0, after)+limit)
		}
		requests, err := w.whoseRequests(ctx, me, list...)
		if err != nil {
			return nil, err
		}
		waiting, approved, denied := []inviteRequestWire{}, []approvedInviteRequestWire{}, []deniedInviteRequestWire{}
		for _, one := range requests {
			people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{one.DecidedBy})
			if err != nil {
				return nil, err
			}
			request, by := inviteRequest(ctx, me, one), decidedByWire{ActorType: "user", ActorID: people[one.DecidedBy].ID}
			switch decision {
			case "approved":
				approved = append(approved, approvedInviteRequestWire{InviteRequest: request, ApprovedBy: by, DateApproved: one.DecidedAt})
			case "denied":
				denied = append(denied, deniedInviteRequestWire{InviteRequest: request, DeniedBy: by, DateDenied: one.DecidedAt})
			default:
				waiting = append(waiting, request)
			}
		}
		cursor := conversationsCursorWire{NextCursor: next}
		switch decision {
		case "approved":
			return slackapi.Answer(approvedInviteRequestsAnswer{ApprovedRequests: approved, ResponseMetadata: cursor}), nil
		case "denied":
			return slackapi.Answer(deniedInviteRequestsAnswer{DeniedRequests: denied, ResponseMetadata: cursor}), nil
		}
		return slackapi.Answer(inviteRequestsAnswer{InviteRequests: waiting, ResponseMetadata: cursor}), nil
	}
}

// inviteDecided says yes or no to a request; a yes sends the invitation, or
// puts whoever needs none in at once.
func (w *web) inviteDecided(decision string) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, one, err := w.waitingRequest(ctx, call)
		if err != nil {
			return nil, err
		}
		decided := func(writer *store.Writer) error {
			if err := writer.DecideInvite(me.workspace.ID, one.ID, decision, me.user.PK, w.now()); err != nil {
				return err
			}
			return w.audit(writer, me, "invite_request_"+decision, map[string]any{"type": "invite", "invite": map[string]any{"id": one.ID, "name": cmpOr(one.Email, one.name, one.Account)}}, nil)
		}
		answer := inviteDecidedAnswer{Email: one.Email, Account: one.Account}
		by := comesBy{}
		if decision == "approved" {
			if by, err = w.mayLetIn(ctx, me, one); err != nil {
				return nil, err
			}
			answer.Added = by.here || len(by.accounts) > 0
		}
		if len(by.accounts) > 0 {
			came, err := w.putAccountsIn(ctx, me, by.accounts, placing{role: one.Role, until: one.GuestUntil, channels: one.Channels, kept: decided})
			if err != nil {
				return nil, found(err, "invite_request_not_found")
			}
			for _, user := range came {
				w.sayAsked(ctx, me, one, user.PK)
			}
		} else {
			// Whoever came in since they were asked for stays as they are.
			if decision == "approved" && !by.here {
				if answer.Mailed, answer.Link, err = w.inviteRequested(ctx, me, one.InviteRequest); err != nil {
					return nil, err
				}
			}
			if err := me.data.Write(ctx, decided); err != nil {
				return nil, found(err, "invite_request_not_found")
			}
		}
		w.settleRequest(ctx, me, one, decision)
		w.toAdministrators(ctx, me, realtime.Event{"type": "invite_requested"})
		if one.itself {
			// What they find of the workspace says it no longer waits.
			w.live.Send([]string{one.asker.AccountID}, realtime.Event{"type": "invite_requested"})
		}
		return slackapi.Answer(answer), nil
	}
}

// waitingRequest is the request a call names that nobody answered yet, and its
// caller as an administrator of the workspace it is to: whichever that is
// where the call names none (team_id), as the line that told of it stands in
// an administrator's direct messages, which are of all their workspaces.
func (w *web) waitingRequest(ctx context.Context, call *slackapi.Call) (caller, askedFor, error) {
	id, data := arg(call, "invite_request_id"), w.service.Data()
	if data != nil && arg(call, "team_id") == "" {
		if place, err := data.InviteRequestPlace(ctx, id); err != nil {
			return caller{}, askedFor{}, err
		} else if place != "" {
			call.Args["team_id"] = place
		}
	}
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return me, askedFor{}, err
	}
	one, err := me.data.InviteRequestByID(ctx, me.workspace.ID, id)
	if err == nil && one.Decision != "" {
		err = store.ErrNotFound
	}
	if err != nil {
		return me, askedFor{}, found(err, "invite_request_not_found")
	}
	requests, err := w.whoseRequests(ctx, me, one)
	if err != nil {
		return me, askedFor{}, err
	}
	return me, requests[0], nil
}

// inviteRequested sends the invitation a request asks for, as whoever asked,
// and answers its link to hand over (handInvite).
func (w *web) inviteRequested(ctx context.Context, me caller, one store.InviteRequest) (mailed *bool, link string, err error) {
	invite, err := me.data.InviteTo(ctx, me.workspace.ID, one.Email)
	if errors.Is(err, store.ErrNotFound) || err == nil && !invite.Waits(w.now()) {
		if invite.ID, err = ids.Named("I", 10); err != nil {
			return nil, "", err
		}
		invite.CreatedAt = w.now().Unix()
	} else if err != nil {
		return nil, "", err
	}
	before := invite
	invite.Workspace, invite.Email, invite.Role, invite.Channels, invite.Message = me.workspace.ID, one.Email, one.Role, one.Channels, one.Reason
	invite.InvitedBy, invite.ExpiresAt, invite.GuestUntil = one.RequestedBy, w.now().Add(inviteLife).Unix(), one.GuestUntil
	if err := w.inviteAs(ctx, me, before, &invite); err != nil {
		return nil, "", err
	}
	return w.handInvite(ctx, me, invite)
}
