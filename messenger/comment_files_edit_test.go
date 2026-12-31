package messenger

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// commentFiles are the names of a comment's files, in their order, as someone
// reads them.
func commentFiles(t *testing.T, on func(string, map[string]string) map[string]any, canvas, comment string) []string {
	t.Helper()
	names := []string{}
	for _, one := range ok(t, on("files.comments.list", map[string]string{"file": canvas}), "comments")["comments"].([]any) {
		if said := one.(map[string]any); said["id"] == comment {
			files, _ := said["files"].([]any)
			for _, file := range files {
				names = append(names, file.(map[string]any)["name"].(string))
			}
		}
	}
	return names
}

// TestCommentEditedWithFiles: a comment changed has the files its writer left in
// its box and those put there as it was changed, in that order; one taken out
// is its owner's still. Refused, all of it is as it was; changed by one who says
// nothing of its files, they stay.
func TestCommentEditedWithFiles(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	on := func(method string, args map[string]string) map[string]any {
		return call(t, routes, admin, method, args)
	}
	ok(t, on("admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	put := func(by, name string) string {
		t.Helper()
		got := ok(t, call(t, routes, by, "files.getUploadURLExternal", map[string]string{"filename": name, "length": "5"}), "address")
		if status, _, body := raw(t, routes, http.MethodPost, got["upload_url"].(string), "hello"); status != http.StatusOK {
			t.Fatalf("the bytes: %d %s", status, body)
		}
		return got["file_id"].(string)
	}
	list := func(ids ...string) string {
		named := []string{}
		for _, id := range ids {
			named = append(named, `{"id":"`+id+`"}`)
		}
		return "[" + strings.Join(named, ",") + "]"
	}
	canvas := ok(t, on("canvases.create", map[string]string{"title": "Plan"}), "canvas")["canvas_id"].(string)
	one, two := put(admin, "one.txt"), put(admin, "two.txt")
	comment := ok(t, on("files.comments.add", map[string]string{"file": canvas, "text": "both", "files": list(one, two)}), "say")["comment"].(map[string]any)["id"].(string)
	edit := func(text, files string) map[string]any {
		return on("files.comments.edit", map[string]string{"file": canvas, "id": comment, "text": text, "files": files})
	}
	has := func(when string, names ...string) {
		t.Helper()
		if got := commentFiles(t, on, canvas, comment); !slices.Equal(got, names) {
			t.Fatalf("%s: %v, not %v", when, got, names)
		}
	}
	three := put(admin, "three.txt")
	answer := ok(t, edit("one goes, one comes", list(three, two)), "edit")["comment"].(map[string]any)
	if len(answer["files"].([]any)) != 2 || answer["edited"] == nil {
		t.Fatalf("the comment as it is answered: %v", answer)
	}
	has("changed", "three.txt", "two.txt")
	if on("files.info", map[string]string{"file": one})["ok"] != true {
		t.Fatal("a file taken out is its owner's no more")
	}
	ok(t, on("files.comments.edit", map[string]string{"file": canvas, "id": comment, "text": "words alone"}), "words alone")
	has("its words alone changed", "three.txt", "two.txt")
	if got := edit("with another's", list(three, two, put(member, "theirs.txt"))); got["error"] != "file_not_found" {
		t.Fatalf("another's upload: %v", got)
	}
	has("refused", "three.txt", "two.txt")
	if got := ok(t, on("files.comments.list", map[string]string{"file": canvas}), "comments")["comments"].([]any)[0].(map[string]any)["text"]; got != "words alone" {
		t.Fatalf("its words, refused: %v", got)
	}
	if got := edit("", "[]"); got["error"] != "no_text" {
		t.Fatalf("nothing left of it: %v", got)
	}
	ok(t, edit("", list(two)), "a file alone")
	has("a file alone", "two.txt")
	ok(t, edit("none", "[]"), "none")
	has("none")
}

// A comment on a canvas another server keeps, changed with a file of this one's:
// both read it, and the file it had already is the one it was.
func TestCommentEditedWithFilesBetweenServers(t *testing.T) {
	atA, atB, channel := sharedPair(t)
	onA := func(method string, args map[string]string) map[string]any {
		return callAt(t, atA, "admin00000000001", "ada@a.test", method, args)
	}
	onB := func(method string, args map[string]string) map[string]any {
		return callAt(t, atB, "member0000000002", "mo@b.test", method, args)
	}
	canvas := ok(t, onA("conversations.canvases.create", map[string]string{"channel_id": channel, "document_content": `{"type":"markdown","markdown":"a line"}`}), "canvas")["canvas_id"].(string)
	ok(t, onB("conversations.tabs.list", map[string]string{"channel": channel}), "tabs on B")
	address := func(said string) string {
		if strings.HasPrefix(said, "/") {
			return strings.TrimSuffix(atB, "/messenger") + said
		}
		return said
	}
	put := func(name string) string {
		t.Helper()
		got := ok(t, onB("files.getUploadURLExternal", map[string]string{"filename": name, "length": "5"}), "address")
		response, err := http.Post(address(got["upload_url"].(string)), "application/octet-stream", strings.NewReader("hello"))
		if err != nil || response.StatusCode != http.StatusOK {
			t.Fatalf("the bytes: %v %v", response, err)
		}
		response.Body.Close()
		return got["file_id"].(string)
	}
	said := ok(t, onB("files.comments.add", map[string]string{"file": canvas, "text": "from B", "files": `[{"id":"` + put("b.txt") + `"}]`}), "said")["comment"].(map[string]any)
	first := said["files"].([]any)[0].(map[string]any)["id"].(string)
	changed := ok(t, onB("files.comments.edit", map[string]string{"file": canvas, "id": said["id"].(string), "text": "and another", "files": `[{"id":"` + first + `"},{"id":"` + put("c.txt") + `"}]`}), "changed")["comment"].(map[string]any)
	files, _ := changed["files"].([]any)
	if len(files) != 2 || files[0].(map[string]any)["id"] != first {
		t.Fatalf("its files, the first %s: %v", first, files)
	}
	for where, on := range map[string]func(string, map[string]string) map[string]any{"A": onA, "B": onB} {
		if got := commentFiles(t, on, canvas, said["id"].(string)); !slices.Equal(got, []string{"b.txt", "c.txt"}) {
			t.Fatalf("its files on %s: %v", where, got)
		}
	}
	response, err := http.Get(address(files[1].(map[string]any)["url_private"].(string)))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if body, _ := io.ReadAll(response.Body); string(body) != "hello" {
		t.Fatalf("the bytes of the one that came: %d %q", response.StatusCode, body)
	}
}
