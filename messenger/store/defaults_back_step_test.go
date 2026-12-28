package store

import (
	"context"
	"path/filepath"
	"testing"
)

// By this step a channel new members came into that stopped being so as
// another setting of it was saved is one again; one someone took out of the
// list isn't, nor one that never was in it.
func TestDefaultChannelsComeBack(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	const audited = `INSERT INTO audit_events (org, event_id, action, entity, details, created_at) VALUES ('E1', lower(hex(randomblob(8))), `
	list := func(was, now string) string {
		return audited + `'pref.enterprise_default_channels', '{"type":"workspace","workspace":{"id":"T1","name":"T1"}}', '{"previous_value":[` + was + `],"new_value":[` + now + `]}', 1)`
	}
	named := func(id string) string { return `{"id":"` + id + `","name":"x"}` }
	rules := func(id string) string {
		return audited + `'channel_posting_pref_changed', '{"type":"channel","channel":{"id":"` + id + `","name":"x","privacy":"public"}}', '{"prefs":{}}', 1)`
	}
	const others = `{"can_huddle":{"enabled":false}}`
	cases := []struct {
		id, prefs string
		// when it was made: 1, as its workspace was.
		made int
		log  []string
		in   bool
	}{
		{"CDROPPED", others, 2, []string{list("", named("CDROPPED")), rules("CDROPPED")}, true},
		{"CBYID", others, 2, []string{list("", `"CBYID"`), rules("CBYID")}, true},
		{"CADDEDTO", others, 2, []string{list("", named("CADDEDTO")), rules("CADDEDTO"), list("", named("COTHER"))}, true},
		{"CTAKENOUT", others, 2, []string{list("", named("CTAKENOUT")), list(named("CTAKENOUT"), ""), rules("CTAKENOUT")}, false},
		{"CBACKANDOUT", others, 2, []string{list("", named("CBACKANDOUT")), rules("CBACKANDOUT"), list("", named("CBACKANDOUT")), list(named("CBACKANDOUT"), "")}, false},
		{"CNEVER", others, 2, []string{rules("CNEVER")}, false},
		{"CFIRST", others, 1, []string{rules("CFIRST")}, true},
		{"CFIRSTOUT", others, 1, []string{list(named("CFIRSTOUT"), ""), rules("CFIRSTOUT")}, false},
		{"CSTILL", `{"default_for_new":1}`, 2, []string{list("", named("CSTILL")), rules("CSTILL")}, true},
	}
	if err := store.Write(ctx, func(w *Writer) error {
		lines := []string{`PRAGMA defer_foreign_keys = ON`, `INSERT INTO organizations (id, name, created_at) VALUES ('E1', 'E1', 1)`,
			`INSERT INTO workspaces (id, org, name, domain, created_at) VALUES ('T1', 'E1', 'T1', 't1', 1)`}
		for _, line := range lines {
			if _, err := w.exec(line); err != nil {
				return err
			}
		}
		for at, one := range cases {
			if _, err := w.exec(`INSERT INTO conversations (pk, id, kind, org, name, created_at, prefs) VALUES (?1, ?2, 'public', 'E1', ?2, ?3, ?4)`, at+1, one.id, one.made, one.prefs); err != nil {
				return err
			}
			for _, line := range append([]string{`INSERT INTO conversation_workspaces (conversation, workspace) SELECT max(pk), 'T1' FROM conversations`}, one.log...) {
				if _, err := w.exec(line); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Twice: what it did isn't done over.
	for range 2 {
		if err := store.Write(ctx, func(w *Writer) error {
			_, err := w.exec(stepDefaultsBack)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	for at, one := range cases {
		var in, kept bool
		if err := store.db.QueryRowContext(ctx, `SELECT ifnull(json_extract(prefs, '$.default_for_new'), 0), json_remove(prefs, '$.default_for_new') = json_remove(?, '$.default_for_new')
			FROM conversations WHERE pk = ?`, one.prefs, at+1).Scan(&in, &kept); err != nil {
			t.Fatal(err)
		}
		if in != one.in || !kept {
			t.Errorf("%s: among them %v, wants %v; its other settings kept %v", one.id, in, one.in, kept)
		}
	}
	var said, before, now int
	if err := store.db.QueryRowContext(ctx, `SELECT count(*), json_array_length(max(details), '$.previous_value'), json_array_length(max(details), '$.new_value')
		FROM audit_events WHERE json_extract(details, '$.given_before') = 1`).Scan(&said, &before, &now); err != nil {
		t.Fatal(err)
	}
	if said != 1 || before != 1 || now != 5 {
		t.Errorf("the log says it %d times, from %d channels to %d", said, before, now)
	}
}
