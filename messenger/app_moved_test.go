package messenger

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/account"
)

// TestAnAgentAsksBeforeAnAppIsToldElsewhere moves the address an installed app
// hears its channels at: what is said in them goes there from then on, so an
// agent's person is asked first, told the address. What changes no address, and
// an app that is nowhere yet, asks nothing.
func TestAnAgentAsksBeforeAnAppIsToldElsewhere(t *testing.T) {
	routes, service, _ := listServer(t)
	service.web.appClient = newAppClient(func(netip.Addr) bool { return true })
	const admin = "admin00000000001"
	heard := make(chan string, 20)
	ear := httptest.NewTLSServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		said := struct{ Challenge string }{}
		_ = json.Unmarshal(body, &said)
		if strings.Contains(string(body), "for this channel alone") {
			heard <- request.URL.Path
		}
		_, _ = io.WriteString(response, said.Challenge)
	}))
	defer ear.Close()
	service.web.appClient = ear.Client()

	manifest := func(name, events, press, command string) string {
		commands := ""
		if command != "" {
			commands = `,"slash_commands":[{"command":"/look","description":"Look","url":"` + command + `"}]`
		}
		return `{"display_information":{"name":"` + name + `"},"features":{"bot_user":{"display_name":"docs"}` + commands + `},
			"oauth_config":{"scopes":{"bot":["channels:history","commands","chat:write"]}},"settings":{"event_subscriptions":{"request_url":"` + ear.URL + events + `","bot_events":["message.channels"]},
			"interactivity":{"is_enabled":true,"request_url":"` + press + `"}}}`
	}
	const press = "https://docs.example.com/press"
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": manifest("Docs", "/first", press, "")}), "app")["app_id"].(string)
	asks := func(name, manifest string) string {
		t.Helper()
		form := url.Values{"app_id": {app}, "manifest": {manifest}}
		request := httptest.NewRequest(http.MethodPost, Prefix+"api/apps.manifest.update", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if !AgentAsks(request) {
			return ""
		}
		question, err := service.AppQuestion(request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: admin, Name: "Ada Admin", SessionID: "s"})), "en")
		if err == account.ErrAppUnasked || errors.As(err, &account.AppRefusal{}) {
			return ""
		} else if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return question.Does + "\n" + strings.Join(question.Details, "\n")
	}
	if said := asks("nowhere yet", manifest("Docs", "/moved", press, "")); said != "" {
		t.Errorf("an app that is nowhere yet asks: %q", said)
	}
	bot := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	itself := ok(t, asToken(t, routes, bot, "auth.test", nil), "the bot")["user_id"].(string)
	room := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "room"}), "room")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": room, "users": itself}), "invite")

	if said := asks("a new name", manifest("Docs 2", "/first", press, "")); said != "" {
		t.Errorf("a change of no address asks: %q", said)
	}
	if said := asks("one the method refuses", manifest("Docs", "/moved", "", "")); said != "" {
		t.Errorf("a manifest that is wrong asks: %q", said)
	}
	for name, one := range map[string][2]string{
		"what it hears":   {manifest("Docs", "/moved", press, ""), ear.URL + "/moved"},
		"what is pressed": {manifest("Docs", "/first", "https://other.example.com/press", ""), "https://other.example.com/press"},
		"a command":       {manifest("Docs", "/first", press, "https://other.example.com/look"), "https://other.example.com/look"},
	} {
		if said := asks(name, one[0]); !strings.Contains(said, "‘Docs’") || !strings.Contains(said, one[1]) {
			t.Errorf("%s: %q doesn't say %s", name, said, one[1])
		}
	}
	ok(t, call(t, routes, admin, "apps.manifest.update", map[string]string{"app_id": app, "manifest": manifest("Docs", "/moved", press, "")}), "moved")
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": room, "text": "for this channel alone"}), "say")
	select {
	case at := <-heard:
		if at != "/moved" {
			t.Errorf("heard at %s", at)
		}
	case <-time.After(20 * time.Second):
		t.Error("what is said in its channel didn't go to the new address")
	}
}
