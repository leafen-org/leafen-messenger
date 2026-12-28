package messenger

import "testing"

// TestWhoRenamesChannels renames channels as each kind of person: an
// administrator any public one and a private one they are in, a channel's
// manager their own while they are one, no one else; and each is told whether
// they may, so the screens offer it to them alone.
func TestWhoRenamesChannels(t *testing.T) {
	routes := server(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ids := map[string]string{}
	for _, who := range []string{admin, member, third} {
		ids[who] = ok(t, call(t, routes, who, "auth.test", nil), "auth.test")["user_id"].(string)
	}
	open := channelOf(t, routes, member, "open")
	ok(t, call(t, routes, third, "conversations.join", map[string]string{"channel": open}), "join")
	closed := ok(t, call(t, routes, member, "conversations.create", map[string]string{"name": "closed", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "conversations.invite", map[string]string{"channel": closed, "users": ids[third]}), "invite")

	at := 0
	rename := func(who, channel, want string) {
		t.Helper()
		if want != "channel_not_found" {
			if told := ok(t, call(t, routes, who, "conversations.rules", map[string]string{"channel": channel}), "rules")["may_rename"] == true; told != (want == "") {
				t.Errorf("%s is told they may rename: %v", who, told)
			}
		}
		at++
		got := call(t, routes, who, "conversations.rename", map[string]string{"channel": channel, "name": "renamed-" + string(rune('a'+at))})
		if code, _ := got["error"].(string); code != want {
			t.Errorf("%s renames %s: %v, want %q", who, channel, got, want)
		}
	}
	rename(member, open, "")
	rename(member, closed, "")
	rename(third, open, "not_authorized")
	rename(third, closed, "not_authorized")
	rename(admin, open, "")
	rename(admin, closed, "channel_not_found")
	ok(t, call(t, routes, member, "conversations.leave", map[string]string{"channel": open}), "leave")
	rename(member, open, "not_in_channel")

	role := map[string]string{"role_id": channelManagerRole, "entity_ids": closed, "user_ids": ids[third]}
	ok(t, call(t, routes, member, "admin.roles.addAssignments", role), "make a manager")
	rename(third, closed, "")
	ok(t, call(t, routes, member, "conversations.archive", map[string]string{"channel": closed}), "archive")
	rename(third, closed, "")
	ok(t, call(t, routes, member, "conversations.unarchive", map[string]string{"channel": closed}), "unarchive")
	ok(t, call(t, routes, member, "admin.roles.removeAssignments", role), "unmake them")
	rename(third, closed, "not_authorized")
}
