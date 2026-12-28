package messenger

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
)

// An app shows words to one person where it may post, as it says them to all. In
// a channel only administrators post in it is refused both; what answers someone
// who ran its command or posted a link of its domain goes there all the same.
func TestAppShowsOnePersonWhereItMayPost(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	var mu sync.Mutex
	shown := []string{}
	before := service.web.live.Heard
	service.web.live.Heard = func(event realtime.Event) {
		if text, _ := event["text"].(string); event["is_ephemeral"] == true {
			mu.Lock()
			shown = append(shown, text)
			mu.Unlock()
		}
		if before != nil {
			before(event)
		}
	}
	came := func(text string) bool {
		mu.Lock()
		defer mu.Unlock()
		return has(shown, text)
	}
	manifest := `{"display_information":{"name":"Desk"},"features":{"bot_user":{"display_name":"deskbot"},"unfurl_domains":["desk.test"],
		"slash_commands":[{"command":"/desk","description":"Desk"}]},
		"oauth_config":{"scopes":{"bot":["chat:write","commands","links:read","links:write"]}},"settings":{"socket_mode_enabled":true,"interactivity":{"is_enabled":true}}}`
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": manifest}), "create")["app_id"].(string)
	bot := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	own := ok(t, call(t, routes, admin, "apps.tokens.create", map[string]string{"app_id": app}), "own token")["app_token"].(string)
	answers := make(chan string, 1)
	connect(t, routes, own, func(told map[string]any) any {
		if payload, _ := told["payload"].(map[string]any); told["type"] == "slash_commands" {
			answers <- payload["response_url"].(string)
			return map[string]any{}
		}
		return nil
	})
	itself := ok(t, asToken(t, routes, bot, "auth.test", nil), "auth.test")["user_id"].(string)
	news := channelOf(t, routes, admin, "news")
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": news, "users": ids[member] + "," + itself}), "invite")
	keep := func(prefs string) {
		t.Helper()
		ok(t, call(t, routes, admin, "admin.conversations.setConversationPrefs", map[string]string{"channel_id": news, "prefs": prefs}), "prefs")
	}
	at := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": news, "text": "See <https://desk.test/7>"}), "post")["ts"].(string)
	alone := func(text, thread string) string {
		t.Helper()
		args := map[string]any{"channel": news, "user": ids[member], "text": text}
		if thread != "" {
			args["thread_ts"] = thread
		}
		got := asToken(t, routes, bot, "chat.postEphemeral", args)
		why, _ := got["error"].(string)
		return why
	}
	all := func(text, thread string) string {
		t.Helper()
		args := map[string]any{"channel": news, "text": text}
		if thread != "" {
			args["thread_ts"] = thread
		}
		why, _ := asToken(t, routes, bot, "chat.postMessage", args)["error"].(string)
		return why
	}

	if why := alone("In the open", ""); why != "" {
		t.Fatalf("where everyone posts: %q", why)
	}
	until(t, "shown where everyone posts", func() bool { return came("In the open") })
	for _, one := range []struct{ prefs, channel, thread string }{
		{`{"who_can_post":{"type":["admin"]},"can_thread":{"type":["admin"]}}`, "restricted_action_read_only_channel", "restricted_action_non_threadable_channel"},
		{`{"who_can_post":{"type":["admin"]},"can_thread":null}`, "restricted_action_thread_only_channel", ""},
		{`{"who_can_post":{"type":["admin"],"user":["` + itself + `"]},"can_thread":null}`, "", ""},
	} {
		keep(one.prefs)
		if why, said := alone("To one", ""), all("To all", ""); why != one.channel || said != one.channel {
			t.Fatalf("%s: to one %q, to all %q", one.prefs, why, said)
		}
		if why, said := alone("To one there", at), all("To all there", at); why != one.thread || said != one.thread {
			t.Fatalf("%s, in a thread: to one %q, to all %q", one.prefs, why, said)
		}
	}

	// What answers someone.
	keep(`{"who_can_post":{"type":["admin"]},"can_thread":{"type":["admin"]}}`)
	ok(t, call(t, routes, member, "apps.commands.run", map[string]string{"channel": news, "command": "/desk", "text": "x"}), "command")
	back, err := url.Parse(<-answers)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, back.Path, strings.NewReader(`{"text":"Your command's answer"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	routes.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"ok":true`) {
		t.Fatalf("answering a command: %d %s", response.Code, response.Body.String())
	}
	until(t, "the command's answer", func() bool { return came("Your command's answer") })
	ok(t, asToken(t, routes, bot, "chat.unfurl", map[string]any{"channel": news, "ts": at, "user_auth_required": true, "user_auth_message": "Sign in to Desk"}), "asking to sign in")
	until(t, "the way to sign in", func() bool { return came("Sign in to Desk") })
}
