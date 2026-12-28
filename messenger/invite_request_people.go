package messenger

import (
	"context"
	"errors"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Whom a request to let someone in is about. One names an address to invite,
// or an account of this server that has none to be invited at: a member picked
// them (invite_accounts.go), or they asked to join themselves
// (workspacesRequest). An account has nothing to take up, and who asked to
// join said already that they will, so an administrator's yes puts either in
// at once. A request keeps the account's ID alone: what it is called is asked
// of the server's directory as the request is told, as whoever asked finds
// them.

// askedFor is a request as it is told of: who asked, and whom for.
type askedFor struct {
	store.InviteRequest
	asker store.Person
	// itself is true for someone who asked to join themselves.
	itself bool
	// name is what an account it is for is called, and whoever asked for
	// themselves: "" for an address, and for an account found no more.
	name string
}

// whom is whom a request is for, as a line tells of them.
func (one askedFor) whom() meant.Value {
	if one.Email == "" && one.name == "" {
		return meant.Said(meant.CardSomeone)
	}
	return meant.Name(cmpOr(one.Email, one.name))
}

// from is who asked, as the workspace's administrators read it: someone none of
// whose workspaces are the organization's has no name there but their account's.
func (one askedFor) from() meant.Value {
	if one.itself && one.asker.RealName == "" && one.name != "" {
		return meant.Name(one.name)
	}
	return meant.User(one.asker.ID)
}

// whoseRequests reads whom some requests of the caller's workspace are about.
func (w *web) whoseRequests(ctx context.Context, me caller, requests ...store.InviteRequest) ([]askedFor, error) {
	askers := []int64{}
	for _, one := range requests {
		askers = append(askers, one.RequestedBy)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, askers)
	if err != nil {
		return nil, err
	}
	// Whoever finds the accounts asked for, each with the people of their
	// workspaces, read once.
	everyone := map[string][]store.Person{}
	called := func(viewer caller, id string) (string, error) {
		seen, read := everyone[viewer.account.UserID]
		if !read {
			if seen, err = w.everyoneOf(ctx, viewer, ""); err != nil {
				return "", err
			}
			everyone[viewer.account.UserID] = seen
		}
		one, err := w.accountFor(ctx, viewer, seen, id)
		if errors.Is(err, store.ErrNotFound) {
			err = nil
		}
		return one.Name, err
	}
	list := make([]askedFor, 0, len(requests))
	for _, request := range requests {
		one := askedFor{InviteRequest: request, asker: people[request.RequestedBy]}
		name, email := "", ""
		if one.asker.AccountID != "" {
			name, email = w.accountName(ctx, one.asker.AccountID)
		}
		switch {
		case request.Account != "" && request.Account == one.asker.AccountID, request.Email != "" && strings.EqualFold(request.Email, email):
			one.itself, one.name = true, name
		case request.Account != "":
			if one.asker.AccountID != "" {
				asker := caller{data: me.data, account: account.Identity{UserID: one.asker.AccountID}, workspace: me.workspace}
				if asker.workspaces, err = me.data.MemberOf(ctx, request.RequestedBy); err != nil {
					return nil, err
				}
				asker.outside = len(asker.workspaces) == 0
				if one.name, err = called(asker, request.Account); err != nil {
					return nil, err
				}
			}
			// Whoever asked may have gone since, or find them no more; the
			// caller, who answers it, may.
			if one.name == "" && me.account.UserID != "" {
				if one.name, err = called(me, request.Account); err != nil {
					return nil, err
				}
			}
		}
		list = append(list, one)
	}
	return list, nil
}

// comesBy is how whoever a request is for comes in with an administrator's
// yes: the accounts put in at once, or none for one invited at their address.
// here is one who came in since they were asked for, whom it brings nowhere.
type comesBy struct {
	accounts []account.Account
	here     bool
}

// mayLetIn refuses a request nobody can say yes to any more — for a guest whose
// time is over already, an account that isn't there now, or someone deactivated
// since, as an invitation of an administrator's own is —, and answers how
// whoever another is for comes in.
func (w *web) mayLetIn(ctx context.Context, me caller, one askedFor) (comesBy, error) {
	if one.GuestUntil != 0 && one.GuestUntil <= w.now().Unix() {
		return comesBy{}, slackapi.Refuse("invite_request_expired")
	}
	members, err := me.data.People(ctx, me.workspace)
	if err != nil {
		return comesBy{}, err
	}
	id := one.Account
	if one.itself {
		id = one.asker.AccountID
	}
	why := ""
	if id != "" {
		why = notNew(members, func(person store.Person) bool { return person.AccountID == id })
	} else {
		_, why = mailable(one.Email, members)
	}
	switch why {
	case "":
	case "already_in_team":
		return comesBy{here: true}, nil
	default:
		return comesBy{}, slackapi.Refuse(why)
	}
	if id == "" {
		return comesBy{}, nil
	}
	if w.checks.Accounts == nil {
		return comesBy{}, slackapi.Refuse("service_unavailable")
	}
	people, err := w.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{id}, Most: 1})
	if err != nil {
		return comesBy{}, err
	}
	if len(people) == 0 || people[0].Suspended || one.name == "" && !one.itself {
		return comesBy{}, slackapi.Refuse("user_not_found")
	}
	return comesBy{accounts: people}, nil
}

// sayAsked tells someone let in what the member who asked for them wrote to
// them, as that member, if they are still there to say it.
func (w *web) sayAsked(ctx context.Context, me caller, one askedFor, to int64) {
	if one.itself || strings.TrimSpace(one.Reason) == "" {
		return
	}
	place := store.Channel{Org: me.workspace.Org, Workspaces: []string{me.workspace.ID}}
	if asker, here, err := w.asScheduled(ctx, me.data, place, one.RequestedBy); err == nil && here {
		_ = w.writeTo(ctx, asker, to, one.Reason)
	}
}
