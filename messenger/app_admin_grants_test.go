package messenger

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

const overseerManifest = `{
	"display_information": {"name": "Overseer"},
	"features": {"bot_user": {"display_name": "overseer"}},
	"oauth_config": {"redirect_urls": ["https://overseer.test/back"], "scopes": {"bot": ["chat:write"],
		"user": ["users:read", "admin.users:read", "admin.users:write", "admin.conversations:write", "admin.apps:read"]}},
	"settings": {"org_deploy_enabled": true, "socket_mode_enabled": true, "token_rotation_enabled": ROTATES}}`

// overseeing is a server whose organization has a primary owner, another owner
// of its workspace, and an app that asks to administer it.
func overseeing(t *testing.T, rotates bool) (routes http.Handler, service *Service, ids map[string]string, app string) {
	t.Helper()
	routes, service, ids = listServer(t)
	manifest := strings.Replace(overseerManifest, "ROTATES", map[bool]string{true: "true", false: "false"}[rotates], 1)
	app = ok(t, call(t, routes, "admin00000000001", "apps.manifest.create", map[string]string{"manifest": manifest}), "make the app")["app_id"].(string)
	return routes, service, ids, app
}

// lets is what an install answers, over the organization or in the workspace.
func lets(t *testing.T, routes http.Handler, who, app string, org bool) (user, bot, refresh string) {
	t.Helper()
	args := map[string]string{"app_id": app}
	if org {
		args["is_enterprise_install"] = "true"
	}
	given := ok(t, call(t, routes, who, "apps.install", args), "install")
	user, _ = given["user_token"].(string)
	bot, _ = given["bot_token"].(string)
	refresh, _ = given["user_refresh_token"].(string)
	return user, bot, refresh
}

func administersBy(t *testing.T, routes http.Handler, token string) string {
	t.Helper()
	got := asToken(t, routes, token, "admin.users.list", nil)
	if got["ok"] == true {
		return ""
	}
	return got["error"].(string)
}

