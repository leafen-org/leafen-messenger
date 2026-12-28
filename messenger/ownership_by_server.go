package messenger

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A workspace's seat of primary owner as the server's owner looks after it
// (account.WorkspaceOwners): whoever holds it may be gone, or sign in no more,
// and only they could hand it on (ownership_transfer.go). The server's owner
// makes another of its full members its primary owner, reading nothing in it.
// Themselves only where nobody else could be: its primary owner takes out what
// its people wrote to each other, in direct messages too (discovery.go).

// WorkspaceOwners is the workspaces' seats of primary owner, for the server's owner.
func (service *Service) WorkspaceOwners() account.WorkspaceOwners {
	return account.WorkspaceOwners{
		List: func(ctx context.Context) ([]account.OwnedWorkspace, error) {
			w, data, err := service.opened()
			if err != nil {
				return nil, err
			}
			return w.ownedWorkspaces(ctx, data)
		},
		Heirs: func(ctx context.Context, ask account.HeirsAsked) (account.Heirs, error) {
			w, data, err := service.opened()
			if err != nil {
				return account.Heirs{}, err
			}
			return w.heirs(ctx, data, ask)
		},
		HandOn: func(ctx context.Context, hand account.WorkspaceHandOn) (func(context.Context), error) {
			w, data, err := service.opened()
			if err != nil {
				return nil, err
			}
			return w.handedOnByServer(ctx, data, hand)
		},
	}
}

// opened is the service's screens' side and its file, once both are up.
func (service *Service) opened() (*web, *store.Store, error) {
	data := service.Data()
	service.mu.RLock()
	defer service.mu.RUnlock()
	if data == nil || service.web == nil {
		return nil, nil, errNotOpen
	}
	return service.web, data, nil
}

// acting are the first of some people whose accounts may act, at most most of
// them (0 for all).
func (w *web) acting(ctx context.Context, people []store.Person, most int) ([]store.Person, error) {
	if w.checks.Accounts == nil {
		return people, nil
	}
	acts := []store.Person{}
	for some := range slices.Chunk(people, account.MostAccounts) {
		ids := make([]string, len(some))
		for at, person := range some {
			ids[at] = person.AccountID
		}
		accounts, err := w.checks.Accounts(ctx, account.AccountsWanted{IDs: ids, Most: len(ids)})
		if err != nil {
			return nil, err
		}
		for _, person := range some {
			if slices.ContainsFunc(accounts, func(one account.Account) bool { return one.UserID == person.AccountID && !one.Suspended }) {
				if acts = append(acts, person); most > 0 && len(acts) == most {
					return acts, nil
				}
			}
		}
	}
	return acts, nil
}

