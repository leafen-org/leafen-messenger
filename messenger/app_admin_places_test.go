package messenger

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// By each method an app may trade its code by, the token given for the yes of
// the organization's primary owner over all of it administers, as does the one
// it is refreshed for, and neither does one of a yes for a workspace.
func TestAppsAdministerByEachWayToTrade(t *testing.T) {
	const owner, back = "admin00000000001", "https://overseer.test/back"
	for _, method := range []string{"oauth.v2.access", "oauth.v2.user.access", "openid.connect.token"} {
		t.Run(method, func(t *testing.T) {
			routes, _, _ := listServer(t)
			manifest := strings.Replace(strings.Replace(overseerManifest, "ROTATES", "true", 1), `"users:read"`, `"openid", "users:read"`, 1)
			made := ok(t, call(t, routes, owner, "apps.manifest.create", map[string]string{"manifest": manifest}), "make the app")
			client := made["credentials"].(map[string]any)
			proof := map[string]string{"client_id": client["client_id"].(string), "client_secret": client["client_secret"].(string)}
			trade := func(more map[string]string) (string, map[string]any) {
				t.Helper()
				asked := map[string]string{"client_id": proof["client_id"], "redirect_uri": back, "user_scope": "openid,users:read,admin.users:read"}
				for key, value := range more {
					asked[key] = value
				}
				to, err := url.Parse(ok(t, call(t, routes, owner, "oauth.v2.allow", asked), "allow")["redirect"].(string))
				if err != nil {
					t.Fatal(err)
				}
				given := ok(t, call(t, routes, "", method, map[string]string{"client_id": proof["client_id"], "client_secret": proof["client_secret"],
					"code": to.Query().Get("code"), "redirect_uri": back}), "trade")
				if person, is := given["authed_user"].(map[string]any); is {
					given = person
				}
				return given["access_token"].(string), given
			}
			token, given := trade(map[string]string{"is_enterprise_install": "true"})
			if got := administersBy(t, routes, token); got != "" {
				t.Fatalf("over the organization: %q", got)
			}
			if said, told := given["scope"].(string); told && !strings.Contains(said, "admin.users:read") {
				t.Fatalf("over the organization, it is told %q", said)
			}
			if refresh, _ := given["refresh_token"].(string); method != "openid.connect.token" {
				again := ok(t, call(t, routes, "", method, map[string]string{"client_id": proof["client_id"], "client_secret": proof["client_secret"],
					"grant_type": "refresh_token", "refresh_token": refresh}), "refresh")
				if got := administersBy(t, routes, again["access_token"].(string)); got != "" {
					t.Fatalf("refreshed: %q", got)
				}
			}
			token, given = trade(nil)
			if got := administersBy(t, routes, token); got != "missing_scope" {
				t.Fatalf("in a workspace: %q", got)
			}
			if said, told := given["scope"].(string); told && strings.Contains(said, "admin.") {
				t.Fatalf("in a workspace, it is told %q", said)
			}
		})
	}
}

// What an app does to an organization of several workspaces is a record of the
// one its call names, as when its primary owner does it from the screens: the
// owner of one alone reads those of theirs.
func TestAppsDoingsAreRecordedWhereTheyWereDone(t *testing.T) {
	routes, service, ids, app := overseeing(t, false)
	const owner, other = "admin00000000001", "member0000000002"
	first := ok(t, call(t, routes, owner, "auth.test", nil), "who")["team_id"].(string)
	second := ok(t, call(t, routes, owner, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "the second")["team"].(string)
	ok(t, call(t, routes, owner, "admin.users.assign", map[string]string{"team_id": second, "user_id": ids[other]}), "into the second")
	token, _, _ := lets(t, routes, owner, app, true)
	last := func() store.Audited {
		t.Helper()
		list, _, err := service.Data().AuditedLike(t.Context(), firstOrg(t, service), store.AuditAsk{Limit: 1})
		if err != nil || len(list) == 0 {
			t.Fatalf("the log: %v, %v", list, err)
		}
		return list[0]
	}
	for _, place := range []string{first, second} {
		ok(t, call(t, routes, owner, "admin.users.setAdmin", map[string]string{"team_id": place, "user_id": ids[other]}), "by hand")
		byHand := last()
		ok(t, asToken(t, routes, token, "admin.users.setRegular", map[string]any{"team_id": place, "user_id": ids[other]}), "by the app")
		byApp := last()
		if byHand.Place != place || byApp.Place != place {
			t.Errorf("done in %s: a record of %q by hand and of %q by the app", place, byHand.Place, byApp.Place)
		}
		if byHand.App != "" || !strings.Contains(byApp.App, app) {
			t.Errorf("done through: %q by hand and %q by the app", byHand.App, byApp.App)
		}
	}
}

// An agent of the organization's primary owner is let install an app that asks
// to administer, by either way in: its question says that isn't opened, and it
// isn't.
func TestAnAgentsInstallOpensNoAdministering(t *testing.T) {
	routes, service, _, app := overseeing(t, false)
	const owner = "admin00000000001"
	manifest := strings.Replace(strings.Replace(overseerManifest, "ROTATES", "false", 1), `"users:read"`, `"chat:write", "users:read"`, 1)
	ok(t, call(t, routes, owner, "apps.manifest.update", map[string]string{"app_id": app, "manifest": manifest}), "what its bot and its person are both given")
	client := ok(t, call(t, routes, owner, "apps.info", map[string]string{"app_id": app}), "the app")["app"].(map[string]any)["credentials"].(map[string]any)
	for method, args := range map[string]url.Values{
		"apps.install":   {"app_id": {app}, "is_enterprise_install": {"true"}},
		"oauth.v2.allow": {"client_id": {client["client_id"].(string)}, "is_enterprise_install": {"true"}},
	} {
		asked := func(yes bool) *http.Request {
			request := httptest.NewRequest(http.MethodPost, Prefix+"api/"+method, strings.NewReader(args.Encode()))
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			return request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: owner, Name: "Ada Admin", ConnectionID: "c", AppYes: yes}))
		}
		if !AgentAsks(asked(false)) {
			t.Fatalf("%s isn't asked about", method)
		}
		question, err := service.AppQuestion(asked(false), "en")
		if said := strings.Join(question.Details, "\n"); err != nil || !strings.Contains(said, "admin.users:write") || !strings.Contains(said, "This doesn’t let it administer the organization.") {
			t.Fatalf("%s asks %q, %v", method, said, err)
		}
		if said := strings.Join(question.Details, "\n"); strings.Count(said, "chat:write") != 1 {
			t.Fatalf("%s names what its bot and its person are both to be given twice: %q", method, said)
		}
		response, got := httptest.NewRecorder(), map[string]any{}
		routes.ServeHTTP(response, asked(true))
		if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil || got["ok"] != true {
			t.Fatalf("%s, said yes to: %v, %v", method, got, err)
		}
		token, _ := got["user_token"].(string)
		if back, _ := got["redirect"].(string); back != "" {
			_, code, _ := strings.Cut(back, "code=")
			given := ok(t, call(t, routes, "", "oauth.v2.access", map[string]string{"client_id": client["client_id"].(string),
				"client_secret": client["client_secret"].(string), "code": code}), "trade")
			token = given["authed_user"].(map[string]any)["access_token"].(string)
		}
		if got := administersBy(t, routes, token); got != "missing_scope" {
			t.Fatalf("%s, by an agent: %q", method, got)
		}
	}
}

