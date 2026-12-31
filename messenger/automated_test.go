package messenger

import (
	"strings"
	"testing"
	"time"
)

// A workspace's automated messages and channel prefixes: a keyword said as
// words of its own in a channel gets the workspace's answer in its name; the
// same letters inside another word don't; an answer isn't answered. Prefixes
// start as three and are added and taken away; administrators may keep both to
// themselves.
func TestAutomated(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	plans := channelOf(t, routes, admin, "plans")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	saved := ok(t, call(t, routes, member, "team.autoReplies.save", map[string]string{"keywords": "wifi, the password", "replies": "Ask the desk\nIt's on the wall"}), "save")
	id := saved["auto_reply"].(map[string]any)["id"].(string)
	if list := ok(t, call(t, routes, admin, "team.autoReplies.list", nil), "list")["auto_replies"].([]any); len(list) != 1 {
		t.Fatalf("the automated messages: %v", list)
	}
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "What's the WiFi?"}), "post")
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "wifiless here"}), "post")
	answers := func() []map[string]any {
		found := []map[string]any{}
		for _, raw := range ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": plans}), "history")["messages"].([]any) {
			if one := raw.(map[string]any); one["subtype"] == "slackbot_response" {
				found = append(found, one)
			}
		}
		return found
	}
	var got []map[string]any
	for at := time.Now(); time.Since(at) < 3*time.Second; time.Sleep(20 * time.Millisecond) {
		if got = answers(); len(got) > 0 {
			break
		}
	}
	time.Sleep(100 * time.Millisecond)
	if got = answers(); len(got) != 1 || got[0]["username"] != "Team" || !strings.Contains("Ask the desk It's on the wall", got[0]["text"].(string)) {
		t.Fatalf("the workspace's answers: %v", got)
	}
	ok(t, call(t, routes, member, "team.autoReplies.remove", map[string]string{"id": id}), "remove")

	prefixes := ok(t, call(t, routes, member, "team.channelPrefixes.list", nil), "prefixes")["prefixes"].([]any)
	if len(prefixes) != 3 || prefixes[0].(map[string]any)["prefix"] != "work" || prefixes[0].(map[string]any)["added_by"] != nil {
		t.Fatalf("the first prefixes: %v", prefixes)
	}
	ok(t, call(t, routes, member, "team.channelPrefixes.add", map[string]string{"prefix": "Ops", "description": "Running things"}), "add")
	if got := call(t, routes, member, "team.channelPrefixes.add", map[string]string{"prefix": "ops"}); got["error"] != "already_exists" {
		t.Fatalf("a prefix twice: %v", got)
	}
	if got := call(t, routes, member, "team.channelPrefixes.add", map[string]string{"prefix": "much-too-long"}); got["error"] != "invalid_arguments" {
		t.Fatalf("a prefix past ten letters: %v", got)
	}
	ok(t, call(t, routes, member, "team.channelPrefixes.remove", map[string]string{"prefix": "work"}), "remove")
	if prefixes := ok(t, call(t, routes, member, "team.channelPrefixes.list", nil), "prefixes")["prefixes"].([]any); len(prefixes) != 3 {
		t.Fatalf("after one added and one taken away: %v", prefixes)
	}

	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"auto_replies":"admins"}`}), "rules")
	if got := call(t, routes, member, "team.channelPrefixes.add", map[string]string{"prefix": "x"}); got["error"] != "restricted_action" {
		t.Fatalf("a member where administrators alone change them: %v", got)
	}
}

// Whoever may change something of a workspace's customize page is told so with
// the workspace: an administrator always, a guest never, a member while the
// automated messages and the prefixes, or adding emoji, are theirs — or an
// emoji they added is there to take away.
func TestWhoCustomizes(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	plans := channelOf(t, routes, admin, "plans")
	ok(t, call(t, routes, admin, "admin.users.setGuest", map[string]string{"user_id": ids[third], "channel_ids": plans}), "a guest")
	want := func(when string, wanted map[string]bool) {
		t.Helper()
		for who, may := range wanted {
			team := ok(t, call(t, routes, who, "client.teams", nil), "client.teams")["teams"].([]any)[0].(map[string]any)
			if said, _ := team["customizes"].(bool); said != may {
				t.Errorf("%s, %s customizes: %v", when, who, said)
			}
		}
	}
	rules := func(set string) {
		t.Helper()
		ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": set}), "rules")
	}
	want("as it comes", map[string]bool{admin: true, member: true, third: false})
	rules(`{"auto_replies":"admins"}`)
	want("their emoji alone", map[string]bool{admin: true, member: true, third: false})
	ok(t, call(t, routes, member, "emoji.add", map[string]string{"mode": "alias", "name": "look", "alias_for": "eyes"}), "an emoji of theirs")
	rules(`{"emoji":"admins"}`)
	want("one they added", map[string]bool{admin: true, member: true, third: false})
	ok(t, call(t, routes, member, "emoji.remove", map[string]string{"name": "look"}), "taken away")
	want("nothing", map[string]bool{admin: true, member: false, third: false})
	if got := call(t, routes, member, "team.autoReplies.save", map[string]string{"keywords": "hi", "replies": "hello"}); got["error"] != "restricted_action" {
		t.Errorf("a member kept from them: %v", got)
	}
	rules(`{"auto_replies":"all"}`)
	want("the messages alone", map[string]bool{admin: true, member: true, third: false})
}
