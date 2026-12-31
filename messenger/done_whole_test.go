package messenger

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// theFile is the messenger's file a test's server keeps, opened beside it.
func theFile(t *testing.T) *sql.DB {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(filepath.Dir(t.TempDir()), "*", "messenger.db"))
	if err != nil || len(found) != 1 {
		t.Fatalf("the messenger's file: %v %v", found, err)
	}
	file, err := sql.Open("sqlite", "file:"+found[0]+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	return file
}

// allOf is every row of some tables, a line each.
func allOf(t *testing.T, file *sql.DB, tables ...string) []string {
	t.Helper()
	lines := []string{}
	for _, table := range tables {
		rows, err := file.Query(`SELECT * FROM ` + table)
		if err != nil {
			t.Fatal(err)
		}
		columns, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			values, to := make([]any, len(columns)), make([]any, len(columns))
			for at := range values {
				to[at] = &values[at]
			}
			if err := rows.Scan(to...); err != nil {
				t.Fatal(err)
			}
			line := table
			for at, value := range values {
				line += fmt.Sprintf(" %s=%v", columns[at], value)
			}
			lines = append(lines, line)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		_ = rows.Close()
	}
	slices.Sort(lines)
	return lines
}

// refused has the file refuse one step of what do does, and says what of the
// file is another than before it was asked.
func refused(t *testing.T, file *sql.DB, step string, do func() map[string]any) {
	t.Helper()
	tables := []string{"conversations", "conversation_workspaces", "conversation_members", "messages", "usergroups", "usergroup_users", "usergroup_channels",
		"conversation_access_groups", "agent_channels", "agent_sessions", "audit_events", "outbound"}
	before := allOf(t, file, tables...)
	if _, err := file.Exec(`CREATE TRIGGER refuses BEFORE ` + step + ` BEGIN SELECT RAISE(ABORT, 'synthetic'); END`); err != nil {
		t.Fatal(err)
	}
	got := do()
	if _, err := file.Exec(`DROP TRIGGER refuses`); err != nil {
		t.Fatal(err)
	}
	if got["ok"] == true {
		t.Fatalf("%s: it wasn't refused: %v", step, got)
	}
	after := allOf(t, file, tables...)
	for _, line := range after {
		if !slices.Contains(before, line) {
			t.Errorf("%s: left half done: %s", step, line)
		}
	}
	for _, line := range before {
		if !slices.Contains(after, line) {
			t.Errorf("%s: gone: %s", step, line)
		}
	}
}

