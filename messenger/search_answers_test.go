package messenger

import (
	"slices"
	"testing"
)

// A search answers in Slack's shape: each kind's matches with paging and
// pagination, a message found with its iid and score, and a file found
// whole, as files.info has it — where it shows and its permalink.
func TestSearchAnswersAsSlack(t *testing.T) {
	routes, service, _ := listServer(t)
	filesFor(service)
	const admin = "admin00000000001"
	plans := channelOf(t, routes, admin, "plans")
	for _, text := range []string{"zebra one", "zebra two"} {
		ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": text}), "post")
	}
	file := textFile(t, routes, admin, plans, "zebra.txt", "synthetic")

	messages := ok(t, call(t, routes, admin, "search.messages", map[string]string{"query": "zebra", "count": "1"}), "search.messages")["messages"].(map[string]any)
	pagination, _ := messages["pagination"].(map[string]any)
	// The two that say it, and the one whose file is called it.
	for name, want := range map[string]float64{"first": 1, "last": 1, "page": 1, "page_count": 3, "per_page": 1, "total_count": 3} {
		if pagination[name] != want {
			t.Fatalf("pagination's %s: %v", name, pagination)
		}
	}
	if paging := messages["paging"].(map[string]any); paging["pages"] != float64(3) || paging["total"] != float64(3) {
		t.Fatalf("paging: %v", paging)
	}
	match := messages["matches"].([]any)[0].(map[string]any)
	if iid, _ := match["iid"].(string); len(iid) != 36 || match["score"] == nil || match["channel"].(map[string]any)["is_shared"] != false {
		t.Fatalf("a message found: %v", match)
	}

	files := ok(t, call(t, routes, admin, "search.files", map[string]string{"query": "zebra"}), "search.files")["files"].(map[string]any)
	if files["pagination"] == nil {
		t.Fatalf("the files' pagination: %v", files)
	}
	found := files["matches"].([]any)[0].(map[string]any)
	channels, _ := found["channels"].([]any)
	if found["id"] != file || !slices.Contains(channels, any(plans)) || found["shares"] == nil || found["permalink"] == "" || found["is_public"] != true {
		t.Fatalf("a file found: %v", found)
	}
}

// A message found is marked as it is in its conversation: what is pinned there for everyone, what is saved for the one
// who saved it — so what can be done with it is the same from a search.
func TestSearchAnswersWithItsMarks(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	general := channelOf(t, routes, admin, "general")
	ts := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": general, "text": "zebra pinned"}), "post")["ts"].(string)
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": general, "text": "zebra plain"}), "post")
	ok(t, call(t, routes, admin, "pins.add", map[string]string{"channel": general, "timestamp": ts}), "pins.add")
	ok(t, call(t, routes, admin, "stars.add", map[string]string{"channel": general, "timestamp": ts}), "stars.add")
	for who, saved := range map[string]any{admin: true, member: nil} {
		found := ok(t, call(t, routes, who, "search.messages", map[string]string{"query": "zebra"}), "search.messages")["messages"].(map[string]any)["matches"].([]any)
		if len(found) != 2 {
			t.Fatalf("%s found %d", who, len(found))
		}
		for _, one := range found {
			match, pinned := one.(map[string]any), one.(map[string]any)["ts"] == ts
			if (match["pinned_to"] != nil) != pinned || match["is_starred"] != map[bool]any{true: saved}[pinned] {
				t.Fatalf("marks of what %s found: %v", who, match)
			}
		}
	}
}
