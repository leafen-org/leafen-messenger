package messenger

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// slowToAnswer answers what was said in a channel kept elsewhere only once that
// server's own telling of it is here.
type slowToAnswer struct {
	http.RoundTripper
	told func(text string) bool
}

func (s slowToAnswer) RoundTrip(request *http.Request) (*http.Response, error) {
	body := []byte{}
	if request.Body != nil {
		body, _ = io.ReadAll(request.Body)
		request.Body = io.NopCloser(bytes.NewReader(body))
	}
	answer, err := s.RoundTripper.RoundTrip(request)
	for _, text := range []string{"by an app", "by a workflow"} {
		for until := time.Now().Add(5 * time.Second); err == nil && strings.Contains(string(body), text) && !s.told(text) && time.Now().Before(until); {
			time.Sleep(5 * time.Millisecond)
		}
	}
	return answer, err
}

// What an app or a workflow says in a copy is its own there however soon the server
// keeping the channel tells it back: its buttons are pressed.
func TestBotsMessageToldBeforeItIsAnswered(t *testing.T) {
	s := newSharing(t, "open")
	s.share()
	read := func(text string) map[string]any {
		messages, _ := callAt(t, s.atB, lineMember, "mo@b.test", "conversations.history", map[string]string{"channel": s.channel})["messages"].([]any)
		for _, one := range messages {
			if message := one.(map[string]any); message["text"] == text {
				return message
			}
		}
		return nil
	}
	s.b.web.appClient.Transport = slowToAnswer{s.b.web.appClient.Transport, func(text string) bool { return read(text) != nil }}

	asAda := func(method string, args map[string]string) map[string]any {
		t.Helper()
		return ok(t, callAt(t, s.atB, lineAdmin, "ada@a.test", method, args), method)
	}
	app := asAda("apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Poller"},"features":{"bot_user":{"display_name":"poller"}},
		"oauth_config":{"scopes":{"bot":["chat:write","chat:write.public"]}}}`})["app_id"].(string)
	token := asAda("apps.install", map[string]string{"app_id": app})["bot_token"].(string)
	// Asked where the other server reaches it.
	inside := http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		request.Host = strings.TrimSuffix(strings.TrimPrefix(s.atB, "http://"), "/messenger")
		s.b.web.inside.ServeHTTP(response, request)
	})
	bot := ok(t, asToken(t, inside, token, "auth.test", nil), "auth.test")["bot_id"]
	ok(t, asToken(t, inside, token, "chat.postMessage", map[string]any{"channel": s.channel, "text": "by an app"}), "posted")
	if got := read("by an app")["bot_id"]; bot == nil || got != bot {
		t.Fatalf("the app's message is of the bot %v, not %v", got, bot)
	}

	send := step("pick", "send_channel", map[string]any{"channel": s.channel, "message": words("by a workflow"), "buttons": []map[string]any{{"id": "yes", "label": "Yes"}}})
	definition, _ := json.Marshal(map[string]any{"trigger": map[string]any{"type": "link"}, "steps": []map[string]any{send,
		step("done", "send_channel", map[string]any{"channel": s.channel, "message": words("picked {{pick.button}}")})}})
	workflow := asAda("workflows.create", map[string]string{"title": "Pick", "definition": string(definition)})["workflow_id"].(string)
	asAda("workflows.publish", map[string]string{"workflow_id": workflow})
	asAda("workflows.triggers.trip", map[string]string{"workflow_id": workflow})
	eventually(t, "what the workflow says", func() bool { return read("by a workflow") != nil })
	said := read("by a workflow")
	if said["bot_id"] != workflow {
		t.Fatalf("the workflow's message is of the bot %v, not %v", said["bot_id"], workflow)
	}
	value := ""
	for _, block := range said["blocks"].([]any) {
		for _, one := range block.(map[string]any)["elements"].([]any) {
			if found, _ := one.(map[string]any)["value"].(string); found != "" {
				value = found
			}
		}
	}
	s.onB("workflows.steps.press", map[string]string{"channel": s.channel, "ts": said["ts"].(string), "value": value})
	eventually(t, "it goes on", func() bool { return read("picked Yes") != nil })
}
