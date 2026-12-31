package messenger

import (
	"fmt"
	"testing"
)

// Someone looks after one of their two workspaces, whichever they joined first:
// what they may there, their lists of workspaces and its channels say, and
// nothing of it holds in the other.
func TestRolesHoldWhereTheyAre(t *testing.T) {
	for _, looksAfter := range []string{"first", "second"} {
		t.Run(looksAfter, func(t *testing.T) {
			routes := server(t)
			const owner, crossed, member = "admin00000000001", "member0000000002", "member0000000003"
			made := func(name string) string {
				return ok(t, call(t, routes, owner, "admin.teams.create", map[string]string{"team_name": name, "team_domain": name, "team_discoverability": "open"}), "admin.teams.create")["team"].(string)
			}
			places := map[string]string{"first": made("first")}
			ids := map[string]string{}
			for _, one := range []string{crossed, member} {
				ids[one] = ok(t, call(t, routes, one, "auth.test", nil), "auth.test")["user_id"].(string)
			}
			places["second"] = made("second")
			for _, one := range []string{crossed, member} {
				ok(t, call(t, routes, owner, "admin.users.assign", map[string]string{"team_id": places["second"], "user_id": ids[one]}), "admin.users.assign")
			}
			ok(t, call(t, routes, owner, "admin.users.setAdmin", map[string]string{"team_id": places[looksAfter], "user_id": ids[crossed]}), "setAdmin")

			for _, raw := range ok(t, call(t, routes, crossed, "client.teams", nil), "client.teams")["teams"].([]any) {
				team := raw.(map[string]any)
				if admin, _ := team["is_admin"].(bool); admin != (team["id"] == places[looksAfter]) {
					t.Errorf("a workspace says its reader is its administrator, or doesn't: %v", team)
				}
			}
			for where, place := range places {
				in := func(name string) string {
					channel := ok(t, call(t, routes, owner, "conversations.create", map[string]string{"name": name + "-" + where, "team_id": place}), "conversations.create")["channel"].(map[string]any)["id"].(string)
					ok(t, call(t, routes, owner, "conversations.invite", map[string]string{"channel": channel, "users": ids[crossed] + "," + ids[member]}), "conversations.invite")
					return channel
				}
				channel, may := in("work"), where == looksAfter
				said := ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": channel, "text": "mine"}), "chat.postMessage")["ts"].(string)
				ok(t, call(t, routes, owner, "admin.conversations.setConversationPrefs", map[string]string{"channel_id": channel, "prefs": `{"who_can_post":{"type":["admin"]}}`}), "setConversationPrefs")
				rules := ok(t, call(t, routes, crossed, "conversations.rules", map[string]string{"channel": channel}), "conversations.rules")
				for _, key := range []string{"may_post", "may_rename", "may_take_out"} {
					if told, _ := rules[key].(bool); told != may {
						t.Errorf("%s in the %s for who looks after the %s: %v", key, where, looksAfter, rules[key])
					}
				}
				for _, one := range []struct {
					method string
					args   map[string]string
				}{
					{"chat.postMessage", map[string]string{"channel": channel, "text": "theirs"}},
					{"chat.delete", map[string]string{"channel": channel, "ts": said}},
					{"admin.roles.addAssignments", map[string]string{"role_id": "Rl0A", "entity_ids": channel, "user_ids": ids[member]}},
					{"conversations.rename", map[string]string{"channel": channel, "name": "renamed-" + where}},
					{"conversations.kick", map[string]string{"channel": channel, "user": ids[member]}},
					{"admin.conversations.convertToPrivate", map[string]string{"channel_id": channel}},
				} {
					if got := call(t, routes, crossed, one.method, one.args); (got["ok"] == true) != may {
						t.Errorf("%s in the %s by who looks after the %s: %v", one.method, where, looksAfter, fmt.Sprint(got))
					}
				}
			}
		})
	}
}