// The administrators' methods are open to the token given for the yes of an
// organization's primary owner to installing the app over all of it, by the
// scopes said yes to, wherever the app is added to; and to no other token
// whatever is written on it.
func TestAppsAdministerByTheirPrimaryOwnersYes(t *testing.T) {
	routes, service, ids, app := overseeing(t, false)
	const owner, other = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, owner, "admin.users.setOwner", map[string]string{"user_id": ids[other]}), "another owner")
	ok(t, call(t, routes, owner, "apps.collaborators.set", map[string]string{"app_id": app, "users": ids[owner] + "," + ids[other]}), "who looks after it too")

	// One of before, whose scopes say it may: its installation was, too.
	before, _, _ := lets(t, routes, owner, app, false)
	if got := administersBy(t, routes, before); got != "missing_scope" {
		t.Fatalf("the primary owner's yes for a workspace: %q", got)
	}
	theirs, _, _ := lets(t, routes, other, app, false)
	if got := administersBy(t, routes, theirs); got != "missing_scope" {
		t.Fatalf("another owner's yes: %q", got)
	}
	token, bot, _ := lets(t, routes, owner, app, true)
	if got := administersBy(t, routes, token); got != "" {
		t.Fatalf("the primary owner's yes: %q", got)
	}
	// Added to no workspace, its ordinary calls are as they were.
	ok(t, asToken(t, routes, token, "users.info", map[string]any{"user": ids[owner]}), "an ordinary call")
	for held, want := range map[string]string{before: "missing_scope", theirs: "missing_scope", bot: "not_allowed_token_type"} {
		if got := administersBy(t, routes, held); got != want {
			t.Fatalf("a token of another yes: %q, not %q", got, want)
		}
	}
	// By the scopes said yes to, and no method that is the screens' own.
	for method, want := range map[string]string{"admin.usergroups.fetch": "missing_scope", "admin.teams.list": "missing_scope", "team.accessLogs": "missing_scope",
		"admin.workspace.ownership": "not_allowed_token_type", "admin.export.start": "not_allowed_token_type", "admin.apps.installed.list": "not_allowed_token_type",
		"admin.settings.get": "not_allowed_token_type", "oauth.v2.allow": "not_allowed_token_type", "apps.install": "not_allowed_token_type"} {
		if got := asToken(t, routes, token, method, map[string]any{"id": "S1", "team_id": "T1"}); got["error"] != want {
			t.Fatalf("%s: %v", method, got)
		}
	}
	// What it does is its owner's doing, through it.
	made := ok(t, asToken(t, routes, token, "admin.conversations.create", map[string]any{"name": "by-the-app", "is_private": false,
		"team_id": ok(t, call(t, routes, owner, "auth.test", nil), "who")["team_id"]}), "a channel")
	if made["channel_id"] == nil {
		t.Fatalf("made: %v", made)
	}
	entries := ok(t, call(t, routes, owner, "admin.logs.list", nil), "the log")["entries"].([]any)
	said := map[string]map[string]any{}
	for _, one := range entries {
		entry := one.(map[string]any)
		if _, told := said[entry["action"].(string)]; !told {
			said[entry["action"].(string)] = entry
		}
	}
	created := said["channel_created"]
	through, _ := created["app"].(map[string]any)
	if through["id"] != app || through["name"] != "Overseer" || created["actor"].(map[string]any)["user"].(map[string]any)["id"] != ids[owner] {
		t.Fatalf("the record of it: %v", created)
	}
	if granted := said["app_admin_access_granted"]; granted == nil || granted["app"] != nil {
		t.Fatalf("the record of the yes: %v", granted)
	}
	// Another owner's yes over the organization opens nothing, and changes
	// nothing of what stands.
	if err := service.Data().Write(t.Context(), func(writer *store.Writer) error {
		org, user := firstOrg(t, service), rowOf(t, service, other)
		return writer.JoinOrganization(org, user, "owner", service.web.now())
	}); err != nil {
		t.Fatal(err)
	}
	wide, _, _ := lets(t, routes, other, app, true)
	if got := administersBy(t, routes, wide); got != "missing_scope" {
		t.Fatalf("another owner's yes over the organization: %q", got)
	}
	if got := administersBy(t, routes, token); got != "" {
		t.Fatalf("after another's yes: %q", got)
	}
	// No answer of whoever looks after the app too holds the token.
	for _, method := range []string{"apps.info", "apps.list", "apps.manifest.export", "admin.apps.installed.list"} {
		if got := call(t, routes, other, method, map[string]string{"app_id": app}); strings.Contains(fmt.Sprint(got), token) {
			t.Fatalf("%s tells the token: %v", method, got)
		}
	}
}

