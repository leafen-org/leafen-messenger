package store

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"leafen.org/leafen/internal/datafiles"
)

// uniqueIndex is what a table lets stand once: the columns, and the
// condition of an index over some of its rows.
type uniqueIndex struct {
	columns []string
	where   string
}

func uniqueIndexes(t *testing.T, store *Store, table string) []uniqueIndex {
	t.Helper()
	ctx := t.Context()
	listed := func(query string, args ...any) [][2]string {
		rows, err := store.db.QueryContext(ctx, query, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		found := [][2]string{}
		for rows.Next() {
			one := [2]string{}
			if err := rows.Scan(&one[0], &one[1]); err != nil {
				t.Fatal(err)
			}
			found = append(found, one)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return found
	}
	indexes, primary := []uniqueIndex{}, false
	for _, index := range listed(`SELECT l.name, l.origin || ifnull(m.sql, '') FROM pragma_index_list(?) AS l LEFT JOIN sqlite_master AS m ON m.name = l.name WHERE l."unique" = 1`, table) {
		one := uniqueIndex{}
		for _, column := range listed(`SELECT ifnull(name, '(an expression)'), '' FROM pragma_index_info(?) ORDER BY seqno`, index[0]) {
			one.columns = append(one.columns, column[0])
		}
		primary = primary || strings.HasPrefix(index[1], "pk")
		if _, where, some := strings.Cut(index[1], " WHERE "); some {
			one.where = strings.Join(strings.Fields(where), " ")
		}
		indexes = append(indexes, one)
	}
	// A table's own number has no index of its own.
	if !primary {
		one := uniqueIndex{}
		for _, column := range listed(`SELECT name, '' FROM pragma_table_info(?) WHERE pk > 0 ORDER BY pk`, table) {
			one.columns = append(one.columns, column[0])
		}
		indexes = append(indexes, one)
	}
	return indexes
}

// What inviteeRows says may stand once is what the file's own indexes hold to
// be alone, no more and no less, and no words that name people are among what
// stands once: a place that says otherwise would drop a row where it should
// be told to the other, and one that said nothing once kept the messenger
// closed.
func TestInviteePlacesAsTheFileHasThem(t *testing.T) {
	store, err := Open(t.Context(), filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, row := range inviteeRows {
		found := []uniqueIndex{}
		for _, index := range uniqueIndexes(t, store, row.table) {
			if slices.Contains(index.columns, row.column) {
				found = append(found, index)
			}
		}
		if len(found) > 1 {
			t.Errorf("%s: %s stands once by more than one index: %v", row.table, row.column, found)
			continue
		}
		if row.once != (len(found) == 1) {
			t.Errorf("%s: said to stand once by its %s: %v; the file's indexes: %v", row.table, row.column, row.once, found)
			continue
		}
		if !row.once {
			if len(row.same) > 0 || row.where != "" || row.merge != "" {
				t.Errorf("%s: says what of two rows is the same, and any number may stand", row.table)
			}
			continue
		}
		same := slices.DeleteFunc(slices.Clone(found[0].columns), func(column string) bool { return column == row.column })
		slices.Sort(same)
		if said := slices.Sorted(slices.Values(row.same)); !slices.Equal(same, said) || found[0].where != row.where {
			t.Errorf("%s: two rows of one %s are the same by %v where %q, said to be by %v where %q",
				row.table, row.column, same, found[0].where, said, row.where)
		}
		if (row.merge == "") != (row.gathered == "") {
			t.Errorf("%s: says what is gathered of the rows beside the person's, or what is taken on of it, alone", row.table)
		}
	}
	for _, word := range inviteeWords {
		for _, index := range uniqueIndexes(t, store, word.table) {
			for _, column := range word.columns {
				if slices.Contains(index.columns, column) {
					t.Errorf("%s: the words of %s stand once (%v): one ID in another's place may be a second", word.table, column, index.columns)
				}
			}
		}
	}
}

// fileAt makes a file brought up to a step alone, as an earlier program left it.
func fileAt(t *testing.T, path string, version int) *Store {
	t.Helper()
	ctx := t.Context()
	db, err := datafiles.OpenDatabase("file:" + path + "?_pragma=foreign_keys(1)&_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	store := &Store{db: db, turn: make(chan struct{}, 1)}
	if _, err := db.ExecContext(ctx, `CREATE TABLE messenger_schema (version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL) STRICT`); err != nil {
		t.Fatal(err)
	}
	for _, step := range steps {
		if step.version > version {
			break
		}
		if err := store.apply(ctx, step); err != nil {
			t.Fatalf("step %d: %v", step.version, err)
		}
	}
	return store
}

func fill(t *testing.T, store *Store, lines ...string) {
	t.Helper()
	for _, line := range lines {
		if _, err := store.db.ExecContext(context.Background(), line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
	}
}

// Someone (2) invited as 3, who came by the invitation at 2000 s: a direct
// message with whoever invited them (1), a channel, and in it a thread they
// were called into, from before they came.
var cameByInvitation = []string{
	`INSERT INTO organizations (id, name, created_at) VALUES ('E1', 'Org', 1)`,
	`INSERT INTO workspaces (id, org, name, domain, created_at) VALUES ('T1', 'E1', 'One', 'one', 1)`,
	`INSERT INTO users (pk, id, kind, account_id, created_at) VALUES (1, 'UINVITER', 'person', 'inviter', 1), (2, 'UPERSON', 'person', 'person', 2000), (3, 'UINVITED', 'imported', NULL, 1000)`,
	`INSERT INTO invites (id, workspace, email, role, invited_by, created_at, accepted_at, accepted_by, invitee) VALUES ('I1', 'T1', 'a@example.com', 'member', 1, 1000, 2000, 2, 3)`,
	`INSERT INTO conversations (pk, id, kind, org, name, created_at) VALUES (4, 'D4', 'im', 'E1', NULL, 1000), (5, 'C5', 'public', 'E1', 'team', 900)`,
	`INSERT INTO messages (conversation, ts, thread_ts, user, text) VALUES (4, 1100000000, NULL, 1, 'Before you came'), (5, 1200000000, NULL, 1, 'Here is <@UPERSON>'),
		(5, 1300000000, 1300000000, 1, 'A thread'), (5, 1310000000, 1300000000, 1, 'What does <@UPERSON> say?'), (5, 1900000000, NULL, 1, 'Later')`,
	`INSERT INTO conversation_members (conversation, user, joined_at, last_read) VALUES (4, 1, 1000, 1100000000), (4, 2, 1000, 0), (5, 1, 900, 1900000000), (5, 2, 1000, 1900000000)`,
}

// readOf is a person's activity by its keys: whether each item is read.
func readOf(t *testing.T, store *Store, user int64) map[string]bool {
	t.Helper()
	rows, err := store.db.QueryContext(t.Context(), `SELECT key, read_at IS NOT NULL FROM activity WHERE user = ?`, user)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	found := map[string]bool{}
	for rows.Next() {
		var key string
		var read bool
		if err := rows.Scan(&key, &read); err != nil {
			t.Fatal(err)
		}
		found[key] = read
	}
	return found
}

func numberOf(t *testing.T, store *Store, query string, args ...any) int64 {
	t.Helper()
	var number int64
	if err := store.db.QueryRowContext(t.Context(), query, args...).Scan(&number); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return number
}

// Written to in one direct message before they came and after, someone has
// one item of it, the newer, and the file is brought up to its end; what they
// had read is read, what they hadn't isn't, and the thread they were called
// into, which they read, they follow.
func TestWrittenToBeforeTheyCameAndAfter(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	before := fileAt(t, path, 152)
	fill(t, before, cameByInvitation...)
	fill(t, before,
		`INSERT INTO messages (conversation, ts, user, text) VALUES (4, 2100000000, 1, 'And after')`,
		`INSERT INTO files (pk, id, org, user, filetype, name, title, created_at, updated_at) VALUES (7, 'F7', 'E1', 1, 'list', 'Tasks', 'Tasks', 1000, 1000)`,
		`INSERT INTO file_access (file, user, access) VALUES (7, 3, 'write')`,
		`INSERT INTO activity (user, kind, conversation, ts, thread_ts, actor, detail, created_at, key) VALUES
			(3, 'dm', 4, 1100000000, NULL, 1, '{}', 1100000000, 'd:4'), (2, 'dm', 4, 2100000000, NULL, 1, '{}', 2100000000, 'd:4'),
			(3, 'at_user', 5, 1200000000, NULL, 1, '{}', 1200000000, 'm:5:1200000000'), (3, 'at_user', 5, 1310000000, 1300000000, 1, '{}', 1310000000, 'm:5:1310000000'),
			(3, 'list_record_assigned', NULL, NULL, NULL, 1, '{"list":"F7","item":"Rec1"}', 1400000000, 'list:Rec1')`,
		`INSERT INTO thread_subscriptions (user, conversation, thread_ts, subscribed, last_read, updated_at) VALUES (3, 5, 1300000000, 1, 0, 1310), (2, 5, 1300000000, 2, 1310000000, 2050)`)
	if err := before.Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		store, err := Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		if version, err := store.Version(t.Context()); err != nil || version != Newest() {
			t.Fatalf("brought up to %d, %v", version, err)
		}
		want := map[string]bool{"d:4": false, "m:5:1200000000": true, "m:5:1310000000": true, "list:Rec1": false}
		if got := readOf(t, store, 2); len(got) != len(want) || got["d:4"] || !got["m:5:1200000000"] || !got["m:5:1310000000"] || got["list:Rec1"] {
			t.Errorf("their activity, read: %v, not %v", got, want)
		}
		if at := numberOf(t, store, `SELECT ts FROM activity WHERE user = 2 AND key = 'd:4' AND key != ''`); at != 2100000000 {
			t.Errorf("the direct message's item stands at %d, not the newer", at)
		}
		if left := numberOf(t, store, `SELECT (SELECT count(*) FROM activity WHERE user = 3) + (SELECT count(*) FROM thread_subscriptions WHERE user = 3)`); left != 0 {
			t.Errorf("%d rows are the invited one's still", left)
		}
		if follows := numberOf(t, store, `SELECT subscribed FROM thread_subscriptions WHERE user = 2`); follows != threadFollowed {
			t.Errorf("the thread they were called into and read: %d", follows)
		}
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// Those whose items were made theirs unread, by the first program that did
// so, have what they had read read again: not what they have made unread
// since, nor a thread they stopped following.
func TestReadBeforeItWasTheirs(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	before := fileAt(t, path, 173)
	fill(t, before, cameByInvitation...)
	const day = 86400
	fill(t, before,
		`UPDATE messenger_schema SET applied_at = '1970-01-11T00:00:00Z' WHERE version = 153`,
		`INSERT INTO conversations (pk, id, kind, org, name, created_at) VALUES (6, 'C6', 'public', 'E1', 'ops', 900)`,
		`INSERT INTO messages (conversation, ts, thread_ts, user, text) VALUES (6, 1200000000, NULL, 1, '<@UPERSON>'), (6, 1300000000, 1300000000, 1, 'A thread'),
			(6, 1310000000, 1300000000, 1, '<@UPERSON>'), (6, 1900000000, NULL, 1, 'Later')`,
		`INSERT INTO conversation_members (conversation, user, joined_at, last_read) VALUES (6, 2, 1000, 1900000000)`,
		`INSERT INTO activity (user, kind, conversation, ts, thread_ts, actor, created_at, key) VALUES
			(2, 'dm', 4, 1100000000, NULL, 1, 1100000000, 'd:4'), (2, 'at_user', 5, 1200000000, NULL, 1, 1200000000, 'm:5:1200000000'),
			(2, 'at_user', 6, 1200000000, NULL, 1, 1200000000, 'm:6:1200000000')`,
		`INSERT INTO thread_subscriptions (user, conversation, thread_ts, subscribed, last_read, updated_at) VALUES (2, 5, 1300000000, 2, 1310000000, 2050), (2, 6, 1300000000, 0, 1310000000, 2050)`)
	// They opened the second channel on a later day, and made its item unread.
	if _, err := before.db.ExecContext(t.Context(), `INSERT INTO daily_use (day, user, conversation, viewed) VALUES (?, 2, 6, 1)`, 864000/day+1); err != nil {
		t.Fatal(err)
	}
	if err := before.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if got := readOf(t, store, 2); got["d:4"] || !got["m:5:1200000000"] || got["m:6:1200000000"] {
		t.Errorf("read: %v, not what they had read alone", got)
	}
	if follows := numberOf(t, store, `SELECT subscribed FROM thread_subscriptions WHERE user = 2 AND conversation = 5`); follows != threadFollowed {
		t.Errorf("the thread they were called into and only read: %d", follows)
	}
	if follows := numberOf(t, store, `SELECT subscribed FROM thread_subscriptions WHERE user = 2 AND conversation = 6`); follows != threadLeft {
		t.Errorf("the thread they stopped following: %d", follows)
	}
}

// Someone here already who takes an invitation to another of their addresses
// was called, with the invited one, by the same messages.
func TestInvitedAsWellAsHere(t *testing.T) {
	store, err := Open(t.Context(), filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	fill(t, store, cameByInvitation...)
	fill(t, store,
		`UPDATE invites SET accepted_at = NULL, accepted_by = NULL`, `UPDATE users SET created_at = 1000 WHERE pk = 2`,
		`INSERT INTO conversation_members (conversation, user, joined_at, last_read) VALUES (5, 3, 1000, 0)`,
		`INSERT INTO activity (user, kind, conversation, ts, thread_ts, actor, created_at, key) VALUES
			(3, 'at_channel', 5, 1900000000, NULL, 1, 1900000000, 'm:5:1900000000'), (2, 'at_channel', 5, 1900000000, NULL, 1, 1900000000, 'm:5:1900000000'),
			(3, 'at_channel', 5, 1950000000, NULL, 2, 1950000000, 'm:5:1950000000')`,
		`UPDATE activity SET read_at = 1960000000 WHERE user = 2`,
		`INSERT INTO files (pk, id, org, user, filetype, name, title, created_at, updated_at) VALUES (7, 'F7', 'E1', 1, 'quip', 'Plan', 'Plan', 1000, 1000)`,
		`INSERT INTO file_access (file, user, access) VALUES (7, 3, 'write'), (7, 2, 'read')`)
	if err := store.Write(t.Context(), func(w *Writer) error {
		_, err := w.ClaimInvitee(3, 2, Workspace{ID: "T1", Org: "E1"})
		return err
	}); err != nil {
		t.Fatalf("taking the invitation: %v", err)
	}
	// Their own call stands, read; what they called out themselves is no news.
	if got := readOf(t, store, 2); len(got) != 1 || !got["m:5:1900000000"] {
		t.Errorf("their activity, read: %v", got)
	}
	if wide := numberOf(t, store, `SELECT count(*) FROM file_access WHERE file = 7 AND user = 2 AND access = 'write'`); wide != 1 {
		t.Error("the file both were given isn't theirs to change")
	}
	if left := numberOf(t, store, `SELECT (SELECT count(*) FROM activity WHERE user = 3) + (SELECT count(*) FROM file_access WHERE user = 3)`); left != 0 {
		t.Errorf("%d rows are the invited one's still", left)
	}
}

// What administrators made someone invited is the person's as they come: who
// may write in a channel, its manager, its topic's words and the profile
// written for them.
func TestMadeWhileInvited(t *testing.T) {
	store, err := Open(t.Context(), filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	fill(t, store, cameByInvitation...)
	fill(t, store,
		`UPDATE invites SET accepted_at = NULL, accepted_by = NULL`,
		`INSERT INTO profiles (user, org, title, phone, updated_at) VALUES (2, 'E1', '', '1', 2000), (3, 'E1', 'Design lead', '2', 1500)`,
		`UPDATE conversations SET topic = 'Ask <@UINVITED>', prefs = '{"who_can_post":{"type":["admin"],"user":["UINVITED"]}}' WHERE pk = 5`,
		`INSERT INTO conversation_members (conversation, user, joined_at, channel_manager, manager_since) VALUES (5, 3, 1000, 1, 1100)`)
	if err := store.Write(t.Context(), func(w *Writer) error {
		_, err := w.ClaimInvitee(3, 2, Workspace{ID: "T1", Org: "E1"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for what, query := range map[string]string{
		"the title written for them":    `SELECT count(*) FROM profiles WHERE user = 2 AND title = 'Design lead' AND phone = '1'`,
		"the channel they manage":       `SELECT count(*) FROM conversation_members WHERE conversation = 5 AND user = 2 AND channel_manager = 1`,
		"the topic that names them":     `SELECT count(*) FROM conversations WHERE pk = 5 AND topic = 'Ask <@UPERSON>'`,
		"the channel they may write in": `SELECT count(*) FROM conversations WHERE pk = 5 AND json_extract(prefs, '$.who_can_post.user[0]') = 'UPERSON'`,
	} {
		if numberOf(t, store, query) != 1 {
			t.Errorf("%s isn't theirs", what)
		}
	}
}
