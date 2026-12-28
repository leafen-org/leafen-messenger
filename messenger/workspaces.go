package messenger

import (
	"context"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// The organization's workspaces as its people find, join, ask for and leave
// them, in the workspace directory.

// workspacesList are the organization's workspaces a person may find: those
// they are in and those its people find (open, by request or by invitation
// alone) — a hidden one only when they are in it or invited to it —, those an
// invitation to their address waits in to join, for someone in none yet
// too, who comes in by them; with a query, those whose
// name or description holds it and those a coworker it names is in, by
// their names or email address.
func (w *web) workspacesList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.joiner(ctx, call)
	if err != nil {
		return nil, err
	}
	all, err := me.data.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	query := strings.ToLower(strings.TrimSpace(arg(call, "query")))
	holds := func(words ...string) bool {
		return slices.ContainsFunc(words, func(word string) bool { return word != "" && strings.Contains(strings.ToLower(word), query) })
	}
	// Its active members counted, and its administrators by name as its
	// directory's card shows them; with a query, where a coworker it names is.
	cards, err := me.data.WorkspaceCards(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	// A guest is told of the people they see alone (guests_hidden.go), which
	// names without who they are of can't be: none, nor where one they ask of
	// is, and of no workspace but those they are in or invited to.
	_, _, guest, err := w.guestCalling(ctx, call)
	if err != nil {
		return nil, err
	}
	// Nor is someone from outside the organization, in none of its workspaces
	// yet: of those that may be found they are told of none, but of one an
	// address of theirs lets them into.
	outside, err := w.fromOutside(ctx, me)
	if err != nil {
		return nil, err
	}
	named := map[string]bool{}
	if query != "" && !guest && !outside {
		if named, err = me.data.WorkspacesNaming(ctx, me.workspace.Org, query); err != nil {
			return nil, err
		}
	}
	asked, err := me.data.AskedToJoin(ctx, me.user.PK, me.account.UserID, me.account.Email)
	if err != nil {
		return nil, err
	}
	teams := []map[string]any{}
	for _, place := range all {
		_, in := me.in(place.ID)
		if place.Org != me.workspace.Org {
			continue
		}
		// One an invitation to their address waits in they join, hidden or not.
		_, invited, err := w.invitedTo(ctx, me, place.ID)
		if err != nil {
			return nil, err
		}
		if !in && !invited && (guest || place.Discoverability == "hidden") {
			continue
		}
		// One their email address lets them into they join as an open one.
		joins := invited || place.Discoverability == "open" && !outside
		if !in && !joins {
			if joins, err = w.joinsAlone(ctx, me, place, outside); err != nil {
				return nil, err
			}
			if outside && !joins {
				continue
			}
		}
		about, err := me.data.WorkspaceAbout(ctx, place.ID)
		if err != nil {
			return nil, err
		}
		if query != "" && !named[place.ID] && !holds(place.Name, about) {
			continue
		}
		card := cards[place.ID]
		if card == nil {
			card = &store.WorkspaceCard{Admins: []string{}}
		}
		if guest || outside {
			card.Admins = []string{}
		}
		teams = append(teams, map[string]any{"id": place.ID, "name": place.Name, "domain": place.Domain, "icon": teamIcon(place), "description": about,
			"discoverability": discoverabilityWord(place.Discoverability), "is_member": in, "member_count": card.Active, "admins": card.Admins, "can_join": joins,
			"requested": !in && slices.Contains(asked, place.ID)})
	}
	return slackapi.Result{"teams": teams}, nil
}

// workspacesJoin puts the caller in an open workspace of their organization,
// or one their email address lets them into; someone in none yet comes into
// the organization with it. Open is open to the organization: someone from
// outside it comes in by an invitation or their address alone.
func (w *web) workspacesJoin(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.joiner(ctx, call)
	if err != nil {
		return nil, err
	}
	if _, in := me.in(arg(call, "team_id")); in {
		return nil, slackapi.Refuse("user_already_team_member")
	}
	place, err := w.orgWorkspace(ctx, me, arg(call, "team_id"))
	if err != nil {
		return nil, err
	}
	// An invitation to their address lets them in as it says, as its link
	// does: opened here, not by the mail, it is theirs as much.
	if invite, invited, err := w.invitedTo(ctx, me, place.ID); err != nil {
		return nil, err
	} else if invited {
		if err := w.service.inviteArrived(ctx, account.Arrival{ID: invite.ID, UserID: me.account.UserID}); err != nil {
			return nil, err
		}
		return slackapi.Result{"team": place.ID}, nil
	}
	outside, err := w.fromOutside(ctx, me)
	if err != nil {
		return nil, err
	}
	if joins, err := w.joinsAlone(ctx, me, place, outside); err != nil {
		return nil, err
	} else if !joins {
		return nil, slackapi.Refuse("restricted_action")
	}
	person, err := me.data.PersonByID(ctx, place, me.user.ID)
	if err != nil {
		return nil, err
	}
	// Named in the organization before anyone hears they came: someone in no
	// workspace yet has no name there, and others read then would see their ID.
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if me.outside {
			return joinOrganization(writer, place.Org, place.ID, me.user, "member", me.account.Name, me.account.Email, store.AuditedPerson{}, w.now())
		}
		return accountNamed(writer, place.Org, me.user, me.account.Name, me.account.Email, w.now())
	}); err != nil {
		return nil, err
	}
	if err := w.putIn(ctx, me, place, person, "member", nil, "user_joined_team"); err != nil {
		return nil, err
	}
	return slackapi.Result{"team": place.ID}, nil
}

