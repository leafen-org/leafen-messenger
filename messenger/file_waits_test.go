package messenger

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// filePut puts a file of some bytes up as someone, yet to be sent.
func filePut(t *testing.T, routes http.Handler, who, name, body string) string {
	t.Helper()
	got := ok(t, call(t, routes, who, "files.getUploadURLExternal", map[string]string{"filename": name, "length": strconv.Itoa(len(body))}), "address")
	if status, _, said := raw(t, routes, http.MethodPost, got["upload_url"].(string), body); status != http.StatusOK {
		t.Fatalf("the bytes: %d %s", status, said)
	}
	return got["file_id"].(string)
}

// TestDraftSoundsAndVideos: a video and a sound put in a box are seen and heard
// there after the page is loaded anew, as a picture is seen: a draft says where
// their bytes are, which nobody but who put them up opens. Another kind is
// named alone.
func TestDraftSoundsAndVideos(t *testing.T) {
	routes, service, _ := listServer(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	channel := channelOf(t, routes, admin, "clips")
	files := []string{}
	for _, name := range []string{"a.mp4", "b.mp3", "c.png", "d.pdf"} {
		files = append(files, `{"id":"`+filePut(t, routes, admin, name, "bytes of "+name)+`","name":"`+name+`","size":14}`)
	}
	ok(t, call(t, routes, admin, "drafts.create", map[string]string{"destinations": `[{"channel_id":"` + channel + `"}]`, "text": "see", "files": "[" + strings.Join(files, ",") + "]"}), "draft")
	waiting := ok(t, call(t, routes, admin, "drafts.list", nil), "drafts")["drafts"].([]any)[0].(map[string]any)["files"].([]any)
	if len(waiting) != 4 {
		t.Fatalf("what waits: %v", waiting)
	}
	for at, shown := range []bool{true, true, true, false} {
		one := waiting[at].(map[string]any)
		address, _ := one["url"].(string)
		if (address != "") != shown {
			t.Fatalf("where %v is: %q", one["name"], address)
		}
		if !shown {
			continue
		}
		if _, _, body := raw(t, routes, http.MethodGet, address, ""); body != "bytes of "+one["name"].(string) {
			t.Fatalf("its bytes to who put it up: %q", body)
		}
		if got := call(t, routes, member, "files.info", map[string]string{"file": one["id"].(string)}); got["error"] != "file_not_found" {
			t.Fatalf("%v is another's to see before it is sent: %v", one["name"], got)
		}
		if status, _, body := raw(t, routes, http.MethodGet, strings.SplitN(address, "?", 2)[0], ""); status == http.StatusOK || strings.Contains(body, "bytes of") {
			t.Fatalf("%v is opened by its name alone: %d %q", one["name"], status, body)
		}
	}
}

// TestFileSaysItsLines: a file of words says how many lines it has as it comes
// on a message, so that its card has their room at once; changed, how many it
// has then; one from before they were counted, once its words were read; and
// one of no words, none.
func TestFileSaysItsLines(t *testing.T) {
	routes, service, _ := listServer(t)
	filesFor(service)
	const admin = "admin00000000001"
	channel := channelOf(t, routes, admin, "notes")
	send := func(name, body string) string {
		t.Helper()
		id := filePut(t, routes, admin, name, body)
		ok(t, call(t, routes, admin, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + id + `"}]`, "channel_id": channel}), "send")
		return id
	}
	lines := func(id string) any {
		t.Helper()
		for _, one := range ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any) {
			files, _ := one.(map[string]any)["files"].([]any)
			for _, file := range files {
				if file.(map[string]any)["id"] == id {
					return file.(map[string]any)["lines"]
				}
			}
		}
		t.Fatalf("no message with %s", id)
		return nil
	}
	two, long := send("two.txt", "one\ntwo"), send("long.txt", strings.Repeat("한 줄이 조금 긴 글입니다\n", 4000))
	if got := []any{lines(two), lines(long), lines(send("bytes.txt", "a\x00b\nc")), lines(send("a.pdf", "a\nb"))}; got[0] != 2.0 || got[1] != 4001.0 || got[2] != nil || got[3] != nil {
		t.Fatalf("their lines: %v", got)
	}
	ok(t, call(t, routes, admin, "files.edit", map[string]string{"file": two, "content": "one\ntwo\nthree"}), "edit")
	if got := lines(two); got != 3.0 {
		t.Fatalf("once changed: %v", got)
	}
	if err := service.Data().Write(t.Context(), func(writer *store.Writer) error {
		file, err := service.Data().FileByID(t.Context(), two)
		if err != nil {
			return err
		}
		return writer.SetFileLines(file.PK, file.StoredKey, 0)
	}); err != nil {
		t.Fatal(err)
	}
	if got := lines(two); got != nil {
		t.Fatalf("one from before: %v", got)
	}
	ok(t, call(t, routes, admin, "files.info", map[string]string{"file": two, "content": "true"}), "read")
	if got := lines(two); got != 3.0 {
		t.Fatalf("one from before, once it is read: %v", got)
	}
}
