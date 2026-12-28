package messenger

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"testing"
)

// bringExport brings an export in to the end, its people as who they are here.
func bringExport(t *testing.T, routes http.Handler, admin string, parts, people map[string]string) {
	t.Helper()
	body := packedExport(t, parts)
	got := ok(t, call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": "export.zip", "length": strconv.Itoa(len(body))}), "upload url")
	if status, _, said := raw(t, routes, http.MethodPost, got["upload_url"].(string), body); status != http.StatusOK {
		t.Fatalf("the bytes: %d %s", status, said)
	}
	id := ok(t, call(t, routes, admin, "imports.open", map[string]string{"upload_id": got["file_id"].(string)}), "imports.open")["import"].(map[string]any)["id"].(string)
	who, _ := json.Marshal(people)
	ok(t, call(t, routes, admin, "imports.start", map[string]string{"import_id": id, "files": "false", "people": string(who)}), "imports.start")
	until(t, "the import", func() bool {
		info := ok(t, call(t, routes, admin, "imports.info", map[string]string{"import_id": id}), "imports.info")["import"].(map[string]any)
		if info["status"] == "failed" {
			t.Fatalf("the import: %v", info["plan"].(map[string]any)["error"])
		}
		return info["status"] == "completed"
	})
}

// TestImportPastThoseWhoLeft brings a new channel in whose people one, matched
// in an earlier import, has left the workspace since: it comes without them,
// and what they wrote in it is theirs.
func TestImportPastThoseWhoLeft(t *testing.T) {
	routes, service, ids := listServer(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	parts := map[string]string{"groups.json": `[]`}
	bringExport(t, routes, admin, parts, map[string]string{"U01ADA": ids[admin], "U02MO": ids[member]})
	ok(t, call(t, routes, admin, "admin.users.remove", map[string]string{"user_id": ids[member]}), "remove")
	parts["channels.json"] = `[{"id":"C09LATER1","name":"later","created":1600000100,"creator":"U02MO","members":["U01ADA","U02MO"]}]`
	parts["groups.json"] = `[{"id":"G09THEIRS","name":"theirs","created":1600000100,"creator":"U02MO","members":["U02MO"]}]`
	parts["later/2023-11-14.json"] = `[{"type":"message","user":"U02MO","text":"Before they left","ts":"1700000000.000200"}]`
	bringExport(t, routes, admin, parts, nil)
	members := ok(t, call(t, routes, admin, "conversations.members", map[string]string{"channel": "C09LATER1"}), "members")["members"].([]any)
	if !slices.Equal(members, []any{ids[admin]}) {
		t.Fatalf("its people: %v", members)
	}
	history := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": "C09LATER1"}), "history")["messages"].([]any)
	if len(history) != 1 || history[0].(map[string]any)["user"] != ids[member] {
		t.Fatalf("what they wrote: %v", history)
	}
}
