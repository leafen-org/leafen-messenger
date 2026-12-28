package messenger

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// The workflows that do less than they did are told of once: to whoever published
// them, and to the administrators, a channel its reader doesn't see by no name.
func TestTellsOfWorkflowsThatDoLess(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	hidden := ok(t, call(t, routes, member, "conversations.create", map[string]string{"name": "synthetic-secret", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "conversations.invite", map[string]string{"channel": hidden, "users": ids[third]}), "invite")
	ok(t, call(t, routes, member, "admin.conversations.setConversationPrefs", map[string]string{"channel_id": hidden, "prefs": `{"can_set_topic":{"enabled":false}}`}), "prefs")
	link := map[string]any{"type": "link"}
	workflowOf(t, routes, third, "Held", link, step("do", "channel_topic", map[string]any{"channel": hidden, "topic": "New"}))
	workflowOf(t, routes, member, "Whole", link, step("do", "channel_topic", map[string]any{"channel": hidden, "topic": "New"}))
	ctx, w := context.Background(), service.web
	data := service.Data()
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found, err := w.lessenedIn(ctx, data, workspaces[0])
	if err != nil || len(found) != 1 || found[0].Title != "Held" {
		t.Fatalf("which do less: %v %v", found, err)
	}
	w.tellLessened(ctx, data, workspaces[0], found)
	told := func(who string) string {
		im := ok(t, call(t, routes, who, "conversations.open", map[string]string{"users": ids[who]}), "open")["channel"].(map[string]any)["id"].(string)
		messages, _ := json.Marshal(ok(t, call(t, routes, who, "conversations.history", map[string]string{"channel": im}), "history")["messages"])
		return string(messages)
	}
	if said := told(third); !strings.Contains(said, "Held") || !strings.Contains(said, hidden) || !strings.Contains(said, "Update a channel topic") {
		t.Fatalf("its publisher hears which, and where: %s", said)
	}
	if said := told(admin); !strings.Contains(said, "Held") || !strings.Contains(said, "private channel") || strings.Contains(said, hidden) || strings.Contains(said, "synthetic-secret") {
		t.Fatalf("an administrator hears of it, the channel unnamed: %s", said)
	}
	if said := told(member); strings.Contains(said, "Held") {
		t.Fatalf("someone else hears nothing: %s", said)
	}
	if untold, err := data.WorkflowRightsUntold(ctx); err != nil || untold {
		t.Fatalf("a file made now has nothing to tell: %v %v", untold, err)
	}
}
