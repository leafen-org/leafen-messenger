package messenger

import (
	"slices"
	"testing"
)

// TestWorkflowLetIntoChannel publishes a workflow that writes in a channel
// kept to administrators for posting: one of them publishing it has it among
// those who post there, said by a line once; a member publishing theirs
// changes nothing of the channel.
func TestWorkflowLetIntoChannel(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	news, open := channelOf(t, routes, admin, "news"), channelOf(t, routes, admin, "open")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": news}), "join")
	ok(t, call(t, routes, admin, "admin.conversations.setConversationPrefs", map[string]string{"channel_id": news, "prefs": `{"who_can_post":"type:admin"}`}), "administrators alone")
	posts := func(channel string) []any {
		prefs := ok(t, call(t, routes, admin, "admin.conversations.getConversationPrefs", map[string]string{"channel_id": channel}), "prefs")["prefs"].(map[string]any)
		who, _ := prefs["who_can_post"].(map[string]any)
		people, _ := who["user"].([]any)
		return people
	}
	lines := func(channel string) int {
		count := 0
		for _, message := range ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any) {
			if message.(map[string]any)["subtype"] == "channel_posting_permissions" {
				count++
			}
		}
		return count
	}
	link := map[string]any{"type": "link"}
	writes := func(channel string) map[string]any {
		return step("say", "send_channel", map[string]any{"channel": channel, "message": words("News")})
	}
	workflowOf(t, routes, member, "Theirs", link, writes(news))
	if got := posts(news); len(got) != 0 || lines(news) != 1 {
		t.Fatalf("a member's workflow changed the channel: %v, %d lines", got, lines(news))
	}
	workflow, _ := workflowOf(t, routes, admin, "Ours", link, writes(news), step("again", "send_channel", map[string]any{"channel": news, "message": words("More")}), step("there", "send_channel", map[string]any{"channel": open, "message": words("Open")}))
	bot := ok(t, call(t, routes, admin, "workflows.info", map[string]string{"workflow_id": workflow}), "info")["workflow"].(map[string]any)["bot"]
	if got := posts(news); !slices.Contains(got, bot) || len(got) != 1 || lines(news) != 2 {
		t.Fatalf("not among those who post there: %v of %v, %d lines", bot, got, lines(news))
	}
	if got := posts(open); len(got) != 0 || lines(open) != 0 {
		t.Fatalf("a channel open to everyone changed: %v", got)
	}
	ok(t, call(t, routes, admin, "workflows.publish", map[string]string{"workflow_id": workflow}), "again")
	if lines(news) != 2 {
		t.Fatalf("said again: %d", lines(news))
	}
}
