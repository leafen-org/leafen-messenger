package store

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// By this step, whoever made a channel that was brought here manages it, where
// nobody does: one an import noted as its own, one of the first imports, which
// noted none, and one a channel elsewhere was joined to as it was made. A
// channel made here, one that has a manager or had one taken out, and one whose
// maker is a guest, an app, out of it, out of the workspace or back in it after
// leaving stays as it is.
func TestMakersManageWhatWasBrought(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	const came = 1700000000
	channels := []struct {
		id             string
		maker          int64
		job            bool
		more           []string
		managed, wants bool
	}{
		{id: "CNOTED", maker: 1, job: true, wants: true},
		{id: "CLEFTTHERE", maker: 1, job: true, wants: true, more: []string{
			`INSERT INTO messages (conversation, ts, user, text, subtype, import_job) VALUES (?1, 1650000000000001, 1, '', 'channel_leave', 'Im1')`}},
		{id: "CFIRST", maker: 1, wants: true, more: []string{
			`INSERT INTO import_id_map (source_team, source_id, target_kind, target_id, first_job) VALUES ('TOLD', 'CFIRST', 'conversation', 'CFIRST', 'Im1')`,
			`INSERT INTO messages (conversation, ts, user, text, subtype) VALUES (?1, 1650000000000001, 1, '', 'channel_leave')`}},
		{id: "CJOINED", maker: 1, wants: true, more: []string{
			`INSERT INTO bridges (id, conversation, slack_team, slack_channel, token_ref, created_by, created_at) VALUES ('Br1', ?1, 'TOLD', 'CTHERE', '', 1, 1600000001)`}},
		{id: "CHERE", maker: 1},
		{id: "CJOINEDLATER", maker: 1, more: []string{
			`INSERT INTO bridges (id, conversation, slack_team, slack_channel, token_ref, created_by, created_at) VALUES ('Br2', ?1, 'TOLD', 'CTHERE2', '', 1, 1700000000)`}},
		{id: "CWENTINTO", maker: 1, more: []string{
			`INSERT INTO import_id_map (source_team, source_id, target_kind, target_id, first_job) VALUES ('TOLD', 'CTHERE3', 'conversation', 'CWENTINTO', 'Im1')`}},
		{id: "COWN", maker: 1, more: []string{
			`INSERT INTO import_id_map (source_team, source_id, target_kind, target_id, first_job) VALUES ('T1', 'COWN', 'conversation', 'COWN', 'Im1')`}},
		{id: "CMANAGED", maker: 1, job: true, managed: true},
		{id: "CTAKEN", maker: 1, job: true, more: []string{
			`INSERT INTO audit_events (org, event_id, action, actor, entity, details, created_at) VALUES ('E1', 'e1', 'role_removed', '{}', '{}', '{"channel":{"id":"CTAKEN"}}', 1700000001)`}},
		{id: "CTAKENBEFORE", maker: 1, job: true, wants: true, more: []string{
			`INSERT INTO audit_events (org, event_id, action, actor, entity, details, created_at) VALUES ('E1', 'e2', 'role_removed', '{}', '{}', '{"channel":{"id":"CTAKENBEFORE"}}', 1600000001)`}},
		{id: "CLEFTUNSAID", maker: 1, job: true, more: []string{
			`INSERT INTO audit_events (org, event_id, action, actor, entity, details, created_at)
				VALUES ('E1', 'e3', 'user_channel_leave', '{"user":{"id":"UA1"}}', '{"channel":{"id":"CLEFTUNSAID"}}', '{}', 1700000001)`}},
		{id: "CANOTHERLEFT", maker: 1, job: true, wants: true, more: []string{
			`INSERT INTO audit_events (org, event_id, action, actor, entity, details, created_at)
				VALUES ('E1', 'e4', 'user_channel_leave', '{"user":{"id":"UA3"}}', '{"channel":{"id":"CANOTHERLEFT"}}', '{}', 1700000001)`}},
		{id: "CGUEST", maker: 2, job: true},
		{id: "CGONE", maker: 3, job: true},
		{id: "CNAME", maker: 4, job: true},
		{id: "CBOT", maker: 5, job: true},
		{id: "COUTOFIT", maker: 1, job: true, more: []string{`DELETE FROM conversation_members WHERE conversation = ?1`}},
		{id: "CBACK", maker: 1, job: true, more: []string{
			`INSERT INTO messages (conversation, ts, user, text, subtype) VALUES (?1, 1700000100000001, 1, '', 'channel_leave')`}},
	}
	if err := store.Write(ctx, func(w *Writer) error {
		var err error
		run := func(line string, args ...any) {
			if err == nil {
				if _, err = w.exec(line, args...); err != nil {
					err = fmt.Errorf("%s: %w", line, err)
				}
			}
		}
		run(`INSERT INTO organizations (id, name, created_at) VALUES ('E1', 'E1', 1)`)
		run(`INSERT INTO workspaces (id, org, name, domain, created_at) VALUES ('T1', 'E1', 'T1', 't1', 1)`)
		for pk, one := range map[int]struct{ kind, role string }{1: {"person", "member"}, 2: {"person", "multi_channel_guest"}, 3: {"person", "member"}, 4: {"imported", ""}, 5: {"bot", ""}} {
			account := any(nil)
			if one.kind == "person" {
				account = fmt.Sprintf("a%d", pk)
			}
			run(`INSERT INTO users (pk, id, kind, account_id, created_at) VALUES (?1, 'UA' || ?1, ?2, ?3, 1)`, pk, one.kind, account)
			if one.role != "" {
				run(`INSERT INTO org_members (org, user, role, joined_at) VALUES ('E1', ?, 'member', 1)`, pk)
				run(`INSERT INTO workspace_members (workspace, user, role, joined_at) VALUES ('T1', ?, ?, 1)`, pk, one.role)
			}
		}
		run(`UPDATE workspace_members SET left_at = 2 WHERE user = 3`)
		run(`INSERT INTO import_jobs (id, org, kind, status, created_at) VALUES ('Im1', 'E1', 'export', 'completed', ?)`, came)
		for at, one := range channels {
			pk, job := at+1, any(nil)
			if one.job {
				job = "Im1"
			}
			run(`INSERT INTO conversations (pk, id, org, kind, name, created_by, created_at, import_job) VALUES (?, ?, 'E1', 'public', ?, ?, 1600000000, ?)`, pk, one.id, strings.ToLower(one.id), one.maker, job)
			run(`INSERT INTO conversation_members (conversation, user, joined_at, channel_manager) VALUES (?, ?, 1, ?)`, pk, one.maker, one.managed)
			for _, line := range one.more {
				if strings.Contains(line, "?1") {
					run(line, pk)
				} else {
					run(line)
				}
			}
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// What the step runs, on the file as it is now. Twice: what it did isn't done over.
	for range 2 {
		if err := store.Write(ctx, func(w *Writer) error {
			_, err := w.exec(stepMakersManage)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	wanted := []string{}
	for at, one := range channels {
		var manages bool
		err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM conversation_members
			WHERE conversation = ? AND channel_manager = 1)`, at+1).Scan(&manages)
		if err != nil || manages != (one.wants || one.managed) {
			t.Errorf("%s has a manager: %v (%v)", one.id, manages, err)
		}
		if one.wants {
			wanted = append(wanted, one.id)
		}
	}
	rows, err := store.db.QueryContext(ctx, `SELECT json_extract(details, '$.channel.id') FROM audit_events WHERE action = 'role_assigned' AND json_extract(entity, '$.user.id') = 'UA1' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	said := []string{}
	for rows.Next() {
		id := ""
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		said = append(said, id)
	}
	if err := rows.Err(); err != nil || !slices.Equal(said, wanted) {
		t.Errorf("the log says it of %v, not %v (%v)", said, wanted, err)
	}
}
