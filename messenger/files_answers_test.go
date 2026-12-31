package messenger

import (
	"net/http"
	"strings"
	"testing"
)

// Files, canvases and lists answer as the Web API's methods do: a canvas's
// content as Markdown or HTML, a file whole with its comments beside it, a link
// for anyone with its paging, an app's remote files read and shared by a
// person's token of it too, a comment that can't be deleted cant_delete, a file
// of nothing missing_argument and a list changed in nothing missing_arguments.
func TestFilesAnswerAsSlack(t *testing.T) {
	routes, service, _ := listServer(t)
	filesFor(service)
	const admin = "admin00000000001"
	plans := channelOf(t, routes, admin, "plans")

	canvas := ok(t, call(t, routes, admin, "conversations.canvases.create", map[string]string{"channel_id": plans,
		"document_content": `{"type":"markdown","markdown":"# Plan\n\n- [x] done"}`}), "a canvas")["canvas_id"].(string)
	if got := ok(t, call(t, routes, admin, "canvases.getContent", map[string]string{"canvas_id": canvas}), "markdown"); !strings.HasPrefix(got["content"].(string), "# Plan") {
		t.Fatalf("as Markdown: %v", got)
	}
	if got := ok(t, call(t, routes, admin, "canvases.getContent", map[string]string{"canvas_id": canvas, "content_type": "html"}), "html"); !strings.Contains(got["content"].(string), "<h1>Plan</h1>") {
		t.Fatalf("as HTML: %v", got)
	}

	file := textFile(t, routes, admin, plans, "plan.txt", "synthetic")
	info := ok(t, call(t, routes, admin, "files.info", map[string]string{"file": file}), "files.info")
	whole := info["file"].(map[string]any)
	if info["comments"] == nil || info["response_metadata"] == nil || whole["permalink"] == "" || whole["channels"].([]any)[0] != plans {
		t.Fatalf("files.info: %v", info)
	}
	if shared := ok(t, call(t, routes, admin, "files.sharedPublicURL", map[string]string{"file": file}), "a link"); shared["comments"] == nil || shared["paging"] == nil {
		t.Fatalf("files.sharedPublicURL: %v", shared)
	}

	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Docs"},"features":{"bot_user":{"display_name":"docs"}},
		"oauth_config":{"scopes":{"bot":["remote_files:write","remote_files:read"],"user":["remote_files:read","files:write"]}}}`}), "an app")["app_id"].(string)
	tokens := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")
	ok(t, asToken(t, routes, tokens["bot_token"].(string), "files.remote.add", map[string]any{"external_id": "D-1", "external_url": "https://docs.test/d/1", "title": "Synthetic"}), "add")
	if got := ok(t, asToken(t, routes, tokens["user_token"].(string), "files.remote.info", map[string]any{"external_id": "D-1"}), "a person's token reads it")["file"].(map[string]any); got["file_access"] == nil || got["has_rich_preview"] != false {
		t.Fatalf("a remote file: %v", got)
	}
	if got := asToken(t, routes, tokens["user_token"].(string), "files.comments.delete", map[string]any{"file": canvas, "id": "Fc404"}); got["error"] != "cant_delete" {
		t.Fatalf("no such comment: %v", got)
	}

	if got := call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": "none.txt", "length": "0"}); got["error"] != "missing_argument" {
		t.Fatalf("a file of nothing: %v", got)
	}
	list := ok(t, call(t, routes, admin, "slackLists.create", map[string]string{"name": "Synthetic list"}), "a list")["list_id"].(string)
	if got := call(t, routes, admin, "slackLists.update", map[string]string{"id": list}); got["error"] != "missing_arguments" {
		t.Fatalf("a list changed in nothing: %v", got)
	}
}

// A file is among a conversation's where a message there still has it: its
// message deleted and the file kept, it is its owner's, found among all of
// theirs and by its address, and says no place it was. On two messages, it
// stays while one is there.
func TestFileLeavesItsPlaceWithItsMessage(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	up := func(name string) string {
		t.Helper()
		got := ok(t, call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": name, "length": "3"}), "url")
		raw(t, routes, http.MethodPost, got["upload_url"].(string), "one")
		return got["file_id"].(string)
	}
	share := func(file string) string {
		t.Helper()
		ok(t, call(t, routes, admin, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + file + `"}]`, "channel_id": plans}), "complete")
		return ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans, "limit": "1"}), "history")["messages"].([]any)[0].(map[string]any)["ts"].(string)
	}
	names := func(who string, args map[string]string) string {
		t.Helper()
		said := []string{}
		for _, file := range ok(t, call(t, routes, who, "files.list", args), "files.list")["files"].([]any) {
			said = append(said, file.(map[string]any)["name"].(string))
		}
		return strings.Join(said, " ")
	}
	here := map[string]string{"channel": plans}
	stays, goes := up("stays.txt"), up("goes.txt")
	first := share(stays)
	gone := share(goes)
	if got := names(member, here); got != "goes.txt stays.txt" {
		t.Fatalf("the channel's files: %q", got)
	}
	ok(t, call(t, routes, admin, "chat.delete", map[string]string{"channel": plans, "ts": gone}), "delete")
	if got := names(member, here); got != "stays.txt" {
		t.Errorf("with its message gone, the channel has %q", got)
	}
	if got := names(admin, nil); got != "goes.txt stays.txt" {
		t.Errorf("its owner has %q", got)
	}
	found := func(query string) any {
		t.Helper()
		return ok(t, call(t, routes, admin, "search.files", map[string]string{"query": query}), "search.files")["files"].(map[string]any)["total"]
	}
	if all, within := found("goes.txt"), found("goes.txt in:#plans"); all != float64(1) || within != float64(0) {
		t.Errorf("a search finds %v of it, and %v within the channel", all, within)
	}
	info := ok(t, call(t, routes, admin, "files.info", map[string]string{"file": goes}), "files.info")["file"].(map[string]any)
	if channels, _ := info["channels"].([]any); len(channels) != 0 || info["shares"] != nil && len(info["shares"].(map[string]any)) != 0 {
		t.Errorf("it says it is in %v, %v", info["channels"], info["shares"])
	}
	again := ok(t, call(t, routes, admin, "files.share", map[string]string{"file": stays, "channel": plans}), "again")["ts"].(string)
	ok(t, call(t, routes, admin, "chat.delete", map[string]string{"channel": plans, "ts": first}), "delete")
	if got := names(member, here); got != "stays.txt" {
		t.Errorf("with one of its two messages gone, the channel has %q", got)
	}
	ok(t, call(t, routes, admin, "chat.delete", map[string]string{"channel": plans, "ts": again}), "delete")
	if got := names(member, here); got != "" {
		t.Errorf("with both gone, the channel has %q", got)
	}
}