// What the page that asks for a yes is told: what the app asks to administer,
// whether this person's yes opens it, and what it hears of whatever the yes.
func TestAppsAskToAdminister(t *testing.T) {
	routes, _, ids, app := overseeing(t, false)
	const owner, other = "admin00000000001", "member0000000002"
	manifest := strings.Replace(strings.Replace(overseerManifest, "ROTATES", "false", 1), `"admin.apps:read"`, `"admin.apps:read", "admin.chat:write"`, 1)
	manifest = strings.Replace(manifest, `"settings": {`, `"settings": {"event_subscriptions": {"user_events": ["app_requested"]}, `, 1)
	ok(t, call(t, routes, owner, "apps.manifest.update", map[string]string{"app_id": app, "manifest": manifest}), "ask for more")
	ok(t, call(t, routes, owner, "apps.collaborators.set", map[string]string{"app_id": app, "users": ids[owner] + "," + ids[other]}), "who looks after it too")
	client := ok(t, call(t, routes, owner, "apps.info", map[string]string{"app_id": app}), "the app")["app"].(map[string]any)["credentials"].(map[string]any)["client_id"].(string)
	told := func(who string) string {
		t.Helper()
		by := ok(t, call(t, routes, who, "apps.info", map[string]string{"app_id": app}), "the app")["app"].(map[string]any)["administers"]
		at := ok(t, call(t, routes, who, "oauth.v2.ask", map[string]string{"client_id": client}), "ask")["administers"]
		if fmt.Sprint(by) != fmt.Sprint(at) {
			t.Fatalf("told %v by its settings and %v by its site", by, at)
		}
		return fmt.Sprint(by)
	}
	if got := told(owner); got != "map[heard:[admin.apps:read] nothing:[admin.chat:write] opens:true scopes:[admin.users:read admin.users:write admin.conversations:write admin.apps:read]]" {
		t.Fatalf("the primary owner is told %s", got)
	}
	if got := told(other); got != "map[heard:[] nothing:[admin.chat:write] opens:false scopes:[admin.users:read admin.users:write admin.conversations:write admin.apps:read]]" {
		t.Fatalf("a member is told %s", got)
	}
	// In the list of apps, once it is let: by whom, and only what is open.
	listed := func() map[string]any {
		t.Helper()
		for _, one := range ok(t, call(t, routes, owner, "admin.apps.installed.list", nil), "the list")["installed_apps"].([]any) {
			if one := one.(map[string]any); one["app"].(map[string]any)["id"] == app && one["is_enterprise_install"] == true {
				return one
			}
		}
		t.Fatal("it isn't listed")
		return nil
	}
	lets(t, routes, owner, app, true)
	by, _ := listed()["administers"].(map[string]any)
	if by == nil || by["by"].(map[string]any)["id"] != ids[owner] || len(by["scopes"].([]any)) != 4 || !strings.Contains(fmt.Sprint(listed()["scopes"]), "admin.users:write") {
		t.Fatalf("let: %v", listed())
	}
	ok(t, call(t, routes, owner, "apps.tokens.revokeAll", map[string]string{"app_id": app}), "end its tokens")
	if one := listed(); one["administers"] != nil || strings.Contains(fmt.Sprint(one["scopes"]), "admin.") {
		t.Fatalf("its tokens ended: %v", one)
	}
	if got := call(t, routes, owner, "apps.manifest.update", map[string]string{"app_id": app, "manifest": strings.Replace(manifest, "admin.chat:write", "admin.nonesuch:write", 1)}); got["ok"] == true {
		t.Fatal("a scope there is none of was taken")
	}
}

