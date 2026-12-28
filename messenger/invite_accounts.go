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

// "Add from this server's accounts", in the invite window and a new workspace's
// steps: the people an inviter picks from are those with an account on this
// server — as the server's directory lets the inviter find them, the one rule
// of whom a person finds that the drive's share dialog and the other services
// keep — and the people of the inviter's other workspaces, whom the messenger
// shows them anyway. Each picked comes into the invite field: as the address
// they are invited at, or by name where there is none to invite them at — many
// of a server's people came by a name alone —, and is put in at once
// (addAccount). Nothing outside the server is asked.

// ServerPerson is someone of the server as the server's directory lets a
// person find them: their account's ID, name, the address they are
// written to at ("" for one none of whose addresses is shared) and the path
// their picture answers at ("" for none).
type ServerPerson struct {
	ID, Name, Email, Photo string
}

// ServerPeople finds, for the account viewer, the people of the server a
// word of whose name or one of whose shared addresses starts with text —
// anyone, with no text —, at most most of them.
type ServerPeople func(ctx context.Context, viewer, text string, most int) ([]ServerPerson, error)

// UseServerPeople hands the messenger the server's directory; until it
// does, only the people of one's other workspaces are offered.
func (service *Service) UseServerPeople(find ServerPeople) {
	service.mu.Lock()
	defer service.mu.Unlock()
	service.serverPeople = find
}

func (service *Service) findServerPeople() ServerPeople {
	service.mu.RLock()
	defer service.mu.RUnlock()
	return service.serverPeople
}

// mostServerPeople is how many people one look offers.
const mostServerPeople = 50

// invitesAccounts are the people an inviter may add from the server, by
// name, each with whether they are already one of the workspace's — those
// can't be picked.
func (w *web) invitesAccounts(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, _, err := w.inviter(ctx, call)
	if err != nil {
		return nil, err
	}
	text := strings.ToLower(strings.TrimSpace(arg(call, "query")))
	members, err := me.data.People(ctx, me.workspace)
	if err != nil {
		return nil, err
	}
	// Those already here, by account and by address, as an invitation
	// finds them (invitesSend).
	here, hereAt := map[string]bool{}, map[string]bool{}
	for _, person := range members {
		if person.Role == "" || person.Invited {
			continue
		}
		if person.AccountID != "" {
			here[person.AccountID] = true
		}
		if person.Profile.Email != "" {
			hereAt[strings.ToLower(person.Profile.Email)] = true
		}
	}
	everyone, err := w.everyoneOf(ctx, me, "")
	if err != nil {
		return nil, err
	}
	// An address that isn't shown the inviter finds nobody, and isn't told.
	unaddressed, err := addressesOut(ctx, me, call, everyone)
	if err != nil {
		return nil, err
	}
	found, err := w.accountsFor(ctx, me, everyone, text, "", mostServerPeople)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(found, func(a, b ServerPerson) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	people := []inviteAccountWire{}
	for _, one := range found {
		member := here[one.ID] || hereAt[strings.ToLower(one.Email)]
		if unaddressed[one.ID] {
			one.Email = ""
		}
		people = append(people, inviteAccountWire{ID: one.ID, Name: one.Name, Email: one.Email, Image: one.Photo, IsMember: member})
	}
	return slackapi.Answer(inviteAccountsAnswer{People: people}), nil
}

// addressesOut takes out of people's profiles what isn't shown the caller, and
// says whose address that is, by their account.
func addressesOut(ctx context.Context, me caller, call *slackapi.Call, people []store.Person) (map[string]bool, error) {
	hides, err := hiddenFrom(ctx, me, call, numbersOf(people)...)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for at, person := range people {
		off := hides(person.PK)
		people[at], out[person.AccountID] = off.from(person), off["email"]
	}
	return out, nil
}

// accountsFor are the people an inviter may add from the server, a word of
// whose name or whose address starts with text; with an account's ID, that one
// alone. everyone are the people of the inviter's workspaces (everyoneOf), read
// once by whoever looks for many.
func (w *web) accountsFor(ctx context.Context, me caller, everyone []store.Person, text, id string, most int) ([]ServerPerson, error) {
	found := []ServerPerson{}
	seen := map[string]bool{me.account.UserID: true}
	keep := func(one ServerPerson) {
		if !seen[one.ID] && len(found) < most && (id == "" || one.ID == id) {
			seen[one.ID] = true
			found = append(found, one)
		}
	}
	if find := w.service.findServerPeople(); find != nil {
		people, err := find(ctx, me.account.UserID, text, most+1)
		if err != nil {
			return nil, err
		}
		for _, one := range people {
			keep(one)
		}
	}
	for _, person := range everyone {
		if person.Kind == "bot" || person.AccountID == "" || person.Invited || person.Deactivated ||
			person.AccountID != id && !startsWord(text, person.Name(), person.RealName, person.Profile.Email) {
			continue
		}
		keep(ServerPerson{ID: person.AccountID, Name: person.Name(), Email: person.Profile.Email, Photo: photoURL(person.Profile)})
	}
	return found, nil
}

// mostNamedAlike is how many people of one name an account is looked for among.
const mostNamedAlike = 1000

// accountFor is an account an inviter picked, looked for by its name as they
// find it (accountsFor): ErrNotFound for one they find nobody by, who isn't
// told to be on the server at all.
func (w *web) accountFor(ctx context.Context, me caller, everyone []store.Person, id string) (ServerPerson, error) {
	name, _ := w.accountName(ctx, id)
	if name == "" {
		return ServerPerson{}, store.ErrNotFound
	}
	found, err := w.accountsFor(ctx, me, everyone, strings.ToLower(strings.TrimSpace(name)), id, mostNamedAlike)
	if err != nil {
		return ServerPerson{}, err
	}
	if len(found) == 0 {
		return ServerPerson{}, store.ErrNotFound
	}
	return found[0], nil
}

// accountsPicked are the accounts a call names (accounts, by their IDs), as the
// inviter finds each: those with an address to be invited at, and those without
// one, or without one that is shown the inviter, who are put in at once — one
// they find nobody by with no name.
func (w *web) accountsPicked(ctx context.Context, me caller, call *slackapi.Call) (invited, put []ServerPerson, err error) {
	ids, err := names(call, "accounts")
	if err != nil {
		return nil, nil, err
	}
	// Each once, however often it is named.
	seen := map[string]bool{"": true}
	if ids = slices.DeleteFunc(ids, func(one string) bool { again := seen[one]; seen[one] = true; return again }); len(ids) == 0 {
		return nil, nil, nil
	}
	if len(ids) > mostInvites {
		return nil, nil, slackapi.Refuse("invalid_emails")
	}
	everyone, err := w.everyoneOf(ctx, me, "")
	if err != nil {
		return nil, nil, err
	}
	unaddressed, err := addressesOut(ctx, me, call, everyone)
	if err != nil {
		return nil, nil, err
	}
	for _, id := range ids {
		one, err := w.accountFor(ctx, me, everyone, id)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, nil, err
		}
		if one.Email != "" && !unaddressed[id] {
			invited = append(invited, one)
		} else {
			put = append(put, ServerPerson{ID: id, Name: one.Name})
		}
	}
	return invited, put, nil
}

