package messenger

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// slackbotSaid is what the messenger's bot wrote someone, as it was sent.
func slackbotSaid(t *testing.T, routes http.Handler, who, id string) string {
	t.Helper()
	im := ok(t, call(t, routes, who, "conversations.open", map[string]string{"users": id}), "open")["channel"].(map[string]any)["id"].(string)
	messages, err := json.Marshal(ok(t, call(t, routes, who, "conversations.history", map[string]string{"channel": im}), "history")["messages"])
	if err != nil {
		t.Fatal(err)
	}
	return string(messages)
}

// A workflow a channel's rules came to keep from posting says so once, to
// whoever published it and to the administrators, a channel its reader doesn't
// see by no name; one that never posted there, to whoever published it alone.
func TestTellsOfAWorkflowKeptFromPosting(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	hidden := ok(t, call(t, routes, member, "conversations.create", map[string]string{"name": "synthetic-secret", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "conversations.invite", map[string]string{"channel": hidden, "users": ids[third]}), "invite")
	keep := func(prefs string) {
		t.Helper()
		ok(t, call(t, routes, member, "admin.conversations.setConversationPrefs", map[string]string{"channel_id": hidden, "prefs": prefs}), "prefs")
	}
	const only, anyone = `{"who_can_post":{"type":["admin"]}}`, `{"who_can_post":null}`
	link := map[string]any{"type": "link"}
	send := func(title string) string {
		id, _ := workflowOf(t, routes, third, title, link, step("say", "send_channel", map[string]any{"channel": hidden, "message": words(title)}))
		return id
	}
	ran := func(id string) string {
		t.Helper()
		return runEnds(t, hidden, id, func(method string, args map[string]string) map[string]any {
			return call(t, routes, third, method, args)
		})
	}
	told := func(who, title string) int {
		t.Helper()
		return strings.Count(slackbotSaid(t, routes, who, ids[who]), `"text":"`+title+`"`)
	}
	stopped := send("Stopped")
	if why := ran(stopped); why != "" {
		t.Fatalf("open to everyone: %q", why)
	}
	keep(only)
	for range 2 {
		if why := ran(stopped); why == "" {
			t.Fatal("kept to some, it posts")
		}
	}
	until(t, "both to be told", func() bool { return told(third, "Stopped") > 0 && told(admin, "Stopped") > 0 })
	if one, other, none := told(third, "Stopped"), told(admin, "Stopped"), told(member, "Stopped"); one != 1 || other != 1 || none != 0 {
		t.Fatalf("told %d times who published it, %d an administrator, %d someone else", one, other, none)
	}
	if said := slackbotSaid(t, routes, third, ids[third]); !strings.Contains(said, hidden) || !strings.Contains(said, "posting permissions") {
		t.Fatalf("its publisher hears where, and what to do: %s", said)
	}
	if said := slackbotSaid(t, routes, admin, ids[admin]); !strings.Contains(said, "private channel") || strings.Contains(said, hidden) || strings.Contains(said, "synthetic-secret") {
		t.Fatalf("an administrator hears of it, the channel unnamed: %s", said)
	}
	// Published again, it is told of again.
	keep(anyone)
	ok(t, call(t, routes, third, "workflows.unpublish", map[string]string{"workflow_id": stopped}), "unpublish")
	// When it was published is kept to the second.
	time.Sleep(1100 * time.Millisecond)
	ok(t, call(t, routes, third, "workflows.publish", map[string]string{"workflow_id": stopped}), "publish")
	keep(only)
	ran(stopped)
	until(t, "to be told again", func() bool { return told(third, "Stopped") == 2 })

	never := send("Never")
	ran(never)
	until(t, "its publisher to be told", func() bool { return told(third, "Never") == 1 })
	if found := told(admin, "Never"); found != 0 {
		t.Fatalf("an administrator is told of one that never posted there: %d", found)
	}
}