// What an agent, an installed app and the messenger's own ways install gives no
// yes to administering.
func TestAppsAdministerByAYesByHandAlone(t *testing.T) {
	routes, _, _, app := overseeing(t, false)
	const owner = "admin00000000001"
	given := 0
	for _, as := range []account.Identity{{UserID: owner, Name: "Ada Admin", ConnectionID: "c"}, {UserID: owner, Name: "Ada Admin", PasswordID: "p"},
		{UserID: owner, Name: "Ada Admin", SessionID: "s", App: account.App{ID: "app:test.other"}, AppYes: true}} {
		form := url.Values{"app_id": {app}, "is_enterprise_install": {"true"}}
		request := httptest.NewRequest(http.MethodPost, "/messenger/api/apps.install", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		routes.ServeHTTP(response, request.WithContext(account.NewContext(request.Context(), as)))
		got := map[string]any{}
		if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if token, _ := got["user_token"].(string); token != "" {
			given++
			if said := administersBy(t, routes, token); said != "missing_scope" {
				t.Fatalf("installed as %+v: %q", as, said)
			}
		}
	}
	if given == 0 {
		t.Fatal("none installed it")
	}
}

// firstOrg is the organization of the server's first workspace, and rowOf someone's row.
func firstOrg(t *testing.T, service *Service) string {
	t.Helper()
	workspaces, err := service.Data().Workspaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return workspaces[0].Org
}

func rowOf(t *testing.T, service *Service, account string) int64 {
	t.Helper()
	user, err := service.Data().UserOfAccount(t.Context(), account)
	if err != nil {
		t.Fatal(err)
	}
	return user.PK
}

// A grant ends with the installation and as its owner hands the organization
// on, and is not back with it; what was got by it goes the same way.
func TestAppsAdministerNoMoreOnceHandedOn(t *testing.T) {
	routes, service, ids, app := overseeing(t, true)
	const owner, other = "admin00000000001", "member0000000002"
	secret := ok(t, call(t, routes, owner, "apps.info", map[string]string{"app_id": app}), "the app")
	client, _ := secret["app"].(map[string]any)["credentials"].(map[string]any)
	token, _, refresh := lets(t, routes, owner, app, true)
	if got := administersBy(t, routes, token); got != "" {
		t.Fatalf("to begin with: %q", got)
	}
	again := ok(t, call(t, routes, "", "oauth.v2.access", map[string]string{"grant_type": "refresh_token", "refresh_token": refresh,
		"client_id": client["client_id"].(string), "client_secret": client["client_secret"].(string)}), "refresh")
	token, refresh = again["access_token"].(string), again["refresh_token"].(string)
	if got := administersBy(t, routes, token); got != "" {
		t.Fatalf("refreshed: %q", got)
	}
	workspace := ok(t, call(t, routes, owner, "auth.test", nil), "who")["team_id"].(string)
	hand := func(from, to string) {
		t.Helper()
		if err := service.Data().Write(t.Context(), func(writer *store.Writer) error {
			return writer.HandWorkspaceOn(store.Workspace{ID: workspace, Org: firstOrg(t, service)}, rowOf(t, service, from), rowOf(t, service, to))
		}); err != nil {
			t.Fatal(err)
		}
		service.web.people.forgetAll()
	}
	hand(owner, other)
	if got := administersBy(t, routes, token); got != "missing_scope" {
		t.Fatalf("handed on: %q", got)
	}
	hand(other, owner)
	if got := administersBy(t, routes, token); got != "missing_scope" {
		t.Fatalf("handed back: %q", got)
	}
	again = ok(t, call(t, routes, "", "oauth.v2.access", map[string]string{"grant_type": "refresh_token", "refresh_token": refresh,
		"client_id": client["client_id"].(string), "client_secret": client["client_secret"].(string)}), "refresh")
	if got := administersBy(t, routes, again["access_token"].(string)); got != "missing_scope" {
		t.Fatalf("refreshed since: %q", got)
	}
	// A yes anew opens it, until the app is taken out.
	token, _, _ = lets(t, routes, owner, app, true)
	if got := administersBy(t, routes, token); got != "" {
		t.Fatalf("a yes anew: %q", got)
	}
	ok(t, call(t, routes, owner, "admin.users.setAdmin", map[string]string{"user_id": ids[other]}), "a role, which says what ended before")
	ok(t, call(t, routes, owner, "admin.apps.uninstall", map[string]string{"app_id": app, "enterprise_id": firstOrg(t, service)}), "take it out")
	if got := administersBy(t, routes, token); got != "token_revoked" {
		t.Fatalf("taken out: %q", got)
	}
	reasons := []string{}
	for _, one := range ok(t, call(t, routes, owner, "admin.logs.list", nil), "the log")["entries"].([]any) {
		if entry := one.(map[string]any); entry["action"] == "app_admin_access_ended" {
			reasons = append(reasons, entry["details"].(map[string]any)["reason"].(string))
		}
	}
	if !slices.Equal(reasons, []string{"app_uninstalled", "primary_owner_changed"}) {
		t.Fatalf("why each ended: %v", reasons)
	}
}

// A yes given at an app's address opens it as the code is traded, unless the
// organization was handed on in between.
func TestAppsAdministerByACodeTradedInTime(t *testing.T) {
	routes, service, _, app := overseeing(t, false)
	const owner, other = "admin00000000001", "member0000000002"
	client := ok(t, call(t, routes, owner, "apps.info", map[string]string{"app_id": app}), "the app")["app"].(map[string]any)["credentials"].(map[string]any)
	asked := map[string]string{"client_id": client["client_id"].(string), "is_enterprise_install": "true"}
	trade := func() string {
		t.Helper()
		back := ok(t, call(t, routes, owner, "oauth.v2.allow", asked), "allow")["redirect"].(string)
		_, code, _ := strings.Cut(back, "code=")
		return code
	}
	take := func(code string) string {
		t.Helper()
		given := ok(t, call(t, routes, "", "oauth.v2.access", map[string]string{"client_id": client["client_id"].(string),
			"client_secret": client["client_secret"].(string), "code": code}), "trade")
		// It is told what is open to it, and no more.
		said, token := strings.Split(given["authed_user"].(map[string]any)["scope"].(string), ","), given["authed_user"].(map[string]any)["access_token"].(string)
		if opens := administersBy(t, routes, token) == ""; opens != slices.Contains(said, "admin.users:read") || !slices.Contains(said, "users:read") {
			t.Fatalf("told %q, where it administers: %v", said, opens)
		}
		return given["authed_user"].(map[string]any)["access_token"].(string)
	}
	if got := administersBy(t, routes, take(trade())); got != "" {
		t.Fatalf("traded at once: %q", got)
	}
	code := trade()
	workspace := ok(t, call(t, routes, owner, "auth.test", nil), "who")["team_id"].(string)
	if err := service.Data().Write(t.Context(), func(writer *store.Writer) error {
		return writer.HandWorkspaceOn(store.Workspace{ID: workspace, Org: firstOrg(t, service)}, rowOf(t, service, owner), rowOf(t, service, other))
	}); err != nil {
		t.Fatal(err)
	}
	if got := administersBy(t, routes, take(code)); got != "missing_scope" {
		t.Fatalf("handed on before it was traded: %q", got)
	}
}

// Each method the scopes open is there, and no other of an administrator's
// answers a token; none answers a bot's, nor the messenger's MCP server.
func TestAdministratorsMethodsAreNamedOneByOne(t *testing.T) {
	_, service := serverWith(t)
	names := service.web.api.Names()
	named := map[string]bool{}
	for _, scope := range slackapi.AdminScopes() {
		for _, method := range slackapi.AdminMethods(scope) {
			named[method] = true
			if !slices.Contains(names, method) {
				t.Errorf("%s opens %s, which there is none of", scope, method)
			}
			if refusal := slackapi.BotMay(append(slackapi.AdminScopes(), "admin"), method, ""); refusal == nil || refusal.Code != "not_allowed_token_type" {
				t.Errorf("a bot may call %s: %v", method, refusal)
			}
		}
	}
	// The page that asks for the yes says what each lets an app do.
	for _, language := range []string{"en", "ko"} {
		words, catalog := map[string]string{}, "../messenger-web/src/locales/"+language+"/messenger.json"
		if raw, err := os.ReadFile(catalog); err != nil {
			t.Fatal(err)
		} else if err := json.Unmarshal(raw, &words); err != nil {
			t.Fatal(err)
		}
		for _, scope := range slackapi.AdminScopes() {
			if words["scopeYou_"+scope] == "" {
				t.Errorf("%s has no words in %s", scope, catalog)
			}
		}
	}
	closed := 0
	for _, method := range names {
		if strings.HasPrefix(method, "admin.") && !named[method] {
			closed++
			if slackapi.AdminMethod(method) {
				t.Errorf("%s is open by no scope", method)
			}
		}
	}
	if len(named) != 121 || closed < 40 {
		t.Errorf("%d methods open and %d closed", len(named), closed)
	}
}
