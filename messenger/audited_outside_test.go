package messenger

import (
	"slices"
	"strings"
	"testing"
)

// TestAuditLogHasChannelsShared goes the whole way of a channel shared with
// another organization, where its administrators look at it first, and has each
// server's log say its own side: who invited, who approved or declined, who
// took it, with which organization it was cut off — and hold no link.
func TestAuditLogHasChannelsShared(t *testing.T) {
	_, _, atA, atB := twoServers(t)
	const admin, member = "admin00000000001", "member0000000002"
	for _, at := range []string{atA, atB} {
		ok(t, callAt(t, at, admin, "ada@a.test", "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")
		for _, who := range []string{admin, member} {
			ok(t, callAt(t, at, who, who+"@x.test", "team.info", nil), "team.info")
		}
	}
	// said are a server's records of channels shared, the oldest first, by who did each.
	said := func(at string) []string {
		found := []string{}
		answer := ok(t, callAt(t, at, admin, "ada@a.test", "admin.logs.list", map[string]string{"limit": "200", "kinds": "channel"}), "the log")
		for _, one := range slices.Backward(answer["entries"].([]any)) {
			entry := one.(map[string]any)
			if action := entry["action"].(string); strings.HasPrefix(action, "external_shared_channel_") {
				actor, _ := entry["actor"].(map[string]any)["user"].(map[string]any)
				by := "no one"
				if name, _ := actor["name"].(string); name != "" {
					by = name
				}
				found = append(found, strings.TrimPrefix(action, "external_shared_channel_")+" by "+by)
			}
		}
		if whole := asJSON(t, answer); strings.Contains(whole, "/connect/") {
			t.Fatalf("the log holds an invitation's link: %s", whole)
		}
		return found
	}
	ok(t, callAt(t, atA, admin, "ada@a.test", "admin.settings.set", map[string]string{"settings": `{"slack_connect_approval_required":true,"slack_connect_invite_requests":true}`}), "settings")
	channel := ok(t, callAt(t, atA, member, "mo@a.test", "conversations.create", map[string]string{"name": "vendors"}), "create")["channel"].(map[string]any)["id"].(string)
	asked := ok(t, callAt(t, atA, member, "mo@a.test", "conversations.inviteShared", map[string]string{"channel": channel, "emails": "mo@b.test"}), "asked")["invite_id"].(string)
	ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.requestSharedInvite.approve", map[string]string{"invite_id": asked}), "let out")
	mine := ok(t, callAt(t, atA, member, "mo@a.test", "conversations.listConnectInvites", nil), "mine")["invites"].([]any)
	link := mine[0].(map[string]any)["invite"].(map[string]any)["link"].(string)
	ok(t, callAt(t, atB, member, "mo@b.test", "conversations.acceptSharedInvite", map[string]string{"link": link}), "accept")
	ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.approveSharedInvite", map[string]string{"invite_id": asked}), "approve")
	ok(t, callAt(t, atA, admin, "ada@a.test", "admin.conversations.disconnectShared", map[string]string{"channel_id": channel}), "disconnect")
	eventually(t, "the copy archived", func() bool {
		return ok(t, callAt(t, atB, member, "mo@b.test", "conversations.info", map[string]string{"channel": channel}), "info")["channel"].(map[string]any)["is_archived"] == true
	})
	other := ok(t, callAt(t, atA, member, "mo@a.test", "conversations.inviteShared", map[string]string{"channel": channel, "emails": "tess@b.test"}), "another")["invite_id"].(string)
	ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.requestSharedInvite.deny", map[string]string{"invite_id": other}), "deny")
	for at, want := range map[string][]string{
		atA: {"invite_created by Mo Member", "invite_approved by Ada Admin", "invite_approved by Ada Admin", "disconnected by Ada Admin", "invite_created by Mo Member", "invite_declined by Ada Admin"},
		atB: {"invite_accepted by Mo Member", "disconnected by no one"},
	} {
		if got := said(at); !slices.Equal(got, want) {
			t.Errorf("the log has %q, not %q", got, want)
		}
	}
}
