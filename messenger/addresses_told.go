package messenger

import (
	"context"
	"maps"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
)

// People's email addresses are told to an app only as far as whoever let it
// in said yes to that: reading who is there (users:read) says nothing of
// their addresses, which are a scope of their own. An installed app that uses
// the messenger as a person is told no one's but that person's: neither its
// review nor the person who lets it says anything of them, and it asks no
// scope. A person's own sign-in or key reads what the person sees.

const addressScope = "users:read.email"

// toldAddresses says whether who calls is told people's addresses: anyone but
// an app's token without the scope, and an installed app.
func toldAddresses(call *slackapi.Call) bool {
	if call.Token == nil {
		return call.Person.App.ID == ""
	}
	return call.Token.Scopes[addressScope]
}

// registerAddressesTold puts it behind the methods that answer whole people.
// Finding someone by their address asks the scope before it answers
// (slackapi's asks).
func (w *web) registerAddressesTold(api *slackapi.API) {
	api.After(usersInfoMethod, withoutAddresses)
	api.After(usersListMethod, withoutAddresses)
	for _, method := range []string{usersInfoMethod, usersListMethod, usersInfosMethod, usersLookupByEmailMethod, usersProfileGetMethod} {
		api.After(method, withoutOthersAddresses)
	}
	// Who may read a person's profile reads the address on it; of the person
	// an app acts for, it is told theirs only with the scope.
	api.After(usersProfileGetMethod, func(ctx context.Context, call *slackapi.Call, result slackapi.Result) (slackapi.Result, error) {
		if call.Token == nil {
			return result, nil
		}
		me, err := w.people.member(ctx, call)
		if err != nil {
			return nil, err
		}
		if whose := arg(call, "user"); whose != "" && whose != me.user.ID {
			return result, nil
		}
		return withoutAddresses(ctx, call, result)
	})
}

// withoutAddresses is an answer as its app is told it: whole with the scope,
// else its people without their addresses, saying so and what is needed —
// an app that read them before learns why they are gone. Someone who has none
// has no such field.
func withoutAddresses(_ context.Context, call *slackapi.Call, result slackapi.Result) (slackapi.Result, error) {
	if call.Token == nil {
		return result, nil
	}
	plain, err := slackapi.Plain(result)
	if err != nil {
		return nil, err
	}
	answer, _ := plain.(map[string]any)
	kept, let := 0, toldAddresses(call)
	people := []any{answer, answer["user"]}
	if members, ok := answer["members"].([]any); ok {
		people = append(people, members...)
	}
	for _, one := range people {
		// On their profile, or beside their name where they are told in brief.
		person, _ := one.(map[string]any)
		profile, _ := person["profile"].(map[string]any)
		for _, says := range []map[string]any{person, profile} {
			address, said := says["email"].(string)
			if said && (address == "" || !let) {
				delete(says, "email")
			}
			if address != "" && !let {
				kept++
			}
		}
	}
	if kept > 0 {
		meta, ok := answer["response_metadata"].(map[string]any)
		if !ok {
			meta = map[string]any{}
			answer["response_metadata"] = meta
		}
		answer["needed"] = addressScope
		meta["messages"] = []string{"[WARN] People's email addresses are left out: this token wasn't granted " + addressScope +
			". Whoever looks after the app adds the scope, and it is installed again."}
	}
	return answer, nil
}

// withoutOthersAddresses is an answer as an installed app is told it: its
// people's addresses empty, and named in "withheld", but the one of the person
// it asks as.
func withoutOthersAddresses(_ context.Context, call *slackapi.Call, result slackapi.Result) (slackapi.Result, error) {
	if call.Person.App.ID == "" {
		return result, nil
	}
	plain, err := slackapi.Plain(result)
	if err != nil {
		return nil, err
	}
	answer, _ := plain.(map[string]any)
	people := []any{answer, answer["user"]}
	for _, name := range []string{"members", "users"} {
		if several, ok := answer[name].([]any); ok {
			people = append(people, several...)
		}
	}
	for _, one := range people {
		person, _ := one.(map[string]any)
		profile, _ := person["profile"].(map[string]any)
		for _, says := range []map[string]any{person, profile} {
			if address, _ := says["email"].(string); address != "" && !strings.EqualFold(address, call.Person.Email) {
				says["email"], says[keyWithheld] = "", []string{"email"}
			}
		}
	}
	return answer, nil
}

// personTold is a person as an event tells them to an app granted some
// scopes: without their address where addresses aren't among them.
func personTold(person map[string]any, scopes []string) map[string]any {
	profile, ok := person["profile"].(map[string]any)
	if address, said := profile["email"]; !ok || !said || address != "" && slices.Contains(scopes, addressScope) {
		return person
	}
	person, profile = maps.Clone(person), maps.Clone(profile)
	delete(profile, "email")
	person["profile"] = profile
	return person
}

// toldPeople are where an event tells of someone with their profile: who it
// is of, and who asked for, took or decided an invitation to share a
// channel; its inviter is in the invitation.
var toldPeople = []string{"user", "actor", "accepting_user", "approving_user", "declining_user"}

// addressesTold is an event as an app granted some scopes is told it.
func addressesTold(event realtime.Event, scopes []string) realtime.Event {
	told := event
	put := func(name string, value map[string]any) {
		if person, _ := event[name].(map[string]any); person != nil {
			told = maps.Clone(told)
			told[name] = value
		}
	}
	for _, name := range toldPeople {
		person, _ := event[name].(map[string]any)
		put(name, personTold(person, scopes))
	}
	if invite, _ := event["invite"].(map[string]any); invite != nil {
		if by, _ := invite["inviting_user"].(map[string]any); by != nil {
			invite = maps.Clone(invite)
			invite["inviting_user"] = personTold(by, scopes)
			put("invite", invite)
		}
	}
	return told
}