// What takes several steps is done whole or not at all: whichever of them is
// refused, everything is as it was before, and asked again it is done.
func TestDoneWholeOrNotAtAll(t *testing.T) {
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	id := func(answer map[string]any, of string) string { return answer[of].(map[string]any)["id"].(string) }

	t.Run("a private channel started over", func(t *testing.T) {
		routes, _, ids := listServer(t)
		file := theFile(t)
		old := id(ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "hush", "is_private": "true"}), "create"), "channel")
		ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": old, "users": ids[member]}), "invite")
		ok(t, call(t, routes, admin, "conversations.setTopic", map[string]string{"channel": old, "topic": "Synthetic"}), "topic")
		startOver := func() map[string]any {
			return call(t, routes, admin, "conversations.startOver", map[string]string{"channel": old, "users": ids[third]})
		}
		who := `(SELECT pk FROM users WHERE id = '` + ids[third] + `')`
		for _, step := range []string{
			`UPDATE OF name ON conversations`,
			`INSERT ON messages WHEN NEW.subtype = 'channel_name'`,
			`UPDATE OF archived_at ON conversations`,
			`INSERT ON messages WHEN NEW.subtype = 'channel_archive'`,
			`INSERT ON conversations`,
			`UPDATE OF topic ON conversations`,
			`UPDATE OF purpose ON conversations`,
			`INSERT ON conversation_members WHEN NEW.user = ` + who,
			`INSERT ON messages WHEN NEW.subtype = 'channel_join' AND NEW.user = ` + who,
			`INSERT ON audit_events WHEN NEW.action = 'user_channel_join' AND NEW.details LIKE '%` + ids[third] + `%' OR NEW.action = 'user_channel_join' AND NEW.actor LIKE '%` + ids[third] + `%'`,
		} {
			refused(t, file, step, startOver)
		}
		// Whoever is in it reads on, and nobody else is let in.
		ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": old}), "history")
		if got := call(t, routes, third, "conversations.history", map[string]string{"channel": old}); got["ok"] == true {
			t.Fatalf("one never added reads it: %v", got)
		}
		fresh := id(ok(t, startOver(), "started over"), "channel")
		members := ok(t, call(t, routes, admin, "conversations.members", map[string]string{"channel": fresh}), "members")["members"].([]any)
		if len(members) != 3 {
			t.Fatalf("the new one's people: %v", members)
		}
		// Again, beside the one put away before.
		again := id(ok(t, call(t, routes, admin, "conversations.startOver", map[string]string{"channel": fresh}), "started over again"), "channel")
		names := []string{}
		for _, one := range []string{old, fresh, again} {
			names = append(names, ok(t, call(t, routes, admin, "conversations.info", map[string]string{"channel": one}), "info")["channel"].(map[string]any)["name"].(string))
		}
		if got := strings.Join(names, " "); got != "hush-archived hush-archived-2 hush" {
			t.Fatalf("their names: %s", got)
		}
		if got := startOver(); got["error"] != "is_archived" {
			t.Fatalf("one put away started over: %v", got)
		}
	})

	t.Run("a channel kept to groups", func(t *testing.T) {
		routes, _, ids := listServer(t)
		file := theFile(t)
		plans := id(ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans", "is_private": "true"}), "create"), "channel")
		ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": plans, "users": ids[member] + "," + ids[third]}), "invite")
		group := func(name string, people ...string) string {
			made := id(ok(t, call(t, routes, admin, "usergroups.create", map[string]string{"name": name, "handle": name}), "group"), "usergroup")
			ok(t, call(t, routes, admin, "usergroups.users.update", map[string]string{"usergroup": made, "users": strings.Join(people, ",")}), "its people")
			return made
		}
		first, second := group("planners", ids[admin], ids[member]), group("writers", ids[admin], ids[third])
		goes := `DELETE ON conversation_members`
		link := func(way, group string) func() map[string]any {
			return func() map[string]any {
				return call(t, routes, admin, "admin.conversations.restrictAccess."+way, map[string]string{"channel_id": plans, "group_id": group})
			}
		}
		// Linked, whoever is in none of its groups goes with it.
		refused(t, file, goes, link("addGroup", first))
		ok(t, link("addGroup", first)(), "addGroup")
		// Of two, those of the one let go alone go with it.
		ok(t, link("addGroup", second)(), "addGroup")
		ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": plans, "users": ids[third]}), "invite")
		refused(t, file, goes, link("removeGroup", second))
		// Out of the group is out of the channel.
		without := func() map[string]any {
			return call(t, routes, admin, "usergroups.users.update", map[string]string{"usergroup": second, "users": ids[admin]})
		}
		refused(t, file, goes, without)
		ok(t, without(), "out of the group")
		members := anyStrings(ok(t, call(t, routes, admin, "conversations.members", map[string]string{"channel": plans}), "members")["members"].([]any))
		if len(members) != 2 || slices.Contains(members, ids[third]) {
			t.Fatalf("its people: %v", members)
		}
	})

	t.Run("a group with channels of its own", func(t *testing.T) {
		routes, _, ids := listServer(t)
		file := theFile(t)
		channel := func(name, private string) string {
			return id(ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": name, "is_private": private}), name), "channel")
		}
		first, kept, last := channel("first", "false"), channel("kept", "true"), channel("last", "false")
		group := func(name, channels string) string {
			return id(ok(t, call(t, routes, admin, "usergroups.create", map[string]string{"name": name, "handle": name, "users": ids[admin], "channels": channels}), name), "usergroup")
		}
		builders := group("builders", strings.Join([]string{first, kept, last}, ","))
		ok(t, call(t, routes, admin, "admin.conversations.restrictAccess.addGroup", map[string]string{"channel_id": kept, "group_id": group("keepers", "")}), "addGroup")
		joins := func() map[string]any {
			return call(t, routes, admin, "usergroups.users.update", map[string]string{"usergroup": builders, "users": ids[admin] + "," + ids[member]})
		}
		into := func(channel string) string {
			return `INSERT ON conversation_members WHEN NEW.conversation = (SELECT pk FROM conversations WHERE id = '` + channel + `')`
		}
		refused(t, file, into(first), joins)
		refused(t, file, into(last), joins)
		// The one kept to another group is no reason to be out of the rest.
		ok(t, joins(), "into the group")
		for channel, in := range map[string]bool{first: true, kept: false, last: true} {
			members := anyStrings(ok(t, call(t, routes, admin, "conversations.members", map[string]string{"channel": channel}), "members")["members"].([]any))
			if slices.Contains(members, ids[member]) != in {
				t.Fatalf("%s: its people: %v", channel, members)
			}
		}
	})

	t.Run("a channel made with its description", func(t *testing.T) {
		routes, _, _ := listServer(t)
		file := theFile(t)
		make := func() map[string]any {
			return call(t, routes, admin, "admin.conversations.create", map[string]string{"name": "news", "is_private": "false", "description": "Synthetic"})
		}
		refused(t, file, `UPDATE OF purpose ON conversations`, make)
		made := ok(t, make(), "made")["channel_id"].(string)
		if about := ok(t, call(t, routes, admin, "conversations.info", map[string]string{"channel": made}), "info")["channel"].(map[string]any)["purpose"].(map[string]any); about["value"] != "Synthetic" {
			t.Fatalf("its description: %v", about)
		}
	})
}
