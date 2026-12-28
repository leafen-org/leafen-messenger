package store

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
)

// By this step, a workflow that wrote in a channel kept to some for posting is
// named among those who may, and one that didn't, or couldn't go on, isn't.
// Each channel here is written in by one workflow (or none), and says what its
// rules name after.
func TestWorkflowsThatWroteAreLetIn(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	const (
		admins  = `{"who_can_post":{"type":["admin"]},"default_for_new":1}`
		some    = `{"who_can_post":{"type":["admin"],"user":["UP2"]}}`
		threads = `{"who_can_post":{"type":["admin"]},"can_thread":{"type":["admin"]}}`
	)
	says := func(channel string) string {
		return `{"id":"a","type":"send_channel","inputs":{"channel":"` + channel + `","message":[]}}`
	}
	flow := func(trigger, steps string) string { return `{"trigger":` + trigger + `,"steps":[` + steps + `]}` }
	link := func(steps string) string { return flow(`{"type":"link"}`, steps) }
	reacted := func(channel, steps string) string {
		return flow(`{"type":"reaction","emoji":"eyes","channels":["`+channel+`"]}`, steps)
	}
	cases := []struct {
		id, prefs, kind string
		// by published it (1 a member who is in the channel, 2 one who left the workspace, 3 one in no channel).
		by           int
		published    string
		app, off     bool
		run          string
		more         []string
		post, thread string
	}{
		{id: "CSAYS", prefs: admins, published: link(says("CSAYS")), post: `["B1"]`},
		{id: "CSOME", prefs: some, published: link(says("CSOME")), post: `["UP2","B2"]`},
		{id: "CWITHIN", prefs: admins, published: link(`{"id":"b","type":"branch","branches":[{"id":"x","steps":[{"id":"r","type":"repeat","inputs":{"times":"2"},"steps":[` + says("CWITHIN") + `]}]}]}`), post: `["B3"]`},
		{id: "CALONE", prefs: admins, published: link(`{"id":"a","type":"send_ephemeral","inputs":{"channel":"CALONE","users":["UP1"],"message":[]}}`), post: `["B4"]`},
		{id: "COPEN", prefs: `{"can_huddle":{"enabled":false}}`, published: link(says("COPEN"))},
		{id: "CDRAFT", prefs: admins},
		{id: "COFF", prefs: admins, published: link(says("COFF")), off: true},
		{id: "CLEFT", prefs: admins, published: link(says("CLEFT")), by: 2},
		{id: "CPRIVATE", kind: "private", prefs: admins, published: link(says("CPRIVATE")), post: `["B9"]`},
		{id: "CUNSEEN", kind: "private", prefs: admins, published: link(says("CUNSEEN")), by: 3},
		{id: "CBACK", prefs: admins, published: reacted("CBACK", `{"id":"a","type":"send_channel","inputs":{"channel":"{{trigger.channel}}","message":[]}}`), post: `["B11"]`},
		// A thread kept to nobody of its own takes answers from anyone.
		{id: "CANSWERS", prefs: admins, published: reacted("CANSWERS", `{"id":"a","type":"reply","inputs":{"to":"{{trigger.message}}","message":[]}}`)},
		{id: "CTHREADS", prefs: threads, published: reacted("CTHREADS", `{"id":"a","type":"reply","inputs":{"to":"{{trigger.message}}","message":[]}}`), thread: `["B13"]`},
		{id: "COWN", prefs: threads, published: link(says("COWN") + `,{"id":"c","type":"canvas_reply","inputs":{"canvas":"F1","to":"{{a.message}}"}}`), post: `["B14"]`, thread: `["B14"]`},
		// Where its values take it is known by where it wrote.
		{id: "CWROTE", prefs: admins, published: link(`{"id":"a","type":"send_channel","inputs":{"channel":"{{f.where}}","message":[]}}`), post: `["B15"]`,
			more: []string{`INSERT INTO messages (conversation, ts, user, bot, text) VALUES (?1, 1700000000000001, ?2, ?3, 'x')`}},
		{id: "CANSWERED", prefs: threads, published: link(`{"id":"a","type":"send_channel","inputs":{"channel":"{{f.where}}","message":[]}}`),
			more: []string{`INSERT INTO messages (conversation, ts, thread_ts, user, bot, text) VALUES (?1, 1700000000000002, 1700000000000001, ?2, ?3, 'x')`}},
		{id: "CSHARES", prefs: admins, published: link(`{"id":"a","type":"list_share","inputs":{"list":"F1","channel":"CSHARES"}}`)},
		// Changed since a run of it began, which goes on as it was.
		{id: "CWAITS", prefs: admins, published: link(says("COPEN")), run: link(says("CWAITS")), post: `["B18"]`},
		{id: "CAPP", prefs: admins, app: true, published: `{"app":"A1","trigger":{},"steps":[{"id":"0","type":"slack:send_message","inputs":{"channel_id":"{{inputs.channel}}","message":"x"}}]}`, post: `["B19"]`,
			more: []string{`INSERT INTO messages (conversation, ts, user, bot, text) VALUES (?1, 1700000000000001, ?2, ?3, 'x')`}},
		{id: "CELSEWHERE", prefs: admins, published: link(says("CELSEWHERE")), more: []string{`UPDATE conversations SET host_server = 'S1' WHERE pk = ?1`}},
		// Shown to who started it alone, it is written nowhere.
		{id: "CMINE", prefs: admins, published: link(`{"id":"a","type":"send_ephemeral","inputs":{"channel":"CMINE","users":["{{trigger.user}}"],"message":[]}}`)},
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
		run(`PRAGMA defer_foreign_keys = ON`)
		run(`INSERT INTO organizations (id, name, created_at) VALUES ('E1', 'E1', 1)`)
		run(`INSERT INTO workspaces (id, org, name, domain, created_at) VALUES ('T1', 'E1', 'T1', 't1', 1)`)
		for pk := 1; pk <= 3; pk++ {
			run(`INSERT INTO users (pk, id, kind, account_id, created_at) VALUES (?1, 'UP' || ?1, 'person', 'p' || ?1, 1)`, pk)
			run(`INSERT INTO workspace_members (workspace, user, role, joined_at, left_at) VALUES ('T1', ?1, 'member', 1, CASE ?1 WHEN 2 THEN 2 END)`, pk)
		}
		for at, one := range cases {
			pk, bot, by, flow := at+1, 100+at+1, max(one.by, 1), fmt.Sprintf("Wf%d", at+1)
			kind := one.kind
			if kind == "" {
				kind = "public"
			}
			run(`INSERT INTO conversations (pk, id, org, kind, name, created_by, created_at, prefs) VALUES (?, ?, 'E1', ?, ?, 1, 1, ?)`, pk, one.id, kind, one.id, one.prefs)
			run(`INSERT INTO conversation_members (conversation, user, joined_at) VALUES (?, 1, 1)`, pk)
			run(`INSERT INTO users (pk, id, kind, created_at) VALUES (?, ?, 'bot', 1)`, bot, fmt.Sprintf("B%d", pk))
			published, draft, app, deleted := any(nil), one.published, "", any(nil)
			if one.published == "" {
				draft = link(says(one.id))
			} else {
				published = one.published
			}
			if one.app {
				app = "A1"
			}
			if one.off {
				deleted = 2
			}
			run(`INSERT INTO workflows (id, org, workspace, title, draft, published, bot, link, secret, created_by, created_at, updated_at, published_by, published_at, app, deleted_at)
				VALUES (?1, 'E1', 'T1', 'W', ?2, ?3, ?4, ?1, '', 1, 1, 1, ?5, 1, ?6, ?7)`, flow, draft, published, bot, by, app, deleted)
			if one.run != "" {
				run(`INSERT INTO workflow_runs (id, workflow, started_how, status, state, started_at, updated_at) VALUES ('Wx1', ?, 'link', 'waiting', json_object('definition', json(?)), 1, 1)`, flow, one.run)
			}
			for _, line := range one.more {
				if line[0] == 'U' {
					run(line, pk)
				} else {
					run(line, pk, bot, flow)
				}
			}
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// Twice: what it did isn't done over.
	for range 2 {
		if err := store.Write(ctx, func(w *Writer) error {
			_, err := w.exec(stepWorkflowsLetIn)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	for at, one := range cases {
		var post, thread string
		var noted, kept int
		if err := store.db.QueryRowContext(ctx, `SELECT ifnull(json_extract(prefs, '$.who_can_post.user'), ''), ifnull(json_extract(prefs, '$.can_thread.user'), ''),
			(SELECT count(*) FROM audit_events WHERE action = 'channel_posting_pref_changed' AND json_extract(entity, '$.channel.id') = c.id
				AND json_extract(details, '$.given_before') = 1 AND json_extract(details, '$.prefs') = json(c.prefs)),
			ifnull(json_extract(prefs, '$.default_for_new'), 0) FROM conversations AS c WHERE pk = ?`, at+1).Scan(&post, &thread, &noted, &kept); err != nil {
			t.Fatal(err)
		}
		wants := one.post
		if one.prefs == some && wants == "" {
			wants = `["UP2"]`
		}
		if post != wants || thread != one.thread {
			t.Errorf("%s: posts %s, answers %s; wants %s, %s", one.id, post, thread, wants, one.thread)
		}
		if changed := one.post+one.thread != ""; changed != (noted == 1) || noted > 1 {
			t.Errorf("%s: the log says it %d times", one.id, noted)
		}
		if one.prefs == admins && kept != 1 {
			t.Errorf("%s lost what else its rules say", one.id)
		}
	}
}