// A guest of the workspace they came to first looks after their second: in its
// channels nothing is kept from them as from a guest, and in the first's
// everything is still. And a member of the first who is a guest of the second
// is one in the second's channels.
func TestGuestsAreGuestsWhereTheyAre(t *testing.T) {
	routes := server(t)
	const owner, crossed, other = "admin00000000001", "member0000000002", "member0000000003"
	first := ok(t, call(t, routes, owner, "admin.teams.create", map[string]string{"team_name": "First", "team_domain": "first"}), "admin.teams.create")["team"].(string)
	ids := map[string]string{}
	for _, one := range []string{crossed, other} {
		ids[one] = ok(t, call(t, routes, one, "auth.test", nil), "auth.test")["user_id"].(string)
	}
	second := ok(t, call(t, routes, owner, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "admin.teams.create")["team"].(string)
	channels := map[string]string{}
	for where, place := range map[string]string{"first": first, "second": second} {
		channels[where] = ok(t, call(t, routes, owner, "conversations.create", map[string]string{"name": "work-" + where, "team_id": place}), "conversations.create")["channel"].(map[string]any)["id"].(string)
	}
	for _, one := range []string{crossed, other} {
		ok(t, call(t, routes, owner, "admin.users.assign", map[string]string{"team_id": second, "user_id": ids[one]}), "admin.users.assign")
	}
	ok(t, call(t, routes, owner, "admin.users.setAdmin", map[string]string{"team_id": second, "user_id": ids[crossed]}), "setAdmin")
	for _, one := range []struct{ where, team, user, beside string }{{"first", first, ids[crossed], "second"}, {"second", second, ids[other], "first"}} {
		ok(t, call(t, routes, owner, "admin.users.setGuest", map[string]string{"team_id": one.team, "user_id": one.user, "channel_ids": channels[one.where]}), "setGuest")
		ok(t, call(t, routes, owner, "conversations.invite", map[string]string{"channel": channels[one.beside], "users": one.user}), "conversations.invite")
	}
	for _, one := range []struct {
		who, where string
		may        bool
	}{{crossed, "first", false}, {crossed, "second", true}, {other, "first", true}, {other, "second", false}} {
		channel := channels[one.where]
		if got := call(t, routes, one.who, "conversations.setTopic", map[string]string{"channel": channel, "topic": "About " + one.where}); (got["ok"] == true) != one.may {
			t.Errorf("%s says what the %s is about: %v", one.who, one.where, got)
		}
	}
	if got := call(t, routes, crossed, "conversations.rename", map[string]string{"channel": channels["second"], "name": "renamed"}); got["ok"] != true {
		t.Errorf("an administrator of the second renames its channel: %v", got)
	}
}

// A channel's workspace decides, whichever workspace of theirs a call names
// (team_id) and whichever they came to first: a guest there is one all the
// same, a private channel begun again stays there with its people, and who
// looks after another workspace is told of none of those who manage it.
func TestAChannelsWorkspaceDecides(t *testing.T) {
	routes := server(t)
	const owner, crossed, elsewhere, there = "admin00000000001", "member0000000002", "member0000000003", "member0000000004"
	first := ok(t, call(t, routes, owner, "admin.teams.create", map[string]string{"team_name": "First", "team_domain": "first"}), "admin.teams.create")["team"].(string)
	ids := map[string]string{}
	for _, one := range []string{crossed, elsewhere, there} {
		ids[one] = ok(t, call(t, routes, one, "auth.test", nil), "auth.test")["user_id"].(string)
	}
	second := ok(t, call(t, routes, owner, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "admin.teams.create")["team"].(string)
	for _, one := range []string{crossed, elsewhere, there} {
		ok(t, call(t, routes, owner, "admin.users.assign", map[string]string{"team_id": second, "user_id": ids[one]}), "admin.users.assign")
	}
	ok(t, call(t, routes, owner, "admin.users.setAdmin", map[string]string{"team_id": first, "user_id": ids[elsewhere]}), "setAdmin")
	// One who is in the second alone.
	ok(t, call(t, routes, owner, "admin.users.remove", map[string]string{"team_id": first, "user_id": ids[there]}), "admin.users.remove")

	channel := ok(t, call(t, routes, owner, "conversations.create", map[string]string{"name": "kept", "team_id": second, "is_private": "true"}), "conversations.create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, owner, "conversations.invite", map[string]string{"channel": channel, "users": ids[crossed] + "," + ids[there]}), "conversations.invite")
	if told := ok(t, call(t, routes, elsewhere, "admin.roles.listAssignments", nil), "listAssignments")["role_assignments"].([]any); len(told) > 0 {
		t.Errorf("an administrator of the first is told who manages the second's channels: %v", told)
	}
	if told := ok(t, call(t, routes, owner, "admin.roles.listAssignments", nil), "listAssignments")["role_assignments"].([]any); len(told) != 1 {
		t.Errorf("an owner of both is told who manages their channels: %v", told)
	}

	fresh := ok(t, call(t, routes, crossed, "conversations.startOver", map[string]string{"channel": channel}), "conversations.startOver")["channel"].(map[string]any)["id"].(string)
	if places := ok(t, call(t, routes, crossed, "conversations.info", map[string]string{"channel": fresh}), "conversations.info")["channel"].(map[string]any)["shared_team_ids"]; fmt.Sprint(places) != fmt.Sprint([]any{second}) {
		t.Errorf("a channel of the second (%s) begun again is in %v", second, places)
	}
	if got := call(t, routes, there, "conversations.info", map[string]string{"channel": fresh}); got["ok"] != true {
		t.Errorf("one of the second alone isn't in the channel begun again: %v", got)
	}

	ok(t, call(t, routes, owner, "admin.users.setGuest", map[string]string{"team_id": second, "user_id": ids[crossed], "channel_ids": fresh}), "setGuest")
	theirs := ok(t, call(t, routes, crossed, "conversations.create", map[string]string{"name": "theirs", "team_id": first}), "conversations.create")["channel"].(map[string]any)["id"].(string)
	for _, team := range []string{"", first, second} {
		for method, args := range map[string]map[string]string{"conversations.setTopic": {"topic": "Theirs"}, "conversations.archive": {}, "conversations.retention.info": {}} {
			args["channel"] = fresh
			if team != "" {
				args["team_id"] = team
			}
			if got := call(t, routes, crossed, method, args); got["ok"] == true {
				t.Errorf("%s by a guest of the second, naming %q: %v", method, team, got)
			}
			args["channel_id"] = theirs
			if got := call(t, routes, crossed, method, args); got["ok"] == true {
				t.Errorf("%s by a guest of the second, naming %q and a channel of the first beside: %v", method, team, got)
			}
		}
	}
}
