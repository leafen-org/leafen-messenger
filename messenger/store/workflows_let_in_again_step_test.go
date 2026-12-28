package store

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
)

// By this step, a workflow that writes in a channel kept to some because whoever
// published it may post there is named there itself: not one refused there now,
// nor one taken out by who manages the channel. Each channel here is written in
// by one workflow, and says what its rules name after.
func TestWorkflowsThatWroteByTheirPublisherAreLetIn(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	// Who publishes, by number: an administrator, a member, a guest, a member who
	// administers the organization.
	const (
		admin, member, guest, whole = 1, 2, 3, 4

		admins  = `{"who_can_post":{"type":["admin"]}}`
		members = `{"who_can_post":{"type":["ra"]}}`
	)
	flow := func(trigger, kind, inputs string) string {
		return `{"trigger":{"type":"` + trigger + `"},"steps":[{"id":"a","type":"` + kind + `","inputs":{` + inputs + `}}]}`
	}
	says := func(channel string) string {
		return flow("link", "send_channel", `"channel":"`+channel+`","message":[]`)
	}
	alone := func(trigger, channel string) string {
		return flow(trigger, "send_ephemeral", `"channel":"`+channel+`","users":["{{trigger.user}}"],"message":[]`)
	}
	named := func(at int) string { return fmt.Sprintf(`{"who_can_post":{"type":["admin"],"user":["B%d"]}}`, at) }
	cases := []struct {
		id, prefs    string
		by           int
		published    string
		app          bool
		log          []string
		post, thread string
	}{
		{id: "CADMIN", prefs: admins, by: admin, published: says("CADMIN"), post: `["B1"]`},
		{id: "CMEMBER", prefs: admins, by: member, published: says("CMEMBER")},
		{id: "CPERSON", prefs: `{"who_can_post":{"type":["admin"],"user":["UP2"]}}`, by: member, published: says("CPERSON"), post: `["UP2","B3"]`},
		{id: "CGROUP", prefs: `{"who_can_post":{"type":["admin"],"subteam":["S1"]}}`, by: member, published: says("CGROUP"), post: `["B4"]`},
		{id: "CNOGROUP", prefs: `{"who_can_post":{"type":["admin"],"subteam":["S2"]}}`, by: member, published: says("CNOGROUP")},
		{id: "CMEMBERS", prefs: members, by: member, published: says("CMEMBERS"), post: `["B6"]`},
		{id: "CGUEST", prefs: members, by: guest, published: says("CGUEST")},
		{id: "CWHOLE", prefs: admins, by: whole, published: says("CWHOLE"), post: `["B8"]`},
		{id: "CTHREADS", prefs: `{"who_can_post":{"type":["admin"]},"can_thread":{"type":["admin"]}}`, by: admin,
			published: `{"trigger":{"type":"reaction","channels":["CTHREADS"]},"steps":[{"id":"a","type":"reply","inputs":{"to":"{{trigger.message}}","message":[]}}]}`, thread: `["B9"]`},
		// Taken out by who manages the channel, and one the channel opened over.
		{id: "CTAKEN", prefs: admins, by: admin, published: says("CTAKEN"), log: []string{named(10), admins, `{"who_can_post":{"type":["admin"]},"can_huddle":{"enabled":false}}`}},
		{id: "COPENED", prefs: admins, by: admin, published: says("COPENED"), log: []string{named(11), `{}`, admins}, post: `["B11"]`},
		{id: "CGIVEN", prefs: named(12), by: admin, published: says("CGIVEN"), log: []string{admins, named(12)}, post: `["B12"]`},
		{id: "CMINE", prefs: admins, by: admin, published: alone("link", "CMINE")},
		// A web request names whom it likes.
		{id: "CHOOK", prefs: admins, by: admin, published: alone("webhook", "CHOOK"), post: `["B14"]`},
		{id: "CAPP", prefs: admins, by: admin, app: true, published: `{"app":"A1","trigger":{},"steps":[{"id":"0","type":"slack:send_message","inputs":{"channel_id":"CAPP","message":"x"}}]}`},
	}
	const logged = `INSERT INTO audit_events (org, event_id, action, entity, details, created_at) VALUES ('E1', ?, 'channel_posting_pref_changed',
		json_object('type', 'channel', 'channel', json_object('id', ?)), json_object('prefs', json(?)), 1)`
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
		for at, role := range []string{"admin", "member", "multi_channel_guest", "member"} {
			run(`INSERT INTO users (pk, id, kind, account_id, created_at) VALUES (?1, 'UP' || ?1, 'person', 'p' || ?1, 1)`, at+1)
			run(`INSERT INTO workspace_members (workspace, user, role, joined_at) VALUES ('T1', ?, ?, 1)`, at+1, role)
		}
		run(`INSERT INTO org_members (org, user, role, joined_at) VALUES ('E1', 2, 'member', 1), ('E1', 4, 'admin', 1)`)
		run(`INSERT INTO usergroups (id, org, handle, name, created_at, updated_at) VALUES ('S1', 'E1', 'one', 'One', 1, 1), ('S2', 'E1', 'two', 'Two', 1, 1)`)
		run(`INSERT INTO usergroup_users (usergroup, user, added_at) VALUES ('S1', 2, 1), ('S2', 1, 1)`)
		for at, one := range cases {
			pk, bot, app := at+1, 100+at+1, ""
			if one.app {
				app = "A1"
			}
			run(`INSERT INTO conversations (pk, id, org, kind, name, created_by, created_at, prefs) VALUES (?1, ?2, 'E1', 'public', ?2, 1, 1, ?3)`, pk, one.id, one.prefs)
			run(`INSERT INTO users (pk, id, kind, created_at) VALUES (?, ?, 'bot', 1)`, bot, fmt.Sprintf("B%d", pk))
			run(`INSERT INTO workflows (id, org, workspace, title, draft, published, bot, link, secret, created_by, created_at, updated_at, published_by, published_at, app)
				VALUES (?1, 'E1', 'T1', 'W', ?2, ?2, ?3, ?1, '', 1, 1, 1, ?4, 1, ?5)`, fmt.Sprintf("Wf%d", pk), one.published, bot, one.by, app)
			for which, prefs := range one.log {
				run(logged, fmt.Sprintf("%s%d", one.id, which), one.id, prefs)
			}
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := store.Write(ctx, func(w *Writer) error {
			_, err := w.exec(stepWorkflowsLetInAgain)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	for at, one := range cases {
		var post, thread string
		var noted int
		if err := store.db.QueryRowContext(ctx, `SELECT ifnull(json_extract(prefs, '$.who_can_post.user'), ''), ifnull(json_extract(prefs, '$.can_thread.user'), ''),
			(SELECT count(*) FROM audit_events WHERE json_extract(entity, '$.channel.id') = c.id AND json_extract(details, '$.given_before') = 1) FROM conversations AS c WHERE pk = ?`,
			at+1).Scan(&post, &thread, &noted); err != nil {
			t.Fatal(err)
		}
		if post != one.post || thread != one.thread {
			t.Errorf("%s: posts %s, answers %s; wants %s, %s", one.id, post, thread, one.post, one.thread)
		}
		if changed := one.post+one.thread != "" && one.id != "CGIVEN"; changed != (noted == 1) || noted > 1 {
			t.Errorf("%s: the log says it %d times", one.id, noted)
		}
	}
}
