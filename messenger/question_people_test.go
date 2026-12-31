package messenger

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
)

// TestQuestionsTellNamesakesApart: a question about one of two people who go
// by one name says which: by what the workspace shows that is theirs alone,
// else their ID, and to a guest nothing that says there is another they don't
// see. One alone in their name is called by it alone.
func TestQuestionsTellNamesakesApart(t *testing.T) {
	routes, service, ids := listServerChecked(t, onlyAsked)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	plans, other := channelOf(t, routes, admin, "plans"), channelOf(t, routes, admin, "other")
	ask := func(who, method string, args map[string]string) string {
		t.Helper()
		form := url.Values{}
		for name, value := range args {
			form.Set(name, value)
		}
		request := httptest.NewRequest(http.MethodPost, Prefix+"api/"+method, strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		got, err := service.AppQuestion(request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: who, SessionID: "s"})), "en")
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		return strings.Join(append([]string{got.Does}, got.Details...), "\n")
	}
	set := func(who, method string, args map[string]string) {
		t.Helper()
		ok(t, call(t, routes, who, method, args), method)
	}
	settings := func(value string) { t.Helper(); set(admin, "admin.settings.set", map[string]string{"settings": value}) }
	role := func() string { return ask(admin, "admin.users.setAdmin", map[string]string{"user_id": ids[member]}) }
	says := func(got, want string) {
		t.Helper()
		if !strings.Contains(got, want) {
			t.Errorf("%q doesn't say %q", got, want)
		}
	}

	says(role(), "‘Mo Member’")
	set(member, "users.profile.set", map[string]string{"profile": `{"real_name":"Kim Min","display_name":"kim","title":"Design"}`})
	set(third, "users.profile.set", map[string]string{"profile": `{"real_name":"Kim Minseo","display_name":"kim","title":"Sales"}`})
	says(role(), "‘kim (Kim Min)’")
	set(third, "users.profile.set", map[string]string{"profile": `{"real_name":"Kim Min"}`})
	settings(`{"display_email_addresses":"none"}`)
	says(role(), "‘kim (Design)’")
	says(ask(admin, "admin.workspace.transferOwnership", map[string]string{"user_id": ids[third]}), "‘kim (Sales)’")
	says(ask(admin, "conversations.invite", map[string]string{"channel": plans, "users": ids[member] + "," + ids[third]}), "kim (Design), kim (Sales)")
	says(ask(admin, "admin.users.session.resetBulk", map[string]string{"user_ids": ids[member] + "," + ids[third]}), "‘kim (Design)’, ‘kim (Sales)’")
	set(third, "users.profile.set", map[string]string{"profile": `{"title":"Design"}`})
	says(role(), "‘kim ("+ids[member]+")’")

	// A guest of a channel one of two isn't in is told nothing of there being two.
	set(admin, "users.profile.set", map[string]string{"profile": `{"real_name":"Kim Min","display_name":"kim"}`})
	set(third, "users.profile.set", map[string]string{"profile": `{"real_name":"Gil Guest","display_name":""}`})
	set(admin, "conversations.invite", map[string]string{"channel": other, "users": ids[third]})
	set(admin, "admin.users.setGuest", map[string]string{"user_id": ids[third], "channel_ids": other})
	canvas := ok(t, call(t, routes, third, "canvases.create", map[string]string{"title": "Plan"}), "a canvas")["canvas_id"].(string)
	shares := map[string]string{"canvas_id": canvas, "access_level": "read", "user_ids": ids[admin]}
	if got := ask(third, "canvases.access.set", shares); !strings.Contains(got, ": kim\n") {
		t.Errorf("a guest who sees one of two: %q", got)
	}
	set(admin, "conversations.invite", map[string]string{"channel": other, "users": ids[member]})
	says(ask(third, "canvases.access.set", shares), "kim ("+ids[admin]+")")
}

// TestAppManagersAskedByName: what an agent asks before it changes who looks
// after a workspace's apps names who would, whatever part of it is sent.
func TestAppManagersAskedByName(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	group := ok(t, call(t, routes, admin, "usergroups.create", map[string]string{"name": "Builders", "handle": "builders"}), "a group")["usergroup"].(map[string]any)["id"].(string)
	asks := func(settings, want string) {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, Prefix+"api/admin.settings.set", strings.NewReader(url.Values{"settings": {settings}}.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		got, err := service.AppQuestion(request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: admin, SessionID: "s"})), "en")
		if err != nil {
			t.Fatalf("%s: %v", settings, err)
		}
		if said := strings.Join(got.Details, "\n"); want == "" && strings.Contains(said, "App managers") || !strings.Contains(said, want) {
			t.Errorf("%s: %q doesn't say %q", settings, said, want)
		}
	}
	asks(`{"stats_only_admins":true}`, "")
	asks(`{"app_managers":""}`, "App managers: Workspace owners only → Owners and admins")
	asks(`{"app_managers":"owners"}`, "App managers: Workspace owners only")
	asks(`{"app_managers":"chosen"}`, "App managers: Workspace owners only")
	asks(`{"app_managers":"chosen","app_managers_chosen":["`+ids[member]+`","`+group+`"]}`, "you choose — Mo Member, Builders")
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"app_managers":"chosen","app_managers_chosen":["` + ids[member] + `"]}`}), "choose")
	asks(`{"app_managers_chosen":["`+group+`"]}`, "you choose — Builders")
}
