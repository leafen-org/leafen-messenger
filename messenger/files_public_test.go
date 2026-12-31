package messenger

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// A file's link for anyone: made by its uploader, or by anyone for a file in a
// public channel; opening a page and the bytes for anyone, logged in or not;
// taken away by its uploader alone, and made again a new one; all of them taken
// away as the workspace turns public file sharing off, which then makes none.
func TestPublicFileLinks(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	memberID := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	secret := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "secret", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": secret, "users": memberID}), "invite")
	upload := func(name, body, channel string) string {
		t.Helper()
		got := ok(t, call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": name, "length": strconv.Itoa(len(body))}), "upload url")
		if status, _, said := raw(t, routes, http.MethodPost, got["upload_url"].(string), body); status != http.StatusOK {
			t.Fatalf("the bytes: %d %s", status, said)
		}
		id := got["file_id"].(string)
		ok(t, call(t, routes, admin, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + id + `"}]`, "channel_id": channel}), "complete")
		return id
	}
	note := upload("note.txt", "line one\nline <two>", plans)
	kept := upload("kept.txt", "kept", secret)
	pathOf := func(file map[string]any) string {
		t.Helper()
		link, _ := file["permalink_public"].(string)
		at := strings.Index(link, Prefix+"files-pub/")
		if file["public_url_shared"] != true || at < 0 {
			t.Fatalf("no link for anyone: %v", file)
		}
		return link[at:]
	}

	// The uploader makes the note's link; anyone opens its page and its bytes.
	link := pathOf(ok(t, call(t, routes, admin, "files.sharedPublicURL", map[string]string{"file": note}), "share")["file"].(map[string]any))
	status, header, page := raw(t, routes, http.MethodGet, link, "")
	if status != http.StatusOK || !strings.Contains(page, "note.txt") || !strings.Contains(page, "line &lt;two&gt;") || header.Get("Cache-Control") != "no-store" {
		t.Fatalf("the page: %d %v %s", status, header, page)
	}
	if status, _, body := raw(t, routes, http.MethodGet, link+"/note.txt", ""); status != http.StatusOK || body != "line one\nline <two>" {
		t.Fatalf("the bytes: %d %q", status, body)
	}
	wrong := link[:len(link)-1] + map[bool]string{true: "1", false: "0"}[strings.HasSuffix(link, "0")]
	if status, _, _ := raw(t, routes, http.MethodGet, wrong, ""); status != http.StatusNotFound {
		t.Fatalf("a wrong secret: %d", status)
	}
	// Anyone may for a file in a public channel: the link it has already.
	if again := pathOf(ok(t, call(t, routes, member, "files.sharedPublicURL", map[string]string{"file": note}), "share again")["file"].(map[string]any)); again != link {
		t.Fatalf("shared again: %s, not %s", again, link)
	}
	// Another's file in a private channel isn't theirs to share, and the
	// uploader's link is the uploader's to take away.
	if got := call(t, routes, member, "files.sharedPublicURL", map[string]string{"file": kept}); got["error"] != "no_permission" {
		t.Fatalf("another's private file: %v", got)
	}
	if got := call(t, routes, member, "files.revokePublicURL", map[string]string{"file": note}); got["error"] != "no_permission" {
		t.Fatalf("another's link taken away: %v", got)
	}
	gone := ok(t, call(t, routes, admin, "files.revokePublicURL", map[string]string{"file": note}), "revoke")["file"].(map[string]any)
	if gone["public_url_shared"] != false || gone["permalink_public"] != nil {
		t.Fatalf("taken away: %v", gone)
	}
	if status, _, _ := raw(t, routes, http.MethodGet, link, ""); status != http.StatusNotFound {
		t.Fatalf("a link taken away opens: %d", status)
	}
	renewed := pathOf(ok(t, call(t, routes, admin, "files.sharedPublicURL", map[string]string{"file": note}), "share anew")["file"].(map[string]any))
	if renewed == link {
		t.Fatal("made again, the same link")
	}

	// Turned off, every link goes and none is made.
	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"public_file_sharing":false}`}), "rules")
	if status, _, _ := raw(t, routes, http.MethodGet, renewed, ""); status != http.StatusNotFound {
		t.Fatalf("a link opens after sharing was turned off: %d", status)
	}
	if got := call(t, routes, admin, "files.sharedPublicURL", map[string]string{"file": note}); got["error"] != "not_allowed" {
		t.Fatalf("made while off: %v", got)
	}
	if prefs := ok(t, call(t, routes, member, "team.prefs.get", nil), "prefs")["prefs"].(map[string]any); prefs["disallow_public_file_urls"] != true {
		t.Fatalf("the workspace's pref: %v", prefs)
	}
}

// A workspace that turns the links off takes those of the files in it, and no
// other's; a file with one put in it later opens by it no more.
func TestPublicLinksGoWithTheirWorkspace(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin = "admin00000000001"
	teams, channels := map[string]string{}, map[string]string{}
	for _, team := range []string{"first", "second"} {
		teams[team] = ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": team, "team_domain": team}), team)["team"].(string)
		channels[team] = ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans", "team_id": teams[team]}), "a channel")["channel"].(map[string]any)["id"].(string)
	}
	put := func(file, channel string) {
		t.Helper()
		ok(t, call(t, routes, admin, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + file + `"}]`, "channel_id": channel}), "sent")
	}
	links, files := map[string]string{}, map[string]string{}
	for what, team := range map[string]string{"in the first": "first", "in the second": "second", "put in the second later": "first"} {
		files[what] = uploadFor(t, routes, "notes.txt", func(method string, args map[string]string) map[string]any {
			return call(t, routes, admin, method, args)
		})
		put(files[what], channels[team])
		link := ok(t, call(t, routes, admin, "files.sharedPublicURL", map[string]string{"file": files[what]}), what)["file"].(map[string]any)["permalink_public"].(string)
		links[what] = link[strings.Index(link, Prefix):]
	}
	opens := func(when string, wanted map[string]int) {
		t.Helper()
		for what, status := range wanted {
			if got, _, _ := raw(t, routes, http.MethodGet, links[what], ""); got != status {
				t.Errorf("%s, the link of one %s: %d, not %d", when, what, got, status)
			}
		}
	}
	opens("while both let them", map[string]int{"in the first": 200, "in the second": 200, "put in the second later": 200})
	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"team_id": teams["second"], "rules": `{"public_file_sharing":false}`}), "rules")
	opens("as the second lets none", map[string]int{"in the first": 200, "in the second": 404, "put in the second later": 200})
	ok(t, call(t, routes, admin, "files.share", map[string]string{"channel": channels["second"], "file": files["put in the second later"]}), "put in the second")
	opens("once it is in the second too", map[string]int{"in the first": 200, "put in the second later": 404})
}
