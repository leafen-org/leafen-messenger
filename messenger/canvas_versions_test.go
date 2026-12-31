package messenger

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The history has a version for whoever wrote, at when they did: another's
// first edit after a while doesn't put one before it under the name of whoever
// wrote last, at the time of that edit; nor does an edit that changes nothing,
// nor looking at a list's history again and again.
func TestVersionsAreOfThoseWhoWrote(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	at := time.Now().Truncate(time.Minute).Add(5 * time.Second)
	service.canvases.web.now = func() time.Time { return at }
	made := ok(t, call(t, routes, admin, "canvases.create", map[string]string{"title": "Plan", "document_content": `{"type":"markdown","markdown":"first"}`}), "create")["canvas_id"].(string)
	ok(t, call(t, routes, admin, "canvases.access.set", map[string]string{"canvas_id": made, "access_level": "write", "user_ids": ids[member]}), "access.set")
	add := func(who string) {
		t.Helper()
		ok(t, call(t, routes, who, "canvases.edit", map[string]string{"canvas_id": made,
			"changes": `[{"operation":"insert_at_end","document_content":{"type":"markdown","markdown":"more"}}]`}), "edit")
	}
	type version struct {
		who string
		at  int64
	}
	versions := func(method string, args map[string]string) []version {
		t.Helper()
		found := []version{}
		for _, one := range ok(t, call(t, routes, admin, method, args), method)["versions"].([]any) {
			one := one.(map[string]any)
			found = append(found, version{one["user"].(string), int64(one["edited"].(float64))})
		}
		return found
	}
	add(admin)
	first := version{ids[admin], at.Unix()}
	at = at.Add(time.Hour)
	add(member)
	second := version{ids[member], at.Unix()}
	at = at.Add(time.Hour)
	add(admin)
	want := []version{{ids[admin], at.Unix()}, second, first}
	if got := versions("canvases.versions.list", map[string]string{"canvas_id": made}); !reflect.DeepEqual(got, want) {
		t.Fatalf("a canvas's versions: %v, not %v", got, want)
	}
	list := ok(t, call(t, routes, admin, "slackLists.import", map[string]string{"name": "Plan", "csv": "Task\nWrite\n"}), "import")["list_id"].(string)
	for range 3 {
		if got := versions("slackLists.versions.list", map[string]string{"list_id": list}); len(got) != 1 {
			t.Fatalf("a list's versions, looked at again: %v", got)
		}
		at = at.Add(time.Hour)
	}
}

// A canvas nobody has edited has its history too: as it was made, by who made
// it. It stays so once someone else edits it, and may be put back.
func TestCanvasIsInItsHistoryAsItWasMade(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	at := time.Now().Truncate(time.Minute).Add(5 * time.Second)
	service.canvases.web.now = func() time.Time { return at }
	made := ok(t, call(t, routes, admin, "canvases.create", map[string]string{"title": "Plan", "document_content": `{"type":"markdown","markdown":"as made"}`}), "create")["canvas_id"].(string)
	ok(t, call(t, routes, admin, "canvases.access.set", map[string]string{"canvas_id": made, "access_level": "write", "user_ids": ids[member]}), "access.set")
	versions := func(cursor string) [][3]any {
		t.Helper()
		found := [][3]any{}
		for _, one := range ok(t, call(t, routes, member, "canvases.versions.list", map[string]string{"canvas_id": made, "cursor": cursor}), "versions.list")["versions"].([]any) {
			one := one.(map[string]any)
			found = append(found, [3]any{one["version"], one["user"], one["edited"]})
		}
		return found
	}
	says := func(version string) string {
		t.Helper()
		kept, err := json.Marshal(ok(t, call(t, routes, member, "canvases.versions.get", map[string]string{"canvas_id": made, "version": version}), "versions.get")["blocks"])
		if err != nil {
			t.Fatal(err)
		}
		return string(kept)
	}
	first := [3]any{float64(1), ids[admin], float64(at.Unix())}
	if got := versions(""); !reflect.DeepEqual(got, [][3]any{first}) || !strings.Contains(says("1"), "as made") {
		t.Fatalf("a canvas nobody edited: %v, not %v", got, first)
	}
	if code := call(t, routes, member, "canvases.versions.get", map[string]string{"canvas_id": made, "version": "2"})["error"]; code != "version_not_found" {
		t.Fatalf("a version there isn't: %v", code)
	}
	at = at.Add(time.Hour)
	ok(t, call(t, routes, member, "canvases.edit", map[string]string{"canvas_id": made,
		"changes": `[{"operation":"replace","document_content":{"type":"markdown","markdown":"written over"}}]`}), "edit")
	if got, want := versions(""), [][3]any{{float64(2), ids[member], float64(at.Unix())}, first}; !reflect.DeepEqual(got, want) {
		t.Fatalf("a canvas edited an hour after: %v, not %v", got, want)
	}
	if was, now := says("1"), says("2"); !strings.Contains(was, "as made") || !strings.Contains(now, "written over") {
		t.Fatalf("as it was made %s, and as it was written over %s", was, now)
	}
	at = at.Add(time.Hour)
	ok(t, call(t, routes, member, "canvases.versions.restore", map[string]string{"canvas_id": made, "version": "1"}), "restore")
	if now := says("3"); !strings.Contains(now, "as made") {
		t.Fatalf("put back as it was made: %s", now)
	}
}
