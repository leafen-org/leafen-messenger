package store

import (
	"context"
	"path/filepath"
	"testing"
)

// Before it was noted who let a guest into a channel, one who is a guest of every
// workspace of theirs that has it was let into it, by nobody knows which; whoever is a
// member of one of those may be there by that alone, and nothing is said of them.
func TestWhoLetAGuestInOfBefore(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	const guest, single, member = "multi_channel_guest", "single_channel_guest", "member"
	people := []struct {
		id, first, second string
		// what is noted of their row of a channel of the first alone, of one both have,
		// and of the organization's.
		own, shared, everyones string
	}{
		{"UONE", single, "", "?", "?", "?"},
		{"UBOTH", guest, single, "?", "?", "?"},
		{"UMEMBERTOO", guest, member, "?", "", ""},
		{"UMEMBER", member, member, "", "", ""},
		{"UOUT", guest, "-" + guest, "?", "?", "?"},
		{"UOUTMEMBER", guest, "-" + member, "?", "?", "?"},
	}
	if err := store.Write(ctx, func(w *Writer) error {
		lines := []string{`ALTER TABLE conversation_members DROP COLUMN let_in`, `ALTER TABLE conversation_members_aside DROP COLUMN let_in`,
			`INSERT INTO organizations (id, name, created_at) VALUES ('E1', 'E1', 1)`,
			`INSERT INTO workspaces (id, org, name, domain, created_at) VALUES ('T1', 'E1', 'T1', 't1', 1), ('T2', 'E1', 'T2', 't2', 1)`,
			`INSERT INTO conversations (pk, id, kind, org, name, created_at, org_wide) VALUES (1, 'COWN', 'private', 'E1', 'own', 1, 0),
				(2, 'CSHARED', 'private', 'E1', 'shared', 1, 0), (3, 'CEVERYONES', 'public', 'E1', 'everyones', 1, 1), (4, 'D1', 'im', 'E1', NULL, 1, 0)`,
			`INSERT INTO conversation_workspaces (conversation, workspace) VALUES (1, 'T1'), (2, 'T1'), (2, 'T2')`}
		for _, line := range lines {
			if _, err := w.exec(line); err != nil {
				return err
			}
		}
		for at, one := range people {
			if _, err := w.exec(`INSERT INTO users (pk, id, kind, account_id, created_at) VALUES (?1, ?2, 'person', lower(substr(?2, 2)), 1)`, at+1, one.id); err != nil {
				return err
			}
			for place, role := range map[string]string{"T1": one.first, "T2": one.second} {
				if role == "" {
					continue
				}
				var left any
				if role[0] == '-' {
					role, left = role[1:], 5
				}
				if _, err := w.exec(`INSERT INTO workspace_members (workspace, user, role, joined_at, left_at) VALUES (?, ?, ?, 1, ?)`, place, at+1, role, left); err != nil {
					return err
				}
			}
			if _, err := w.exec(`INSERT INTO conversation_members (conversation, user, joined_at) SELECT pk, ?, 1 FROM conversations`, at+1); err != nil {
				return err
			}
		}
		_, err := w.exec(stepLetIn)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for at, one := range people {
		for channel, want := range []string{one.own, one.shared, one.everyones, ""} {
			var got string
			if err := store.db.QueryRowContext(ctx, `SELECT let_in FROM conversation_members WHERE conversation = ? AND user = ?`, channel+1, at+1).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Errorf("%s in channel %d: let in by %q, not %q", one.id, channel+1, got, want)
			}
		}
	}
}
