package store

import (
	"context"
	"path/filepath"
	"testing"
)

// TestPhonesShownStillWhereWritten: a file brought past the step that has a
// workspace say whether profiles have phone numbers goes on showing them where
// one of its people has one in its organization, what else it was set to kept,
// and nowhere else.
func TestPhonesShownStillWhereWritten(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Write(ctx, func(w *Writer) error {
		for _, line := range []string{
			`INSERT INTO organizations (id, name, created_at) VALUES ('E1', 'E1', 1), ('E2', 'E2', 1)`,
			`INSERT INTO workspaces (id, org, name, domain, created_at) VALUES
				('TSET', 'E1', 'Set', 'set', 1), ('TNEW', 'E1', 'New', 'new', 1), ('TNONE', 'E1', 'None', 'none', 1), ('TLEFT', 'E1', 'Left', 'left', 1), ('TELSE', 'E2', 'Else', 'else', 1)`,
			`INSERT INTO workspace_settings (workspace, key, value) VALUES ('TSET', 'settings', '{"display_email_addresses":"none"}'), ('TNONE', 'settings', '{"display_email_addresses":"none"}')`,
			`INSERT INTO users (pk, id, kind, account_id, created_at) VALUES (1, 'UA1', 'person', 'a1', 1), (2, 'UA2', 'person', 'a2', 1)`,
			`INSERT INTO profiles (user, org, phone, updated_at) VALUES (1, 'E1', '02-000-0000', 1), (2, 'E1', '', 1)`,
			`INSERT INTO workspace_members (workspace, user, role, joined_at, left_at) VALUES
				('TSET', 1, 'member', 1, NULL), ('TNEW', 1, 'member', 1, NULL), ('TNONE', 2, 'member', 1, NULL), ('TLEFT', 1, 'member', 1, 2), ('TELSE', 1, 'member', 1, NULL)`,
		} {
			if _, err := w.exec(line); err != nil {
				return err
			}
		}
		for range 2 { // Again changes nothing.
			if _, err := w.exec(stepPhonesShown); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for workspace, want := range map[string]string{"TSET": `{"display_email_addresses":"none","display_phone_numbers":true}`,
		"TNEW": `{"display_phone_numbers":true}`, "TNONE": `{"display_email_addresses":"none"}`, "TLEFT": "", "TELSE": ""} {
		if got, err := store.WorkspaceSetting(ctx, workspace, "settings"); err != nil || got != want {
			t.Errorf("%s: %q, want %q (%v)", workspace, got, want, err)
		}
	}
}
