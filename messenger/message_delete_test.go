package messenger

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
)

// A message goes without its files, and says which stay — unless whoever
// deletes it on their own screen has theirs go too: those nowhere but on it,
// apart from those somewhere else as well. Nobody has another's go, and no app
// or agent has any go with a message.
func TestMessageDeletedWithItsFiles(t *testing.T) {
	routes, service, ids := listServer(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	plans, other := channelOf(t, routes, admin, "plans"), channelOf(t, routes, admin, "other")
	for _, channel := range []string{plans, other} {
		ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": channel}), "join")
	}
	// A message of the member's with files of these names, and its time.
	sent := func(names ...string) (string, map[string]string) {
		t.Helper()
		files, list := map[string]string{}, "["
		for at, name := range names {
			files[name] = uploadFor(t, routes, name, func(method string, args map[string]string) map[string]any {
				return call(t, routes, member, method, args)
			})
			if at > 0 {
				list += ","
			}
			list += `{"id":"` + files[name] + `"}`
		}
		ok(t, call(t, routes, member, "files.completeUploadExternal", map[string]string{"files": list + "]", "channel_id": plans, "initial_comment": "with files"}), "complete")
		last := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans, "limit": "1"}), "history")["messages"].([]any)[0].(map[string]any)
		return last["ts"].(string), files
	}
	there := func(file string) bool {
		return call(t, routes, admin, "files.info", map[string]string{"file": file})["ok"] == true
	}
	left := func(answer map[string]any) int {
		files, _ := answer["files_left"].([]any)
		return len(files)
	}

	ts, files := sent("a.txt", "b.txt")
	if got := ok(t, call(t, routes, member, "chat.delete", map[string]string{"channel": plans, "ts": ts}), "delete"); left(got) != 2 || !there(files["a.txt"]) || !there(files["b.txt"]) {
		t.Fatalf("the message alone: %v", got)
	}

	ts, files = sent("here.txt", "both.txt")
	ok(t, call(t, routes, admin, "files.share", map[string]string{"file": files["both.txt"], "channel": other}), "shared elsewhere")
	asked := ok(t, call(t, routes, member, "chat.delete.files", map[string]string{"channel": plans, "ts": ts}), "which go")
	if here, elsewhere := asked["here"].([]any), asked["elsewhere"].([]any); len(here) != 1 || len(elsewhere) != 1 || here[0].(map[string]any)["id"] != files["here.txt"] {
		t.Fatalf("which go: %v", asked)
	}
	if got := ok(t, call(t, routes, member, "chat.delete", map[string]string{"channel": plans, "ts": ts, "files": "here"}), "with those only here"); left(got) != 1 || there(files["here.txt"]) || !there(files["both.txt"]) {
		t.Fatalf("with those only here: %v", got)
	}

	ts, files = sent("one.txt", "two.txt")
	ok(t, call(t, routes, admin, "files.share", map[string]string{"file": files["two.txt"], "channel": other}), "shared elsewhere")
	if got := ok(t, call(t, routes, member, "chat.delete", map[string]string{"channel": plans, "ts": ts, "files": "here,elsewhere"}), "with all"); left(got) != 0 || there(files["one.txt"]) || there(files["two.txt"]) {
		t.Fatalf("with all: %v", got)
	}

	// An administrator deletes another's message, never their files.
	ts, files = sent("theirs.txt")
	if asked := ok(t, call(t, routes, admin, "chat.delete.files", map[string]string{"channel": plans, "ts": ts}), "another's"); len(asked["here"].([]any))+len(asked["elsewhere"].([]any)) != 0 {
		t.Fatalf("another's: %v", asked)
	}
	if got := ok(t, call(t, routes, admin, "chat.delete", map[string]string{"channel": plans, "ts": ts, "files": "here,elsewhere"}), "another's"); left(got) != 1 || !there(files["theirs.txt"]) {
		t.Fatalf("another's: %v", got)
	}

	// Taken back, a file is its owner's alone again.
	ts, files = sent("back.txt")
	ok(t, call(t, routes, member, "chat.delete", map[string]string{"channel": plans, "ts": ts, "files": "back"}), "taken back")
	if there(files["back.txt"]) || call(t, routes, member, "files.info", map[string]string{"file": files["back.txt"]})["ok"] != true {
		t.Fatal("taken back, the file is not its owner's alone")
	}

	// An app or an agent deletes the message alone, whatever it asks.
	agent := func(method string, args map[string]string) map[string]any {
		form := url.Values{}
		for name, value := range args {
			form.Set(name, value)
		}
		request := httptest.NewRequest(http.MethodPost, "/messenger/api/"+method, strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request = request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: member, Name: "Mo Member", ConnectionID: "key", AppYes: true}))
		response, answer := httptest.NewRecorder(), map[string]any{}
		routes.ServeHTTP(response, request)
		if err := json.Unmarshal(response.Body.Bytes(), &answer); err != nil {
			t.Fatal(err)
		}
		return answer
	}
	app := func(method string, args map[string]string) map[string]any {
		return call(t, routes, member+"@app:test.notes!", method, args)
	}
	for name, by := range map[string]func(string, map[string]string) map[string]any{"an app": app, "an agent": agent} {
		ts, files = sent("app.txt")
		if got := ok(t, by("chat.delete", map[string]string{"channel": plans, "ts": ts, "files": "here,elsewhere"}), name); left(got) != 1 || !there(files["app.txt"]) {
			t.Fatalf("%s: %v", name, got)
		}
	}

	// One a hold keeps on the message isn't taken back, and is said to stay.
	ok(t, call(t, routes, admin, "admin.legalHolds.create", map[string]string{"name": "Case", "users": ids[member]}), "hold")
	ts, files = sent("kept.txt")
	if got := ok(t, call(t, routes, member, "chat.delete", map[string]string{"channel": plans, "ts": ts, "files": "back"}), "taken back under a hold"); left(got) != 1 || !there(files["kept.txt"]) {
		t.Fatalf("taken back under a hold: %v", got)
	}
}

