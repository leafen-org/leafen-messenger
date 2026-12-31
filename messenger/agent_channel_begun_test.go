package messenger

import (
	"slices"
	"strings"
	"testing"
)

// A code channel is made with its first message in it, or not at all: what may not be
// said leaves no channel, no mark on the message it was to be of, and no file put
// where nobody finds it.
func TestACodeChannelIsBegunWholeOrNotAtAll(t *testing.T) {
	const admin, member = "admin00000000001", "member0000000002"
	routes, service, _ := listServer(t)
	filesFor(service)
	file := theFile(t)
	channel := channelOf(t, routes, admin, "general-work")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": channel}), "join")
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": strings.ReplaceAll(codeAgentManifest, "\n", "")}), "create")["app_id"].(string)
	bot := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	botUser := ok(t, asToken(t, routes, bot, "auth.test", nil), "who")["user_id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": channel, "users": botUser}), "invite")
	asked := func(text string) string {
		return ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": channel, "text": text}), "ask")["ts"].(string)
	}
	short, whole := asked("Synthetic: fix the login page"), asked(strings.Repeat("synthetic words ", maxText/16))
	first := func(code string) map[string]any {
		t.Helper()
		said := ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": code}), "history")["messages"].([]any)
		if len(said) != 1 {
			t.Fatalf("it begins with %d messages: %v", len(said), said)
		}
		return said[0].(map[string]any)
	}

	tables := []string{"conversations", "conversation_members", "messages", "files", "file_shares", "audit_events"}
	before := allOf(t, file, tables...)
	for name, refused := range map[string]struct {
		why  string
		args map[string]string
	}{
		"words too long":                {"msg_too_long", map[string]string{"name": "Long", "text": strings.Repeat("a", maxText+1)}},
		"words too long of a message":   {"msg_too_long", map[string]string{"text": strings.Repeat("a", maxText+1), "origin_channel_id": channel, "origin_message_ts": short}},
		"a file there is none of":       {"file_not_found", map[string]string{"name": "File", "text": "Synthetic", "files": `[{"id":"F0NONE"}]`}},
		"files that are none":           {"invalid_arguments", map[string]string{"name": "File", "text": "Synthetic", "files": `{`}},
		"a private one, words too long": {"msg_too_long", map[string]string{"name": "Long", "is_private": "true", "text": strings.Repeat("a", maxText+1)}},
	} {
		refused.args["app_id"] = app
		if got := call(t, routes, member, "agents.conversations.start", refused.args); got["error"] != refused.why {
			t.Errorf("%s: %v", name, got)
		}
		if after := allOf(t, file, tables...); !slices.Equal(before, after) {
			t.Fatalf("%s: refused, it left something all the same", name)
		}
	}

	begun := ok(t, call(t, routes, member, "agents.conversations.start", map[string]string{"app_id": app, "text": "Synthetic: and the footer", "origin_channel_id": channel, "origin_message_ts": short}), "begun")["channel_id"].(string)
	if said := first(begun)["text"].(string); !strings.HasPrefix(said, "<@"+botUser+"> Synthetic: and the footer") || !strings.HasSuffix(said, "> Synthetic: fix the login page") {
		t.Errorf("what it begins with: %q", said)
	}
	marked := ok(t, call(t, routes, member, "conversations.replies", map[string]string{"channel": channel, "ts": short}), "marked")["messages"].([]any)[0].(map[string]any)
	if cards, _ := marked["attachments"].([]any); len(cards) != 1 || cards[0].(map[string]any)["agent_channel_unfurl"].(map[string]any)["channel_id"] != begun {
		t.Errorf("the message it was made of: %v", marked)
	}
	// By itself, with a file put in it.
	upload := uploadFor(t, routes, "plan.txt", func(method string, args map[string]string) map[string]any {
		return call(t, routes, member, method, args)
	})
	filed := ok(t, call(t, routes, member, "agents.conversations.start", map[string]string{"app_id": app, "name": "Filed", "text": "Synthetic: read this", "files": `[{"id":"` + upload + `"}]`}), "with a file")["channel_id"].(string)
	if files, _ := first(filed)["files"].([]any); len(files) != 1 || files[0].(map[string]any)["name"] != "plan.txt" {
		t.Errorf("the file it begins with: %v", files)
	}
	// One of a message as long as any may be: its quote gives way to what is asked.
	long := ok(t, call(t, routes, member, "agents.conversations.start", map[string]string{"app_id": app, "text": "Synthetic: do this", "origin_channel_id": channel, "origin_message_ts": whole}), "of a long message")["channel_id"].(string)
	if said := first(long)["text"].(string); !strings.HasPrefix(said, "<@"+botUser+"> Synthetic: do this") || len(said) != maxText {
		t.Errorf("of a long message: %d letters", len(said))
	}
	agents := ok(t, asToken(t, routes, bot, "agents.conversations.create", map[string]any{"origin_channel_id": channel, "origin_message_ts": whole}), "an agent's of a long message")["channel_id"].(string)
	if said := first(agents)["text"].(string); len(said) != maxText {
		t.Errorf("an agent's of a long message: %d letters", len(said))
	}
}
