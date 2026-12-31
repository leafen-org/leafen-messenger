package messenger

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Keeping up with whose accounts are off on the server: an administrator of it
// deactivated one, or the company they log in by did. Such a person could do
// nothing here already, and yet read as anyone in use does, was written to and
// waited for, and was in every channel, other organizations' too. They are
// deactivated here (store/accounts_off.go) within seconds, and in all they had
// again as their account is on. The server says with one word that something
// changed of its accounts (account.Checks.AccountsVersion); who are off is read
// only then, so whatever turned one off — the server's pages, a directory, a
// command, a backup put back — is heard of alike, and so is one turned off
// while the messenger was.

// accountsOffEvery is how often the server is asked whether anything of its
// accounts changed.
const accountsOffEvery = 5 * time.Second

type accountsOff struct {
	web *web
	// mu has one go at them at a time; followed is what the server said of
	// its accounts as the last whole one began, for the file open then.
	mu       sync.Mutex
	data     *store.Store
	followed string
}

// run keeps up for as long as the messenger's file is open.
func (off *accountsOff) run() {
	if checks := off.web.checks; checks.Accounts == nil || checks.AccountsVersion == nil {
		return
	}
	ticker := time.NewTicker(accountsOffEvery)
	defer ticker.Stop()
	for off.web.unheld() {
		guard.Failed("accounts turned off followed", off.follow(off.web.loops.ctx()))
		select {
		case <-ticker.C:
		case <-off.web.loops.over():
			return
		}
	}
}

// follow brings the messenger's people up to whose accounts are off now.
func (off *accountsOff) follow(ctx context.Context) error {
	off.mu.Lock()
	defer off.mu.Unlock()
	data := off.web.service.Data()
	if data == nil {
		return nil
	}
	version, err := off.web.checks.AccountsVersion(ctx)
	if err != nil || data == off.data && version == off.followed {
		return err
	}
	out, err := off.web.accountsNow(ctx, account.AccountsWanted{Off: true})
	if err != nil {
		return err
	}
	known, err := data.AccountsOff(ctx)
	if err != nil {
		return err
	}
	went, err := data.AccountsOn(ctx, slices.DeleteFunc(slices.Sorted(maps.Keys(out)), func(id string) bool { return known[id].PK != 0 }))
	if err != nil {
		return err
	}
	failed := []error{}
	for _, id := range slices.Sorted(maps.Keys(went)) {
		failed = append(failed, off.web.accountTurned(ctx, data, went[id], false))
	}
	maps.DeleteFunc(known, func(id string, _ store.User) bool { return out[id] })
	failed = append(failed, off.back(ctx, data, known))
	if err := errors.Join(failed...); err != nil {
		return err
	}
	off.data, off.followed = data, version
	return nil
}

// back has those of some people whose accounts are on again in all they had:
// one the server is deleting, or has no more, isn't.
func (off *accountsOff) back(ctx context.Context, data *store.Store, people map[string]store.User) error {
	failed := []error{}
	for some := range slices.Chunk(slices.Sorted(maps.Keys(people)), account.MostAccounts) {
		accounts, err := off.web.accountsNow(ctx, account.AccountsWanted{IDs: some})
		if err != nil {
			return err
		}
		for _, id := range some {
			if suspended, there := accounts[id]; there && !suspended {
				failed = append(failed, off.web.accountTurned(ctx, data, people[id], true))
			}
		}
	}
	return errors.Join(failed...)
}

// arrives is back for one who comes in before the messenger looked again: they
// find what they had, not that they were taken out.
func (off *accountsOff) arrives(ctx context.Context, data *store.Store, accountID string, user store.User) error {
	if off.web.checks.Accounts == nil {
		return nil
	}
	if gone, err := data.IsAccountGone(ctx, user.PK); err != nil || !gone {
		return err
	}
	return off.back(ctx, data, map[string]store.User{accountID: user})
}

// accountsNow are the server's accounts asked for, and whether each may not
// act now.
func (w *web) accountsNow(ctx context.Context, wanted account.AccountsWanted) (map[string]bool, error) {
	found := map[string]bool{}
	for wanted.Most = account.MostAccounts; ; {
		page, err := w.checks.Accounts(ctx, wanted)
		if err != nil {
			return nil, err
		}
		for _, one := range page {
			found[one.UserID] = one.Suspended
		}
		if len(page) < wanted.Most {
			return found, nil
		}
		wanted.After = page[len(page)-1].After()
	}
}

// accountTurned has someone deactivated wherever they are, their account off on
// the server, or back in all of it (on), and tells whoever sees them, as of one
// an administrator deactivates.
func (w *web) accountTurned(ctx context.Context, data *store.Store, user store.User, on bool) error {
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return err
	}
	var places []store.Workspace
	if err := data.Write(ctx, func(writer *store.Writer) error {
		turn, action := writer.AccountOff, "user_deactivated"
		if on {
			turn, action = writer.AccountOn, "user_reactivated"
		}
		ids, err := turn(user.PK, w.now())
		if err != nil {
			return err
		}
		places = slices.DeleteFunc(slices.Clone(workspaces), func(one store.Workspace) bool { return !slices.Contains(ids, one.ID) })
		for _, place := range places {
			who, err := writer.AuditedPerson(place.Org, user.PK)
			if err != nil {
				return err
			}
			if err := w.audit(writer, caller{data: data, workspace: place}, action, auditedUser(who), map[string]any{"by_server": true}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	accounts, err := data.AccountsOf(ctx, []int64{user.PK})
	if err != nil {
		return err
	}
	w.people.forget(accounts[user.PK])
	failed := []error{}
	for _, place := range places {
		people, err := data.PeopleByPK(ctx, place, []int64{user.PK})
		if err != nil {
			return err
		}
		was := people[user.PK]
		was.Deactivated = on
		failed = append(failed, w.placeChanged(ctx, caller{data: data, workspace: place}, was))
	}
	if !on {
		w.live.Drop(accounts[user.PK])
	}
	return errors.Join(failed...)
}

// accountStands refuses to have someone back in a workspace whose account is
// off on the server, or deleted there: that is the server's to change.
func accountStands(ctx context.Context, data *store.Store, user int64) error {
	gone, err := data.IsAccountGone(ctx, user)
	if err == nil && gone {
		return slackapi.Refuse("account_off_on_server")
	}
	return err
}
