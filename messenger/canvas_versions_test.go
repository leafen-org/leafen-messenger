package messenger

import (
	"reflect"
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
