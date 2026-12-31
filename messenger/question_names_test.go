package messenger

import (
	"strings"
	"testing"
)

// TestAQuestionNamesWhatIsDone puts beside what a call is done to another channel
// or person the method doesn't look at: its question names the former alone.
func TestAQuestionNamesWhatIsDone(t *testing.T) {
	routes, service, ids := listServerChecked(t, onlyAsked)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	made := func(name string) string {
		return ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": name}), name)["channel"].(map[string]any)["id"].(string)
	}
	meant, decoy, team := made("meant"), made("decoy"), ok(t, call(t, routes, admin, "team.info", nil), "team")["team"].(map[string]any)["id"].(string)
	for method, args := range map[string]map[string]string{
		"admin.conversations.bulkArchive": {"channel_ids": meant, "channel_id": decoy, "channel": decoy}, "admin.conversations.bulkDelete": {"channel_ids": meant, "channel_id": decoy},
		"admin.conversations.bulkMove": {"channel_ids": meant, "channel_id": decoy, "target_team_id": team}, "admin.conversations.delete": {"channel_id": meant, "channel": decoy, "channel_ids": decoy},
		"admin.conversations.convertToPrivate": {"channel_id": meant, "channel": decoy},
		"admin.users.session.reset":            {"user_id": ids[member], "user_ids": ids[third], "session_id": ids[third] + ".1"},
		"admin.users.session.resetBulk":        {"user_ids": ids[member], "user_id": ids[third], "session_id": ids[third] + ".1"},
		"admin.users.session.invalidate":       {"session_id": ids[member] + ".s1", "user_id": ids[third], "user_ids": ids[third]},
	} {
		got := asksOf(t, service, admin, method, args)
		if named := strings.Contains(got, "#meant") || strings.Contains(got, "Mo Member"); !named || strings.Contains(got, "decoy") || strings.Contains(got, "Tess") {
			t.Errorf("%s asks: %q", method, got)
		}
	}
	ok(t, call(t, routes, admin, "admin.conversations.convertToPrivate", map[string]string{"channel_id": meant, "channel": decoy}), "private")
	if got := ok(t, call(t, routes, admin, "conversations.info", map[string]string{"channel": meant}), "info")["channel"].(map[string]any); got["is_private"] != true {
		t.Errorf("the one it asked about stays public: %v", got)
	}
}
