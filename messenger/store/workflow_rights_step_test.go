package store

import (
	"context"
	"path/filepath"
	"testing"
)

// By this step a file with a published workflow says there is something to tell
// of its workflows' rights, until it is told; one without, and one made now, don't.
func TestNotesWorkflowRights(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	untold := func() bool {
		t.Helper()
		is, err := store.WorkflowRightsUntold(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return is
	}
	run := func(sql string) {
		t.Helper()
		if _, err := store.db.ExecContext(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	if untold() {
		t.Fatal("a file made now")
	}
	run(`PRAGMA foreign_keys = 0; INSERT INTO workflows (id, org, workspace, title, draft, bot, link, secret, created_by, created_at, updated_at) VALUES ('Wf1', 'E1', 'T1', 'A draft', '{}', 1, 'Ft1', '', 1, 1, 1)`)
	run(stepWorkflowRights)
	if untold() {
		t.Fatal("a workflow never published")
	}
	run(`UPDATE workflows SET published = '{}' WHERE id = 'Wf1'`)
	run(stepWorkflowRights)
	run(stepWorkflowRights)
	if !untold() {
		t.Fatal("a published one")
	}
	if err := store.Write(ctx, func(w *Writer) error { return w.WorkflowRightsTold() }); err != nil || untold() {
		t.Fatalf("told: %v", err)
	}
}
