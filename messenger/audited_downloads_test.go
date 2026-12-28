package messenger

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// TestAuditLogKeepsDownloadsOnceAnOwnerSays downloads a file as a person's screen
// does, by the address it was given, and by an app's token, a list and a canvas, before downloads
// are kept, while they are and after: the log has who took what only from when an
// owner has it kept, one line of each time that changed, and what it kept stays.
// Nobody but an owner changes it, or is told.
func TestAuditLogKeepsDownloadsOnceAnOwnerSays(t *testing.T) {
	routes, service, ids := listServer(t)
	filesFor(service)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	plans := channelOf(t, routes, admin, "plans")
	file := textFile(t, routes, admin, plans, "plan.txt", "SYNTHETIC WORDS")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	list := ok(t, call(t, routes, member, "slackLists.create", map[string]string{"name": "Tasks"}), "a list")["list_id"].(string)
	canvas := ok(t, call(t, routes, member, "canvases.create", map[string]string{"title": "Notes"}), "a canvas")["canvas_id"].(string)
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Synthetic Reader"},"features":{"bot_user":{"display_name":"reader"}},` +
		`"oauth_config":{"scopes":{"bot":["files:read","channels:join"],"user":["auditlogs:read"]}}}`}), "an app")["app_id"].(string)
	installed := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")
	bot := installed["bot_token"].(string)
	botUser := asToken(t, routes, bot, "auth.test", nil)["user_id"].(string)
	seen := map[string]bool{}
	// left are the records of downloads, and of keeping them, new since it was asked last, the oldest first.
	left := func() []string {
		said := []string{}
		for _, one := range slices.Backward(ok(t, call(t, routes, admin, "admin.logs.list", map[string]string{"limit": "500"}), "the log")["entries"].([]any)) {
			entry := one.(map[string]any)
			action := entry["action"].(string)
			if seen[entry["id"].(string)] || !strings.Contains(action, "download") {
				continue
			}
			seen[entry["id"].(string)] = true
			by, _ := entry["actor"].(map[string]any)["user"].(map[string]any)["id"].(string)
			said = append(said, action+" "+by)
		}
		return said
	}
	take := func(address, token string) {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet, address, nil)
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		if routes.ServeHTTP(response, request); response.Code != http.StatusOK {
			t.Fatalf("a download: %d %s", response.Code, response.Body)
		}
	}
	all := func() {
		t.Helper()
		address := ok(t, call(t, routes, member, "files.info", map[string]string{"file": file}), "info")["file"].(map[string]any)["url_private_download"].(string)
		take(address, "")
		take(address, bot)
		job := ok(t, call(t, routes, member, "slackLists.download.start", map[string]string{"list_id": list}), "start")["job_id"].(string)
		take(ok(t, call(t, routes, member, "slackLists.download.get", map[string]string{"list_id": list, "job_id": job}), "get")["download_url"].(string), "")
		// As an export gives a canvas's address, which names nobody.
		page, err := service.data.FileByID(t.Context(), canvas)
		if err != nil {
			t.Fatal(err)
		}
		take(service.web.canvasExportLink(t.Context(), page), "")
	}
	leaves := func(what string, want ...string) {
		t.Helper()
		if got := left(); !slices.Equal(got, want) {
			t.Fatalf("%s left %q, not %q", what, got, want)
		}
	}
	set := func(on string) map[string]any {
		t.Helper()
		return ok(t, call(t, routes, admin, "admin.logs.downloads.set", map[string]string{"enabled": on}), "keeping them "+on)
	}
	a, m := ids[admin], ids[member]
	taken := []string{"file_downloaded " + m, "file_downloaded " + botUser, "list_downloaded " + m, "canvas_downloaded "}

	ok(t, call(t, routes, admin, "admin.users.setAdmin", map[string]string{"user_id": ids[third]}), "an administrator")
	for _, enabled := range []string{"true", "false"} {
		for who, want := range map[string]string{member: "not_an_admin", third: "not_an_owner"} {
			for method, args := range map[string]map[string]string{"admin.logs.downloads.set": {"enabled": enabled}, "admin.logs.downloads.get": nil} {
				if got := call(t, routes, who, method, args); got["error"] != want {
					t.Errorf("%s by %s: %v", method, who, got)
				}
			}
		}
		for _, token := range []string{bot, installed["user_token"].(string)} {
			if got := asToken(t, routes, token, "admin.logs.downloads.set", map[string]any{"enabled": enabled}); got["ok"] == true {
				t.Errorf("an app changed it: %v", got)
			}
		}
	}
	if got := ok(t, call(t, routes, admin, "admin.logs.downloads.get", nil), "get"); got["enabled"] != false || got["since"] != nil {
		t.Fatalf("it begins %v", got)
	}
	all()
	set("false")
	leaves("before", []string{}...)
	since := set("true")["since"]
	if again := set("true"); since == nil || again["since"] != since || again["enabled"] != true {
		t.Fatalf("kept since %v, then %v", since, again)
	}
	leaves("kept, twice", "pref.download_records "+a)
	all()
	leaves("while they are kept", taken...)
	if got := set("false"); got["enabled"] != false || got["since"] != nil {
		t.Fatalf("no more: %v", got)
	}
	all()
	leaves("no more", "pref.download_records "+a)
	if clear(seen); len(left()) != len(taken)+2 {
		t.Fatal("what was kept is gone")
	}
}