func (w *web) ownedWorkspaces(ctx context.Context, data *store.Store) ([]account.OwnedWorkspace, error) {
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	owners, err := data.PrimaryOwners(ctx)
	if err != nil {
		return nil, err
	}
	here := []store.Person{}
	for _, owner := range owners {
		if owner.Here {
			here = append(here, store.Person{AccountID: owner.AccountID})
		}
	}
	acts, err := w.acting(ctx, here, 0)
	if err != nil {
		return nil, err
	}
	owned := make([]account.OwnedWorkspace, len(workspaces))
	for at, one := range workspaces {
		owner := owners[one.ID]
		owned[at] = account.OwnedWorkspace{ID: one.ID, Name: one.Name, Owner: owner.Name,
			OwnerActs: owner.Here && slices.ContainsFunc(acts, func(person store.Person) bool { return person.AccountID == owner.AccountID })}
	}
	slices.SortStableFunc(owned, func(a, b account.OwnedWorkspace) int {
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return owned, nil
}

// ownedWorkspace is one of them, with the workspace itself.
func (w *web) ownedWorkspace(ctx context.Context, data *store.Store, id string) (store.Workspace, account.OwnedWorkspace, error) {
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return store.Workspace{}, account.OwnedWorkspace{}, err
	}
	owned, err := w.ownedWorkspaces(ctx, data)
	if err != nil {
		return store.Workspace{}, account.OwnedWorkspace{}, err
	}
	at := slices.IndexFunc(workspaces, func(one store.Workspace) bool { return one.ID == id })
	about := slices.IndexFunc(owned, func(one account.OwnedWorkspace) bool { return one.ID == id })
	if at < 0 || about < 0 {
		return store.Workspace{}, account.OwnedWorkspace{}, account.ErrNoSuchWorkspace
	}
	return workspaces[at], owned[about], nil
}

func (w *web) heirs(ctx context.Context, data *store.Store, ask account.HeirsAsked) (account.Heirs, error) {
	workspace, about, err := w.ownedWorkspace(ctx, data, ask.Workspace)
	if err != nil {
		return account.Heirs{}, err
	}
	members, err := data.Members(ctx, workspace)
	if err != nil {
		return account.Heirs{}, err
	}
	people, joined := []store.Person{}, map[int64]int64{}
	for _, one := range members {
		if fullMember(one.Person) {
			people, joined[one.PK] = append(people, one.Person), one.JoinedAt
		}
	}
	acts, err := w.acting(ctx, people, 0)
	if err != nil {
		return account.Heirs{}, err
	}
	heirs := account.Heirs{Workspace: about, People: []account.Heir{}}
	heirs.Alone = len(acts) == 1 && acts[0].AccountID == ask.By && acts[0].Role != "primary_owner"
	if at := slices.IndexFunc(acts, func(one store.Person) bool { return one.AccountID == ask.By }); at >= 0 && !heirs.Alone {
		heirs.Asker = acts[at].ID
	}
	// Those who go by one name are told apart by what else the workspace shows of
	// them, whoever of them is looked for.
	called := func(one store.Person) string { return strings.ToLower(strings.TrimSpace(one.Name())) }
	named := map[string]int{}
	for _, one := range acts {
		named[called(one)]++
	}
	apart, err := w.apartByAccount(ctx, acts, func(a, b store.Person) bool {
		return called(a) == called(b) && strings.EqualFold(strings.TrimSpace(a.RealName), strings.TrimSpace(b.RealName)) &&
			max(joined[a.PK]-joined[b.PK], joined[b.PK]-joined[a.PK]) < int64((24*time.Hour).Seconds())
	})
	if err != nil {
		return account.Heirs{}, err
	}
	find := strings.ToLower(strings.TrimSpace(ask.Find))
	for _, one := range acts {
		if one.Role == "primary_owner" || one.AccountID == ask.By && !heirs.Alone || !strings.Contains(strings.ToLower(one.Name()), find) {
			continue
		}
		if heirs.More = ask.Most > 0 && len(heirs.People) == ask.Most; heirs.More {
			break
		}
		heir := account.Heir{ID: one.ID, Name: one.Name(), Role: one.Role}
		if named[called(one)] > 1 {
			heir.Joined = joined[one.PK]
			if full := strings.TrimSpace(one.RealName); full != strings.TrimSpace(one.Name()) {
				heir.FullName = full
			}
			heir.Apart = apart[one.PK]
		}
		heirs.People = append(heirs.People, heir)
	}
	return heirs, nil
}

// apartByAccount is what tells those of some people apart who look alike in all
// the workspace shows of them: their account's address, or their ID where it
// has none. Only the server's owner reads it, who sees every account's address
// on the server's own page.
func (w *web) apartByAccount(ctx context.Context, people []store.Person, alike func(a, b store.Person) bool) (map[int64]string, error) {
	apart, ids := map[int64]string{}, []string{}
	for _, one := range people {
		if slices.ContainsFunc(people, func(other store.Person) bool { return other.PK != one.PK && alike(one, other) }) {
			apart[one.PK], ids = one.ID, append(ids, one.AccountID)
		}
	}
	if w.checks.Accounts == nil {
		return apart, nil
	}
	for some := range slices.Chunk(ids, account.MostAccounts) {
		accounts, err := w.checks.Accounts(ctx, account.AccountsWanted{IDs: some, Most: len(some)})
		if err != nil {
			return nil, err
		}
		for _, one := range people {
			if at := slices.IndexFunc(accounts, func(of account.Account) bool { return of.UserID == one.AccountID }); apart[one.PK] != "" && at >= 0 && accounts[at].Email != "" {
				apart[one.PK] = accounts[at].Email
			}
		}
	}
	return apart, nil
}

func (w *web) handedOnByServer(ctx context.Context, data *store.Store, hand account.WorkspaceHandOn) (func(context.Context), error) {
	workspace, about, err := w.ownedWorkspace(ctx, data, hand.Workspace)
	if err != nil {
		return nil, err
	}
	me := caller{data: data, account: account.Identity{UserID: hand.By.UserID, Name: hand.By.Name, Email: hand.By.Email}, workspace: workspace}
	// They may be nobody the messenger has seen.
	if me.user, err = data.UserOfAccount(ctx, hand.By.UserID); err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	var from, to store.Person
	looksAfter := []store.Person{}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		// As they are at this very change: who is a full member, and whether
		// anyone else is.
		people, err := writer.People(workspace)
		if err != nil {
			return err
		}
		from, to, looksAfter = store.Person{}, store.Person{}, looksAfter[:0]
		others := []store.Person{}
		for _, one := range people {
			switch {
			case one.ID == hand.To:
				to = one
			case fullMember(one) && one.AccountID != hand.By.UserID:
				others = append(others, one)
			}
			if one.Role == "primary_owner" {
				from = one
			} else if one.ID != hand.To && one.AccountID != hand.By.UserID && fullMember(one) && isAdmin(one.Role) {
				looksAfter = append(looksAfter, one)
			}
		}
		if to.PK == 0 || !fullMember(to) || to.Role == "primary_owner" {
			return account.ErrNotAnHeir
		}
		if acts, err := w.acting(ctx, []store.Person{to}, 1); err != nil {
			return err
		} else if len(acts) == 0 {
			return account.ErrNotAnHeir
		}
		if to.AccountID == hand.By.UserID {
			if acts, err := w.acting(ctx, others, 1); err != nil {
				return err
			} else if len(acts) > 0 {
				return account.ErrOtherHeirs
			}
		}
		if err := writer.HandWorkspaceOn(workspace, from.PK, to.PK); err != nil {
			return err
		}
		details := map[string]any{"by_server_owner": true, "previous_role": to.Role}
		if from.PK != 0 {
			details["previous_owner"] = userEntity(from)["user"]
		}
		if err := w.whoCouldAct(ctx, people, details); err != nil {
			return err
		}
		if err := w.ownerPassed(writer, me, to, details); err != nil {
			return err
		}
		return hand.Keep(about, to.AccountID)
	}); err != nil {
		return nil, err
	}
	return func(ctx context.Context) { w.tellHandedOn(ctx, me, from, to, looksAfter) }, nil
}

