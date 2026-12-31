package messenger

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// A channel's member who starts it over lets go of nothing that was set on it:
// the new one is kept to the same groups, goes by the same rules, is managed by
// the same people, and nobody comes into it who couldn't come into the old one.
func TestStartedOverStaysKept(t *testing.T) {
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	id := func(answer map[string]any, of string) string { return answer[of].(map[string]any)["id"].(string) }
	routes, _, ids := listServer(t)
	file := theFile(t)
	old := id(ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans", "is_private": "true"}), "create"), "channel")
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": old, "users": ids[member]}), "invite")
	group := id(ok(t, call(t, routes, admin, "usergroups.create", map[string]string{"name": "Planners", "handle": "planners"}), "a group"), "usergroup")
	ok(t, call(t, routes, admin, "usergroups.users.update", map[string]string{"usergroup": group, "users": ids[admin] + "," + ids[member]}), "its people")
	ok(t, call(t, routes, admin, "admin.usergroups.addChannels", map[string]string{"usergroup_id": group, "channel_ids": old}), "its channel")
	ok(t, call(t, routes, admin, "admin.conversations.restrictAccess.addGroup", map[string]string{"channel_id": old, "group_id": group}), "kept to it")
	ok(t, call(t, routes, admin, "admin.conversations.setConversationPrefs", map[string]string{"channel_id": old,
		"prefs": `{"who_can_post":{"type":["admin"]},"enable_at_channel":{"enabled":false},"can_change_tabs":{"enabled":false},"guest_access":{"enabled":false}}`}), "its rules")
	ok(t, call(t, routes, admin, "admin.conversations.setCustomRetention", map[string]string{"channel_id": old, "duration_days": "30"}), "thirty days")
	ok(t, call(t, routes, admin, "admin.legalHolds.create", map[string]string{"name": "Case", "channels": old}), "a hold")

	// One of none of its groups isn't let in by starting it over, and all stays as it was.
	tables := []string{"conversations", "conversation_members", "messages", "conversation_access_groups", "usergroup_channels", "legal_hold_conversations", "audit_events"}
	before := allOf(t, file, tables...)
	for _, who := range []string{member, admin} {
		if got := call(t, routes, who, "conversations.startOver", map[string]string{"channel": old, "users": ids[third]}); got["error"] != "restricted_action" {
			t.Fatalf("one outside its groups: %v", got)
		}
	}
	if after := allOf(t, file, tables...); !slices.Equal(before, after) {
		t.Fatalf("refused, it changed all the same: %v", after)
	}

	fresh := id(ok(t, call(t, routes, member, "conversations.startOver", map[string]string{"channel": old}), "started over"), "channel")
	for _, method := range []string{"admin.conversations.restrictAccess.listGroups", "admin.conversations.getConversationPrefs", "admin.conversations.getCustomRetention"} {
		was := ok(t, call(t, routes, admin, method, map[string]string{"channel_id": old}), method)
		if now := ok(t, call(t, routes, admin, method, map[string]string{"channel_id": fresh}), method); fmt.Sprint(now) != fmt.Sprint(was) {
			t.Errorf("%s: %v, was %v", method, now, was)
		}
	}
	for what, query := range map[string]string{
		"its groups":     `conversation_access_groups AS k JOIN conversations AS c ON c.pk = k.conversation`,
		"its holds":      `legal_hold_conversations AS k JOIN conversations AS c ON c.pk = k.conversation`,
		"a group's":      `usergroup_channels AS k JOIN conversations AS c ON c.pk = k.conversation`,
		"its managers'":  `conversation_members AS k JOIN conversations AS c ON c.pk = k.conversation AND k.channel_manager = 1`,
		"its retention":  `conversations AS c WHERE retention_messages_days = 30 AND c.id IN (c.id)`,
		"rules it keeps": `conversations AS c, json_each(c.prefs)`,
	} {
		counts := map[string]int{}
		for _, one := range []string{old, fresh} {
			joint := " WHERE "
			if strings.Contains(query, " WHERE ") {
				joint = " AND "
			}
			n := 0
			if err := file.QueryRow(`SELECT count(*) FROM `+query+joint+`c.id = ?`, one).Scan(&n); err != nil {
				t.Fatalf("%s: %v", what, err)
			}
			counts[one] = n
		}
		if counts[old] == 0 && what != "its managers'" || counts[fresh] == 0 || counts[old] != counts[fresh] {
			t.Errorf("%s: %d there, %d in the new one", what, counts[old], counts[fresh])
		}
	}

	// Whoever started it over is what they were in it: no manager of it, and it isn't theirs to open.
	for method, args := range map[string]map[string]string{
		"admin.conversations.setConversationPrefs":       {"channel_id": fresh, "prefs": `{"who_can_post":"type:everyone"}`},
		"admin.conversations.restrictAccess.removeGroup": {"channel_id": fresh, "group_id": group},
		"conversations.invite":                           {"channel": fresh, "users": ids[third]},
		"chat.postMessage":                               {"channel": fresh, "text": "Synthetic"},
	} {
		if got := call(t, routes, member, method, args); got["ok"] == true {
			t.Errorf("%s by a member: %v", method, got)
		}
	}
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": fresh, "text": "Synthetic"}), "an administrator writes")
	if got := call(t, routes, third, "conversations.history", map[string]string{"channel": fresh}); got["ok"] == true {
		t.Errorf("one outside reads the new one: %v", got)
	}
}
