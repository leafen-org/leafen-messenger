package messenger

import (
	"testing"
)

// TestAllItemsView has a list's view of all its items show them all: it can't
// be saved showing some, and one that was saved so before shows them all again.
func TestAllItemsView(t *testing.T) {
	kept := newVersionedList(t, "Task,Count\nWrite,1\nRead,2\n")
	views := func() []any {
		return kept.ask(versionsAdmin, "slackLists.info", map[string]string{})["list"].(map[string]any)["list_metadata"].(map[string]any)["views"].([]any)
	}
	all := views()[0].(map[string]any)
	narrowed := map[string]any{"id": all["id"], "name": all["name"], "type": "table", "is_all_items_view": true, "show_completed_items": true,
		"filters": []map[string]any{{"column_id": kept.column("Count"), "operator": "is", "values": []string{"1"}}}}
	if got := kept.refused(versionsMember, "slackLists.views.edit", map[string]string{"operation": "update", "view": asJSON(t, narrowed)}); got != "invalid_view_metadata" {
		t.Errorf("saved showing some: %q", got)
	}
	// A new view shows some, and is another.
	kept.ask(versionsMember, "slackLists.views.edit", map[string]string{"operation": "add", "view": asJSON(t, narrowed)})
	if now := views(); len(now) != 2 || now[0].(map[string]any)["filters"] != nil || now[1].(map[string]any)["filters"] == nil || now[1].(map[string]any)["is_all_items_view"] != false {
		t.Errorf("views: %v", now)
	}
	narrowed["show_completed_items"] = false
	if _, err := kept.db.Exec(`UPDATE lists SET views = ?`, asJSON(t, []any{narrowed})); err != nil {
		t.Fatal(err)
	}
	if now := views()[0].(map[string]any); now["filters"] != nil || now["show_completed_items"] != true {
		t.Errorf("saved so before: %v", now)
	}
	// What it is laid out as is still everyone's.
	delete(narrowed, "filters")
	narrowed["show_completed_items"], narrowed["columns"] = true, []map[string]any{{"id": kept.column("Count"), "visible": false}}
	kept.ask(versionsMember, "slackLists.views.edit", map[string]string{"operation": "update", "view": asJSON(t, narrowed)})
}