// mostOffNamed is the most members whose accounts were off a record names.
const mostOffNamed = 100

// whoCouldAct adds to a record how many of a workspace's full members could act
// at that time, and whose accounts were off on the server: turning one off is the
// server's to keep a record of, which a workspace's own people don't read.
func (w *web) whoCouldAct(ctx context.Context, people []store.Person, details map[string]any) error {
	full := slices.DeleteFunc(slices.Clone(people), func(one store.Person) bool { return !fullMember(one) })
	acts, err := w.acting(ctx, full, 0)
	if err != nil {
		return err
	}
	may := map[int64]bool{}
	for _, one := range acts {
		may[one.PK] = true
	}
	off := []map[string]string{}
	for _, one := range full {
		if !may[one.PK] && len(off) < mostOffNamed {
			off = append(off, map[string]string{"id": one.ID, "name": one.Name()})
		}
	}
	details["active_members"] = len(acts)
	if len(off) > 0 {
		details["suspended_members"], details["suspended_member_count"] = off, len(full)-len(acts)
	}
	return nil
}

// tellHandedOn tells of a workspace the server's owner handed on, in their
// own direct messages: its new primary owner, whoever was, and the others who
// look after it. Every screen of it reads the two of them again.
func (w *web) tellHandedOn(ctx context.Context, me caller, from, to store.Person, looksAfter []store.Person) {
	changed := []store.Person{to}
	told := map[string][]store.Person{"serverTo": {to}, "serverOthers": looksAfter}
	if from.PK != 0 {
		changed = append(changed, from)
		if !from.Deactivated {
			told["serverFrom"] = []store.Person{from}
		}
	}
	for _, person := range changed {
		// It is handed on already: a screen not told reads them again as it opens.
		_ = w.placeChanged(ctx, me, person)
	}
	for line, people := range told {
		for _, person := range people {
			words := ownershipWords[w.writtenFor(ctx, person.AccountID)]
			theirs := caller{data: me.data, user: store.User{PK: person.PK, ID: person.ID}, workspace: me.workspace}
			w.tellOwn(ctx, theirs, fmt.Sprintf(words[line], me.account.Name, me.workspace.Name, to.Name()), w.origin()+adminAddress(me.workspace.ID, "members"), words["open"])
		}
	}
}

// What they are told: the server's owner (%[1]s), the workspace (%[2]s) and
// its new primary owner (%[3]s).
func init() {
	for language, words := range map[string]map[string]string{
		delivery.Korean: {
			"serverTo":     "서버 소유자 %[1]s님이 %[2]s 워크스페이스의 소유권을 넘겨 이제 주 소유자입니다.",
			"serverFrom":   "서버 소유자 %[1]s님이 %[2]s 워크스페이스의 소유권을 %[3]s님에게 넘겼습니다. 이제 소유자입니다.",
			"serverOthers": "서버 소유자 %[1]s님이 %[2]s 워크스페이스의 소유권을 %[3]s님에게 넘겼습니다.",
		},
		delivery.English: {
			"serverTo":     "%[1]s, the server’s owner, transferred the workspace %[2]s to you: you are its primary owner now.",
			"serverFrom":   "%[1]s, the server’s owner, transferred the workspace %[2]s to %[3]s. You are one of its owners now.",
			"serverOthers": "%[1]s, the server’s owner, transferred the workspace %[2]s to %[3]s.",
		},
	} {
		for line, said := range words {
			ownershipWords[language][line] = said
		}
	}
}