// workspacesRequest asks the administrators of a workspace found by request to
// let the caller in: an invitation request of theirs, which an administrator
// approves or denies as any other.
func (w *web) workspacesRequest(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.joiner(ctx, call)
	if err != nil {
		return nil, err
	}
	if _, in := me.in(arg(call, "team_id")); in {
		return nil, slackapi.Refuse("user_already_team_member")
	}
	place, err := w.orgWorkspace(ctx, me, arg(call, "team_id"))
	if err != nil {
		return nil, err
	}
	if outside, err := w.fromOutside(ctx, me); err != nil {
		return nil, err
	} else if outside || place.Discoverability != "request" {
		return nil, slackapi.Refuse("restricted_action")
	}
	there := me
	there.workspace = place
	// Someone with no address to be invited at is asked for by their account.
	request := store.InviteRequest{Email: me.account.Email, Role: "member"}
	if request.Email == "" {
		request.Account = me.account.UserID
	}
	if err := w.askInvite(ctx, there, request); err != nil {
		return nil, err
	}
	return slackapi.Result{}, nil
}

// workspacesLeave takes the caller out of one of their workspaces — never
// their last, nor one they are the primary owner of — and out of its
// channels no other workspace of theirs has. Their direct messages stay theirs.
func (w *web) workspacesLeave(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	place, in := me.in(arg(call, "team_id"))
	if !in {
		return nil, slackapi.Refuse("team_not_found")
	}
	if len(me.places()) < 2 {
		return nil, slackapi.Refuse("cant_leave_last_team")
	}
	self, err := me.data.PersonByID(ctx, place, me.user.ID)
	if err != nil {
		return nil, err
	}
	if self.Role == "primary_owner" {
		return nil, slackapi.Refuse("cant_leave_primary_owner")
	}
	// One their company group must be in keeps them while they are in it.
	if required, err := me.data.RequiredThere(ctx, place.ID, me.account.UserID); err != nil {
		return nil, err
	} else if required {
		return nil, slackapi.Refuse("cant_leave_required")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.LeaveWorkspace(place.ID, me.user.PK, w.now()); err != nil {
			return err
		}
		return w.audit(writer, me, "user_left_team", userEntity(self), map[string]any{"team_id": place.ID})
	}); err != nil {
		return nil, err
	}
	w.people.forget(me.account.UserID)
	w.live.Send([]string{me.account.UserID}, workspaceChanged(workspaceChangedEventWire{}))
	// Those they leave there know it at once (metLive).
	me.workspace = place
	_, _ = w.personChanged(ctx, me, me.user.PK)
	return slackapi.Result{}, w.leftPlaces(ctx, me, place.ID)
}

// fromOutside says whether the caller, in none of the workspaces yet, is
// someone from outside the organization, here for a page or a file shared with
// them (account.Account.Guest). In one of its workspaces they would be one of
// its people everywhere on the server (standings.go), which is for those who
// look after a workspace to say. A guest of the messenger has guests.go.
func (w *web) fromOutside(ctx context.Context, me caller) (bool, error) {
	if !me.outside || w.checks.Accounts == nil {
		return false, nil
	}
	found, err := w.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{me.account.UserID}, Most: 1})
	if err != nil {
		return false, err
	}
	return len(found) == 0 || found[0].Guest, nil
}

// joinsAlone says whether the caller may come into a workspace with no
// invitation: an open one, unless they are from outside (fromOutside), or one
// their address lets them into.
func (w *web) joinsAlone(ctx context.Context, me caller, place store.Workspace, outside bool) (bool, error) {
	if place.Discoverability == "open" && !outside {
		return true, nil
	}
	set, err := settingsOf(ctx, me.data, place.ID)
	if err != nil {
		return false, err
	}
	return w.joinsByDomain(ctx, me, set)
}

// joinsByDomain says whether an address of the caller's lets them come into a
// workspace of some settings by themselves: one that says where they are from
// (account.Account.Vouched), not one they only added themselves.
func (w *web) joinsByDomain(ctx context.Context, me caller, set settings) (bool, error) {
	if !set.DomainsJoin {
		return false, nil
	}
	addresses, err := w.vouchedAddresses(ctx, me)
	return slices.ContainsFunc(addresses, set.joinsByDomain), err
}

func (w *web) vouchedAddresses(ctx context.Context, me caller) ([]string, error) {
	if w.checks.Accounts == nil {
		return []string{me.account.Email}, nil
	}
	found, err := w.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{me.account.UserID}, Most: 1})
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return found[0].Vouched, nil
}

// invitedTo is the invitation to the caller's address that waits in a
// workspace, and whether there is one. An address they only added themselves
// takes none, but the one they asked for with it (workspacesRequest).
func (w *web) invitedTo(ctx context.Context, me caller, workspace string) (store.Invite, bool, error) {
	if me.account.Email == "" {
		return store.Invite{}, false, nil
	}
	invite, err := me.data.InviteTo(ctx, workspace, strings.ToLower(me.account.Email))
	if errors.Is(err, store.ErrNotFound) {
		return invite, false, nil
	}
	if err != nil || !invite.Waits(w.now()) || invite.InvitedBy == me.user.PK {
		return invite, err == nil && invite.Waits(w.now()), err
	}
	addresses, err := w.vouchedAddresses(ctx, me)
	return invite, slices.Contains(addresses, invite.Email), err
}
