package messenger

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
)

// TestEveryChangeAboutAppsAsksOrSaysWhy: a change about apps either asks an
// agent's person or says why it doesn't, never both; one in neither list asks.
func TestEveryChangeAboutAppsAsksOrSaysWhy(t *testing.T) {
	_, service := serverWith(t)
	known := service.web.api.Names()
	for _, name := range known {
		if !aboutApps(name) || !slackapi.MethodChanges(name) {
			continue
		}
		_, asks := adminQuestions[name]
		if _, unasked := appUnasked[name]; asks == unasked {
			t.Errorf("%s: asked %v, unasked %v: put it in one list", name, asks, unasked)
		}
		if got := AgentAsks(httptest.NewRequest(http.MethodPost, Prefix+"api/"+name, nil)); got != asks {
			t.Errorf("%s: an agent's key asks %v", name, got)
		}
	}
	for name := range appUnasked {
		if !slices.Contains(known, name) || !aboutApps(name) || !slackapi.MethodChanges(name) {
			t.Errorf("%s is no change about apps", name)
		}
	}
	service.web.api.Handle("apps.forgotten.letIn", changing(service.web.oauthAllow))
	if !AgentAsks(httptest.NewRequest(http.MethodPost, Prefix+"api/apps.forgotten.letIn", nil)) {
		t.Error("a way in made and forgotten in both lists isn't asked about")
	}
}

// TestAnAgentAsksBeforeItLetsAnAppIn words what an agent's person is asked
// before an app is let in by its address and before a program is handed a token
// that makes and installs apps, and answers what would be refused, or lets
// nothing in, without asking anyone.
func TestAnAgentAsksBeforeItLetsAnAppIn(t *testing.T) {
	routes, service, _ := listServer(t)
	const admin = "admin00000000001"
	made := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Docs"},"features":{"bot_user":{"display_name":"Docs"}},
		"oauth_config":{"redirect_urls":["https://docs.example.com/back"],"scopes":{"bot":["chat:write"],"user":["openid","channels:read"]}}}`}), "app")
	client := made["credentials"].(map[string]any)["client_id"].(string)
	ticket := ok(t, call(t, routes, admin, "apps.hosted.generateAuthTicket", map[string]string{"no_rotation": "true"}), "ticket")["ticket"].(string)
	allow := func(more ...string) map[string]string {
		args := map[string]string{"client_id": client, "scope": "chat:write", "user_scope": "channels:read", "redirect_uri": "https://docs.example.com/back"}
		for at := 0; at < len(more); at += 2 {
			args[more[at]] = more[at+1]
		}
		return args
	}
	const programs = "makes, changes, installs and deletes apps in your name without asking"
	for name, one := range map[string]struct {
		method string
		args   map[string]string
		says   []string
		error  string
	}{
		"an app":                {method: "oauth.v2.allow", args: allow(), says: []string{"Let an app in", "‘Docs’", "chat:write, channels:read", "act in your name", "docs.example.com"}},
		"signing in with":       {method: "oauth.v2.allow", args: allow("scope", "", "user_scope", "openid"), says: []string{"‘Docs’", "told who you are"}},
		"a no":                  {method: "oauth.v2.allow", args: allow("denied", "true")},
		"an app there isn't":    {method: "oauth.v2.allow", args: allow("client_id", "1.2"), error: "invalid_client_id"},
		"an address not its":    {method: "oauth.v2.allow", args: allow("redirect_uri", "https://other.example.com/"), error: "bad_redirect_uri"},
		"one not over the org":  {method: "oauth.v2.allow", args: allow("is_enterprise_install", "true"), error: "org_deploy_not_enabled"},
		"a configuration token": {method: "apps.configTokens.create", says: []string{programs}},
		"the command line":      {method: "apps.hosted.authTicket.allow", args: map[string]string{"ticket": ticket}, says: []string{programs, "until it is revoked"}},
		"a ticket there isn't":  {method: "apps.hosted.authTicket.allow", args: map[string]string{"ticket": "x"}, error: "invalid_ticket"},
	} {
		form := url.Values{}
		for field, value := range one.args {
			form.Set(field, value)
		}
		request := httptest.NewRequest(http.MethodPost, Prefix+"api/"+one.method, strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if !AgentAsks(request) {
			t.Errorf("%s: isn't asked about", name)
		}
		question, err := service.AppQuestion(request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: admin, Name: "Ada Admin", SessionID: "s"})), "en")
		switch refusal, refused := err.(account.AppRefusal); {
		case one.error != "":
			if body, _ := refusal.Body.(map[string]any); !refused || body["error"] != one.error {
				t.Errorf("%s: %v, not %s", name, err, one.error)
			}
		case one.says == nil:
			if err != account.ErrAppUnasked {
				t.Errorf("%s: asked %q, %v", name, question.Does, err)
			}
		default:
			said := question.Does + "\n" + strings.Join(question.Details, "\n")
			for _, words := range one.says {
				if err != nil || !strings.Contains(said, words) {
					t.Errorf("%s: %q, %v: not said: %s", name, said, err, words)
				}
			}
			if question.Kind != "" {
				t.Errorf("%s: a yes to one is offered for an hour", name)
			}
		}
	}
}