// Files that go with a message are gone from the channel's files at the other
// organization too. Those that stay are in the channel no more, and are the
// other's to open until they are deleted themselves.
func TestDeletedMessagesFilesGoOnBothServers(t *testing.T) {
	s := newSharing(t, "files-with-it")
	s.share()
	// What the other organization has among the channel's files.
	has := func(want string) {
		t.Helper()
		eventually(t, "the other's files: "+want, func() bool {
			names := []string{}
			for _, one := range s.onB("files.list", map[string]string{"channel": s.channel})["files"].([]any) {
				names = append(names, one.(map[string]any)["name"].(string))
			}
			slices.Sort(names)
			return strings.Join(names, " ") == want
		})
	}
	sent := func(names ...string) (string, []string) {
		t.Helper()
		ids, list := []string{}, []string{}
		for _, name := range names {
			got := s.onA("files.getUploadURLExternal", map[string]string{"filename": name, "length": "9"})
			answered, err := http.Post(strings.TrimSuffix(s.atA, "/messenger")+got["upload_url"].(string), "text/plain", strings.NewReader("synthetic"))
			if err != nil || answered.StatusCode != http.StatusOK {
				t.Fatalf("upload: %v %v", answered, err)
			}
			answered.Body.Close()
			ids = append(ids, got["file_id"].(string))
			list = append(list, `{"id":"`+got["file_id"].(string)+`"}`)
		}
		s.onA("files.completeUploadExternal", map[string]string{"files": "[" + strings.Join(list, ",") + "]", "channel_id": s.channel, "initial_comment": "with files"})
		return s.onA("conversations.history", map[string]string{"channel": s.channel, "limit": "1"})["messages"].([]any)[0].(map[string]any)["ts"].(string), ids
	}
	for _, how := range []string{"here", "back"} {
		ts, _ := sent("one.txt", "two.txt")
		has("one.txt two.txt")
		s.onA("chat.delete", map[string]string{"channel": s.channel, "ts": ts, "files": how})
		has("")
	}
	// The message alone, and its files one after the other later.
	ts, ids := sent("one.txt", "two.txt")
	has("one.txt two.txt")
	there := map[string]string{}
	for _, one := range s.onB("files.list", map[string]string{"channel": s.channel})["files"].([]any) {
		there[one.(map[string]any)["name"].(string)] = one.(map[string]any)["id"].(string)
	}
	opens := func(name string) bool {
		return s.refusedOnB("files.info", map[string]string{"file": there[name]}) == nil
	}
	s.onA("chat.delete", map[string]string{"channel": s.channel, "ts": ts})
	eventually(t, "the message gone there", func() bool { return s.found(true, ts) == nil })
	has("")
	if !opens("one.txt") || !opens("two.txt") {
		t.Fatal("a file that stays can't be opened there")
	}
	s.onA("files.delete", map[string]string{"file": ids[0]})
	eventually(t, "the first gone there", func() bool { return !opens("one.txt") })
	if !opens("two.txt") {
		t.Fatal("the second went with the first")
	}
	s.onA("files.delete", map[string]string{"file": ids[1]})
	eventually(t, "the second gone there", func() bool { return !opens("two.txt") })
}