// addable is an account an inviter picked as it may be added to the workspace,
// whose people are members, or why it can't be.
func (w *web) addable(ctx context.Context, picked ServerPerson, members []store.Person) ([]account.Account, string, error) {
	if picked.Name == "" {
		return nil, "user_not_found", nil
	}
	if why := notNew(members, func(person store.Person) bool { return person.AccountID == picked.ID }); why != "" {
		return nil, why, nil
	}
	if w.checks.Accounts == nil {
		return nil, "", slackapi.Refuse("service_unavailable")
	}
	people, err := w.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{picked.ID}, Most: 1})
	if err != nil {
		return nil, "", err
	}
	if len(people) == 0 || people[0].Suspended {
		return nil, "user_not_found", nil
	}
	return people, "", nil
}

// addAccount puts an account an inviter picked, whom no invitation can be sent
// to, in the workspace: as what the invitations sent with it say, and told the
// inviter's words in the direct messages between them.
func (w *web) addAccount(ctx context.Context, me caller, people []account.Account, as placing, words string) error {
	came, err := w.putAccountsIn(ctx, me, people, as)
	if err != nil || len(came) == 0 || words == "" {
		return err
	}
	return w.writeTo(ctx, me, came[0].PK, words)
}

// writeTo says some words to someone in the direct messages between them and
// the caller.
func (w *web) writeTo(ctx context.Context, me caller, to int64, words string) error {
	channel, err := w.directBetween(ctx, me, to)
	if err != nil {
		return err
	}
	if channel, err = me.data.ConversationByID(ctx, me.user.PK, me.workspace, channel.ID); err != nil {
		return err
	}
	_, _, err = w.say(ctx, me, channel, saying{text: slackEscape.Replace(words)}, nil)
	return err
}

// startsWord says whether a word of one of the names, or an address, starts
// with text — always, with none.
func startsWord(text string, words ...string) bool {
	if text == "" {
		return true
	}
	return slices.ContainsFunc(words, func(word string) bool {
		word = strings.ToLower(word)
		return strings.HasPrefix(word, text) || strings.Contains(word, " "+text)
	})
}
