package messenger

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
)

// TestWhatReachesTheWholeOrganizationIsItsOwners has whoever owns one workspace
// of two gather, hold and look through what is said in the other, and part its
// people: refused, an agent's person not even asked, and what was handed out
// before opens no more. The organization's owner does each, wherever they are;
// so does the owner of an organization's only workspace.
func TestWhatReachesTheWholeOrganizationIsItsOwners(t *testing.T) {
	routes, service, ids := listServer(t)
	const boss, owner, third = "admin00000000001", "member0000000002", "third00000000003"
	first := ok(t, call(t, routes, boss, "team.info", nil), "the first")["team"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, boss, "admin.users.setOwner", map[string]string{"team_id": first, "user_id": ids[owner]}), "an owner of the first")

	link := func(who, team string, asked map[string]string) string {
		t.Helper()
		return ok(t, call(t, routes, who, "admin.discovery.create", alsoArg(asked, "team_id", team)), "gather")["export"].(map[string]any)["download_url"].(string)
	}
	direct := func(one, other, words string) {
		t.Helper()
		room := ok(t, call(t, routes, one, "conversations.open", map[string]string{"users": ids[other]}), "open")["channel"].(map[string]any)["id"].(string)
		ok(t, call(t, routes, one, "chat.postMessage", map[string]string{"channel": room, "text": words}), "say")
	}
	direct(third, boss, "between us two")
	// The only workspace there is: its owner reads all of it, the log too.
	alone := link(owner, first, map[string]string{"users": ids[third]})
	if status, _, body := raw(t, routes, "GET", alone, ""); status != http.StatusOK || !strings.Contains(unzipped(t, body), "between us two") {
		t.Fatalf("the owner of the only workspace gathers: %d", status)
	}
	log := func(who string) map[string]any {
		return ok(t, call(t, routes, who, "admin.logs.list", map[string]string{"team_id": first, "limit": "1000"}), "the log")
	}
	if theirs, all := log(owner), log(boss); theirs["partial"] != false || len(theirs["entries"].([]any)) != len(all["entries"].([]any)) {
		t.Errorf("the only workspace's owner reads %d of the log's %d", len(theirs["entries"].([]any)), len(all["entries"].([]any)))
	}

	// Of an only workspace, whoever isn't its owner is told it is its owners'.
	refused := func(who, want string) {
		t.Helper()
		for _, method := range []string{"admin.discovery.list", "admin.legalHolds.list", "admin.dlp.rules.list", "admin.barriers.list"} {
			if got := call(t, routes, who, method, map[string]string{"team_id": first}); got["error"] != want {
				t.Errorf("%s tells %s %v, not %s", method, who, got, want)
			}
		}
	}
	refused(third, "not_an_admin")
	ok(t, call(t, routes, boss, "admin.users.setAdmin", map[string]string{"team_id": first, "user_id": ids[third]}), "an administrator of the first")
	refused(third, "not_an_owner")

	second := ok(t, call(t, routes, boss, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "the second")["team"].(string)
	// Of an organization of several, that it is the organization's owners': owning the workspace wouldn't do.
	refused(third, "not_an_org_owner")
	ok(t, call(t, routes, boss, "admin.users.setRegular", map[string]string{"team_id": first, "user_id": ids[third]}), "a member again")
	refused(third, "not_an_org_owner")
	secret := ok(t, call(t, routes, boss, "conversations.create", map[string]string{"name": "of-the-second", "is_private": "true", "team_id": second}), "a channel")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, boss, "chat.postMessage", map[string]string{"channel": secret, "text": "said in the second"}), "say")
	hold := ok(t, call(t, routes, boss, "admin.legalHolds.create", map[string]string{"name": "A case of the second", "channels": secret}), "a hold")["hold_id"].(string)
	ok(t, call(t, routes, boss, "admin.logs.downloads.set", map[string]string{"enabled": "true"}), "downloads kept")

	for method, args := range map[string]map[string]string{
		"admin.discovery.create": {"channels": secret}, "admin.discovery.list": {},
		"admin.legalHolds.list": {}, "admin.legalHolds.create": {"name": "Mine", "channels": secret}, "admin.legalHolds.update": {"hold_id": hold, "name": "Mine", "channels": secret}, "admin.legalHolds.release": {"hold_id": hold},
		"admin.dlp.rules.list": {}, "admin.dlp.rules.set": {"name": "All", "action": "alert", "conditions": `{"words":["said"]}`}, "admin.dlp.rules.remove": {"rule_id": "1"},
		"admin.dlp.alerts.list": {}, "admin.dlp.alerts.resolve": {"alert_id": "1", "action": "dismiss"},
		"admin.barriers.list": {}, "admin.barriers.create": {"primary_usergroup_id": "S1", "barriered_from_usergroup_ids": "S2", "restricted_subjects": "im"}, "admin.barriers.update": {"barrier_id": "B1"}, "admin.barriers.delete": {"barrier_id": "B1"},
		"admin.logs.downloads.set": {"enabled": "false"},
	} {
		args = alsoArg(args, "team_id", first)
		if got := call(t, routes, owner, method, args); got["error"] != "not_an_org_owner" {
			t.Errorf("%s by the owner of one workspace: %v", method, got)
		}
		if got := call(t, routes, boss, method, alsoArg(args, "team_id", second)); got["error"] == "not_an_org_owner" {
			t.Errorf("%s by the organization's owner: %v", method, got)
		}
		request := httptest.NewRequest(http.MethodPost, Prefix+"api/"+method, strings.NewReader(form(args)))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if !slackapi.MethodChanges(method) || !AgentAsks(request) {
			continue
		}
		asked, err := service.AppQuestion(request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: owner, Name: "Owner", SessionID: "s"})), "en")
		if refusal, refused := err.(account.AppRefusal); !refused || refusal.Body.(map[string]any)["error"] != "not_an_org_owner" {
			t.Errorf("%s asks the owner of one workspace: %q %v, %v", method, asked.Does, asked.Details, err)
		}
	}
	for who, may := range map[string]bool{owner: false, boss: true} {
		if got := ok(t, call(t, routes, who, "admin.logs.downloads.get", map[string]string{"team_id": first}), "whether kept"); got["can_set"] != may {
			t.Errorf("%s may set whether downloads are kept: %v", who, got)
		}
	}
	if status, _, _ := raw(t, routes, "GET", alone, ""); status != http.StatusForbidden {
		t.Errorf("a link handed out while there was one workspace opens: %d", status)
	}
	if status, _, body := raw(t, routes, "GET", link(boss, second, map[string]string{"channels": secret}), ""); status != http.StatusOK || !strings.Contains(unzipped(t, body), "said in the second") {
		t.Errorf("the organization's owner gathers: %d", status)
	}
}

func form(args map[string]string) string {
	values := url.Values{}
	for name, value := range args {
		values.Set(name, value)
	}
	return values.Encode()
}

// alsoArg is a call's arguments with one more.
func alsoArg(args map[string]string, name, value string) map[string]string {
	more := map[string]string{name: value}
	for key, one := range args {
		more[key] = one
	}
	return more
}
