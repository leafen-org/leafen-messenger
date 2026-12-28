package messenger

import (
	"fmt"
	"testing"
	"time"
)

const orderlyManifest = `{
	"display_information": {"name": "Orderly"},
	"features": {"bot_user": {"display_name": "Orderly"}, "app_home": {"messages_tab_enabled": true},
		"assistant_view": {"assistant_description": "Answers"}, "unfurl_domains": ["tracker.test"]},
	"oauth_config": {"scopes": {"bot": ["assistant:write", "chat:write", "im:history", "links:read", "links:write", "channels:read", "channels:history", "app_mentions:read"]}},
	"settings": {"socket_mode_enabled": true, "event_subscriptions": {"bot_events": ["assistant_thread_started", "message.im", "message.channels", "link_shared",
		"app_home_opened", "channel_created", "member_joined_channel"]}}}`

// TestAppHearsInOrder has an app told of things in the order they happened,
// however slowly it answers: that a conversation with it began before what was
// written in it, a message before the links in it, and its home opened after
// what was said before.
func TestAppHearsInOrder(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin = "admin00000000001"
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": orderlyManifest}), "create")["app_id"].(string)
	bot := ok(t, asToken(t, routes, ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string), "auth.test", nil), "the bot")["user_id"].(string)
	own := ok(t, call(t, routes, admin, "apps.tokens.create", map[string]string{"app_id": app}), "own token")["app_token"].(string)
	heard := connect(t, routes, own, func(map[string]any) any { time.Sleep(20 * time.Millisecond); return nil })
	plans := channelOf(t, routes, admin, "plans")
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": plans, "users": bot}), "invite")

	want, links := []string{"channel_created", "member_joined_channel"}, 0
	for i := range 6 {
		link := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": fmt.Sprintf("See <https://tracker.test/%d>", i)}), "a link")["ts"].(string)
		thread := ok(t, call(t, routes, admin, "apps.threads.start", map[string]string{"app_id": app}), "start")
		channel, ts := thread["channel"].(string), thread["thread_ts"].(string)
		said := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": channel, "thread_ts": ts, "text": "How is it?"}), "ask")["ts"].(string)
		want = append(want, "message "+link, "assistant_thread_started "+ts, "message "+ts, "message "+said)
	}
	ok(t, call(t, routes, admin, "apps.home.open", map[string]string{"app_id": app}), "its home")
	want = append(want, "app_home_opened")
	came := map[string]bool{}
	for at := 0; at < len(want) || links < 6; {
		told := heard.next(t, "events_api")["event"].(map[string]any)
		got := told["type"].(string)
		switch thread, _ := told["assistant_thread"].(map[string]any); {
		case got == "link_shared":
			// The links of a message are told of beside what goes on, after it.
			if links++; !came["message "+told["message_ts"].(string)] {
				t.Fatalf("it hears of links before their message: %v", told)
			}
			continue
		case told["subtype"] == "channel_join" || told["hidden"] == true:
			continue
		case got == "message":
			got += " " + told["ts"].(string)
		case thread != nil:
			got += " " + thread["thread_ts"].(string)
		}
		if at == len(want) || got != want[at] {
			t.Fatalf("the %d. thing it heard is %q, of %v", at+1, got, want)
		}
		came[got] = true
		at++
	}
}
