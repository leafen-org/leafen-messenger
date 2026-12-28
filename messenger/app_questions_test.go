package messenger

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
)

// TestAppQuestion words what an installed app asks its person, by the names
// they read.
func TestAppQuestion(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	plans, other := channelOf(t, routes, admin, "plans"), channelOf(t, routes, admin, "other")
	for _, channel := range []string{plans, other} {
		ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": channel}), "join")
	}
	said := ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": plans, "text": "The plan is late"}), "post")["ts"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": other, "users": ids[third]}), "invite")
	ask := func(method, language string, args map[string]string) (account.AppQuestion, error) {
		form := url.Values{}
		for name, value := range args {
			form.Set(name, value)
		}
		request := httptest.NewRequest(http.MethodPost, Prefix+"api/"+method, strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return service.AppQuestion(request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: member, Name: "Mo Member", SessionID: "s", App: account.App{ID: "app:test.notes"}})), language)
	}
	for _, one := range []struct {
		method, language string
		args             map[string]string
		does, detail     string
		final            bool
	}{
		{"chat.delete", "ko", map[string]string{"channel": plans, "ts": said}, "메시지 삭제 · #plans", "‘The plan is late’", true},
		{"chat.delete", "en", map[string]string{"channel": plans, "ts": said}, "Delete a message · #plans", "‘The plan is late’", true},
		{"conversations.invite", "en", map[string]string{"channel": plans, "users": ids[third]}, "Add people to a channel · #plans", "People to add: Tess Third", false},
	} {
		got, err := ask(one.method, one.language, one.args)
		if err != nil || got.Does != one.does || got.Final != one.final || len(got.Details) == 0 || got.Details[0] != one.detail {
			t.Errorf("%s: %+v %v", one.method, got, err)
		}
	}
	// What isn't there, or couldn't be done whatever they say, is answered,
	// and nobody is asked.
	for method, one := range map[string]struct {
		args map[string]string
		why  string
	}{
		"chat.delete":             {map[string]string{"channel": plans, "ts": "1.000001"}, "message_not_found"},
		"conversations.invite":    {map[string]string{"channel": other, "users": ids[third]}, "already_in_channel"},
		"conversations.kick":      {map[string]string{"channel": other, "user": ids[admin]}, "restricted_action"},
		"conversations.unarchive": {map[string]string{"channel": plans}, "not_archived"},
		"conversations.rename":    {map[string]string{"channel": plans, "name": "ours"}, "not_authorized"},
	} {
		refusal := account.AppRefusal{}
		if got, err := ask(method, "en", one.args); !errors.As(err, &refusal) || refusal.Body.(map[string]any)["error"] != one.why {
			t.Errorf("%s that can't be done: %+v %v", method, got, err)
		}
	}
	// A workflow's draft changes unasked; what starts it, going out with the
	// change, is asked about as publishing it is.
	starts, writes := map[string]any{"type": "link"}, step("say", "send_channel", map[string]any{"channel": plans, "message": words("News")})
	theirs, _ := workflowOf(t, routes, member, "Theirs", starts, writes)
	ours, _ := workflowOf(t, routes, admin, "Ours", starts, writes)
	if _, err := ask("workflows.update", "en", map[string]string{"workflow_id": theirs, "title": "Mine"}); !errors.Is(err, account.ErrAppUnasked) {
		t.Errorf("a draft is asked about: %v", err)
	}
	publishing, err := ask("workflows.publish", "en", map[string]string{"workflow_id": theirs})
	if got, failed := ask("workflows.update", "en", map[string]string{"workflow_id": theirs, "publish_trigger": "true"}); err != nil || failed != nil ||
		got.Does != publishing.Does || !slices.Equal(got.Details, publishing.Details) || got.Kind != publishing.Kind {
		t.Errorf("a start going out: %+v %v, and publishing %+v %v", got, failed, publishing, err)
	}
	refusal := account.AppRefusal{}
	if got, err := ask("workflows.update", "en", map[string]string{"workflow_id": ours, "publish_trigger": "true"}); !errors.As(err, &refusal) {
		t.Errorf("a start going out of another's: %+v %v", got, err)
	}
	// Every method AppRule asks about has its words; one open to apps has
	// none, as an agent's key is asked about nothing an installed app isn't
	// (writing where people outside read neither).
	for name, open := range appsMay {
		if _, worded := questions[name]; !open && !worded {
			t.Errorf("%s has no question", name)
		} else if open && worded {
			t.Errorf("%s has a question nobody is asked", name)
		}
	}
}
