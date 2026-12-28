package messenger

import (
	"context"
	"testing"
)

// What a workspace asks of its administrators before an invitation goes out isn't
// passed by inviting first and putting the channel into it after: that is for who
// decides there, while the invitation may still be taken.
func TestChannelInvitedToIsPutWhereItIsAskedByWhoDecides(t *testing.T) {
	s := newStrict(t)
	s.set("", `"slack_connect_invite_requests":true`)
	put := func(channel string, wide bool) map[string]string {
		if wide {
			return map[string]string{"channel_id": channel, "org_channel": "true"}
		}
		return map[string]string{"channel_id": channel, "target_team_ids": s.first + "," + s.workspace}
	}
	for name, how := range map[string]struct {
		method string
		args   map[string]string
		wide   bool
	}{"by-mail": {strictInvite, map[string]string{"emails": "mo@b.test"}, false}, "by-link": {"conversations.inviteSharedLink", map[string]string{}, true}} {
		channel := s.onA("admin.conversations.create", map[string]string{"name": name, "is_private": "false", "team_id": s.first})["channel_id"].(string)
		ok(t, s.asTess("conversations.join", map[string]string{"channel": channel}), "join")
		how.args["channel"] = channel
		sent := ok(t, s.asTess(how.method, how.args), name)
		s.refused(name+": put there by who doesn't look after it", s.asTess("admin.conversations.setTeams", put(channel, how.wide)), "restricted_action", "every_workspace_admin_only")
		// Once it can't be taken any more, they may.
		if how.wide {
			ok(t, s.asTess("conversations.disableSharedInviteLink", map[string]string{"invite_id": sent["invite_id"].(string)}), "turned off")
		} else {
			s.at(15)
		}
		ok(t, s.asTess("admin.conversations.setTeams", put(channel, how.wide)), name+": put there")
		s.at(0)
	}
	// Who looks after them all puts it there, and it is taken still.
	channel := s.onA("admin.conversations.create", map[string]string{"name": "by-owner", "is_private": "false", "team_id": s.first})["channel_id"].(string)
	ok(t, s.asTess("conversations.join", map[string]string{"channel": channel}), "join")
	sent := ok(t, s.asTess(strictInvite, map[string]string{"channel": channel, "emails": "mo@b.test"}), "invite")
	s.onA("admin.conversations.setTeams", put(channel, false))
	if got := s.onB("conversations.acceptSharedInvite", map[string]string{"link": sent["url"].(string)}); got["implicit_approval"] != true {
		t.Fatalf("not shared: %v", got)
	}
}

// Whoever looks after the whole organization decides on a channel in several of
// its workspaces, one they never came into among them.
func TestSharingDecidedByWhoLooksAfterTheOrganization(t *testing.T) {
	s := newStrict(t)
	s.set(`"slack_connect_invite_requests":true,"slack_connect_approval_required":true`, "")
	s.a.web.checks.Administrator = func(context.Context, string) (bool, error) { return true, nil }
	third := ok(t, s.asTess("admin.teams.create", map[string]string{"team_name": "Third", "team_domain": "third"}), "a third")["team"].(string)
	channel := s.onA("admin.conversations.create", map[string]string{"name": "of-two", "is_private": "false", "team_id": s.first})["channel_id"].(string)
	s.onA("conversations.join", map[string]string{"channel": channel})
	ok(t, s.asMo("conversations.join", map[string]string{"channel": channel}), "join")
	s.onA("admin.conversations.setTeams", map[string]string{"channel_id": channel, "target_team_ids": s.first + "," + third})

	asked := ok(t, s.asMo(strictInvite, map[string]string{"channel": channel, "emails": "mo@b.test"}), "invite")["invite_id"].(string)
	waits := s.onA("conversations.requestSharedInvite.list", nil)["invite_requests"].([]any)
	if len(waits) != 1 || waits[0].(map[string]any)["id"] != asked {
		t.Fatalf("the organization's owner decides on %v", waits)
	}
	s.onA("conversations.requestSharedInvite.approve", map[string]string{"invite_id": asked})
	// Theirs goes out at once.
	if theirs := s.onA("conversations.inviteSharedLink", map[string]string{"channel": channel}); theirs["url"] == nil || theirs["url"] == "" {
		t.Fatalf("the owner's own waits: %v", theirs)
	}
}