// Where an app reads nothing for its organization's primary owner, who is in no
// workspace it is added to, it administers still, and all else, the audit log's
// reading too, says why it does not.
func TestAppsAdministerWhereTheyReadNothing(t *testing.T) {
	routes, service, ids := listServer(t)
	const owner, other = "admin00000000001", "member0000000002"
	second := ok(t, call(t, routes, owner, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "the second")["team"].(string)
	manifest := strings.Replace(strings.Replace(overseerManifest, "ROTATES", "false", 1), `"users:read"`, `"auditlogs:read", "users:read"`, 1)
	app := ok(t, call(t, routes, owner, "apps.manifest.create", map[string]string{"manifest": manifest}), "make the app")["app_id"].(string)
	token, _, _ := lets(t, routes, owner, app, true)
	ok(t, call(t, routes, owner, "admin.apps.teams.add", map[string]string{"app_id": app, "team_ids": second}), "add it to the second")
	ok(t, call(t, routes, owner, "admin.users.assign", map[string]string{"team_id": second, "user_id": ids[other]}), "another in the second")
	log := func() string {
		request := httptest.NewRequest(http.MethodGet, "/audit/v1/logs", nil)
		request.Header.Set("Authorization", "Bearer "+token)
		_, why := service.web.auditor(request)
		return why
	}
	if got := log(); got != "" {
		t.Fatalf("the audit log, in the second: %q", got)
	}
	if err := service.Data().Write(t.Context(), func(writer *store.Writer) error {
		return writer.LeaveWorkspace(second, rowOf(t, service, owner), service.web.now())
	}); err != nil {
		t.Fatal(err)
	}
	if got := administersBy(t, routes, token); got != "" {
		t.Fatalf("administering: %q", got)
	}
	if got := asToken(t, routes, token, "users.info", map[string]any{"user": ids[owner]}); got["error"] != "account_inactive" {
		t.Fatalf("an ordinary call: %v", got)
	}
	if got := log(); got != "account_inactive" {
		t.Fatalf("the audit log: %q", got)
	}
}

// A file an app downloads for its person is kept as done through it, by the
// scopes it reads by: not by those to administer, which that install never
// opened.
func TestAppsDownloadsAreKeptByWhatWasOpened(t *testing.T) {
	routes, service, _, app := overseeing(t, false)
	filesFor(service)
	const owner = "admin00000000001"
	manifest := strings.Replace(strings.Replace(overseerManifest, "ROTATES", "false", 1), `"users:read"`, `"files:read", "users:read"`, 1)
	ok(t, call(t, routes, owner, "apps.manifest.update", map[string]string{"app_id": app, "manifest": manifest}), "reading files")
	file := textFile(t, routes, owner, channelOf(t, routes, owner, "plans"), "plan.txt", "SYNTHETIC WORDS")
	address := ok(t, call(t, routes, owner, "files.info", map[string]string{"file": file}), "the file")["file"].(map[string]any)["url_private_download"].(string)
	ok(t, call(t, routes, owner, "admin.logs.downloads.set", map[string]string{"enabled": "true"}), "keep downloads")
	token, _, _ := lets(t, routes, owner, app, false)
	request, response := httptest.NewRequest(http.MethodGet, address, nil), httptest.NewRecorder()
	request.Header.Set("Authorization", "Bearer "+token)
	if routes.ServeHTTP(response, request); response.Code != http.StatusOK {
		t.Fatalf("the download: %d %s", response.Code, response.Body)
	}
	list, _, err := service.Data().AuditedLike(t.Context(), firstOrg(t, service), store.AuditAsk{Limit: 1})
	if err != nil || len(list) == 0 || list[0].Action != "file_downloaded" {
		t.Fatalf("the log: %v, %v", list, err)
	}
	if said := list[0].App; !strings.Contains(said, app) || !strings.Contains(said, "files:read") || strings.Contains(said, "admin.") {
		t.Fatalf("downloaded through %s", said)
	}
}
