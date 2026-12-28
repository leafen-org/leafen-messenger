package messenger

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestAuditLogOfOneWorkspace reads the log of an organization of two workspaces:
// whoever owns one of them alone reads that one's records on its page and
// through an app, and none that names a thing of the other, whoever did it and
// from wherever; the organization's owner reads both.
func TestAuditLogOfOneWorkspace(t *testing.T) {
	routes, _, ids := listServer(t)
	const boss, first, second = "admin00000000001", "member0000000002", "third00000000003"
	one := ok(t, call(t, routes, boss, "team.info", nil), "the first")["team"].(map[string]any)["id"].(string)
	two := ok(t, call(t, routes, boss, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "the second")["team"].(string)
	ok(t, call(t, routes, boss, "admin.users.assign", map[string]string{"team_id": two, "user_id": ids[second]}), "assign")
	ok(t, call(t, routes, boss, "admin.users.setOwner", map[string]string{"team_id": two, "user_id": ids[second]}), "an owner of the second")
	ok(t, call(t, routes, boss, "admin.users.setOwner", map[string]string{"team_id": one, "user_id": ids[first]}), "an owner of the first")

	made := func(who, name string, more map[string]string) string {
		t.Helper()
		asked := map[string]string{"name": name, "is_private": "true"}
		for key, value := range more {
			asked[key] = value
		}
		return ok(t, call(t, routes, who, "conversations.create", asked), name)["channel"].(map[string]any)["id"].(string)
	}
	made(first, "of-the-first", nil)
	kept, gone := made(second, "of-the-second", map[string]string{"team_id": two}), made(second, "gone-from-second", map[string]string{"team_id": two})
	// The call names no workspace, and is made in the person's first; and the
	// organization's owner, at the first, puts away and deletes what is the
	// second's.
	ok(t, call(t, routes, second, "conversations.rename", map[string]string{"channel": kept, "name": "renamed-in-second"}), "rename")
	ok(t, call(t, routes, boss, "admin.conversations.archive", map[string]string{"channel_id": kept}), "archive")
	ok(t, call(t, routes, boss, "admin.conversations.delete", map[string]string{"channel_id": gone}), "delete")

	token := func(who, team string) string {
		t.Helper()
		app := ok(t, call(t, routes, who, "apps.manifest.create", map[string]string{"team_id": team,
			"manifest": `{"display_information":{"name":"Watcher of ` + team + `"},"oauth_config":{"scopes":{"user":["auditlogs:read"]}}}`}), "an app")["app_id"].(string)
		return ok(t, call(t, routes, who, "apps.install", map[string]string{"team_id": team, "app_id": app}), "install")["user_token"].(string)
	}
	through := func(token string) string {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet, "/messenger/audit/v1/logs", nil)
		request.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		routes.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("the log through an app: %d %s", response.Code, response.Body)
		}
		return response.Body.String()
	}
	page := func(who, team string) string {
		t.Helper()
		said, err := json.Marshal(ok(t, call(t, routes, who, "admin.logs.list", map[string]string{"team_id": team, "limit": "1000"}), "the page"))
		if err != nil {
			t.Fatal(err)
		}
		return string(said)
	}
	ofFirst, ofSecond := []string{"of-the-first"}, []string{"of-the-second", "renamed-in-second", "gone-from-second", "channel_deleted", "channel_archive"}
	for _, reader := range []struct {
		who, team  string
		sees, none []string
	}{
		{first, one, ofFirst, ofSecond},
		{second, two, ofSecond, ofFirst},
		{boss, one, append(ofFirst, ofSecond...), nil},
	} {
		for how, log := range map[string]string{"through an app": through(token(reader.who, reader.team)), "on the page": page(reader.who, reader.team)} {
			for _, word := range reader.sees {
				if !strings.Contains(log, word) {
					t.Errorf("%s %s reads nothing of %s", reader.who, how, word)
				}
			}
			for _, word := range reader.none {
				if strings.Contains(log, word) {
					t.Errorf("%s %s reads %s, of the other workspace", reader.who, how, word)
				}
			}
		}
	}
	// The apps put in are read as far: the first has the boss's and its owner's.
	for who, want := range map[string]int{first: 2, second: 1, boss: 3} {
		team := map[string]string{first: one, second: two, boss: one}[who]
		if logs := ok(t, call(t, routes, who, "team.integrationLogs", map[string]string{"team_id": team}), "the apps' log")["logs"].([]any); len(logs) != want {
			t.Errorf("%s reads of %d apps put in, not %d", who, len(logs), want)
		}
	}
}
