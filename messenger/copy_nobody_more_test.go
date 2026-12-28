package messenger

import (
	"net/netip"
	"testing"
)

// An organization let to post in a channel alone brings nobody more of its
// people into it, whether or not the server keeping it is there to say so.
// Those in it stay, and one invited there comes in by themselves.
func TestCopyLetsNobodyMoreIn(t *testing.T) {
	s := newSharing(t, "open")
	s.channel = s.onA("conversations.create", map[string]string{"name": "held", "is_private": "true"})["channel"].(map[string]any)["id"].(string)
	in := map[string]string{"channel": s.channel}
	said := s.post("Synthetic, for those in it")
	invited := func(email string) map[string]string {
		return map[string]string{"link": s.onA("conversations.inviteShared", map[string]string{"channel": s.channel, "emails": email, "external_limited": "true"})["url"].(string)}
	}
	ada := s.onBAsAdmin
	ok(t, ada("conversations.acceptSharedInvite", invited("ada@a.test")), "accept")
	eventually(t, "it is on B", func() bool { return len(ok(t, ada("conversations.history", in), "history")["messages"].([]any)) > 0 })
	own := ok(t, ada("conversations.create", map[string]string{"name": "own"}), "create")["channel"].(map[string]any)["id"].(string)
	team := ok(t, ada("team.info", nil), "team.info")["team"].(map[string]any)["id"].(string)
	asTess := func(method string, args map[string]string) map[string]any {
		return callAt(t, s.atB, lineThird, "tess@b.test", method, args)
	}
	tess := ok(t, asTess("auth.test", nil), "auth.test")["user_id"].(string)
	reads := func() bool { return asTess("conversations.history", in)["ok"] == true }
	nobodyMore := func() bool {
		return ok(t, ada("conversations.info", in), "info")["channel"].(map[string]any)["nobody_more_by_host"] == true
	}
	ways := map[string]map[string]string{
		"conversations.invite":       {"channel": s.channel, "users": tess},
		"admin.conversations.invite": {"channel_id": s.channel, "user_ids": tess},
		"admin.users.setGuest":       {"team_id": team, "user_id": tess, "channel_ids": own + "," + s.channel},
		"users.invites.send":         {"emails": "new@b.test", "type": "member", "channel_ids": s.channel},
	}
	refused := func(when string) {
		t.Helper()
		for method, args := range ways {
			if got := ada(method, args); got["error"] != "restricted_action" || got["detail"] != "nobody_more_by_its_keeper" || reads() {
				t.Fatalf("%s %s: %v, read by them: %v", method, when, got, reads())
			}
		}
	}
	if !nobodyMore() {
		t.Fatal("the copy doesn't say it")
	}
	refused("while A is there")
	if acts := ok(t, ada("conversations.rules", in), "rules")["may_act"].(map[string]any); acts["can_add_people"] != false {
		t.Fatalf("offered to add people: %v", acts)
	}
	line := s.b.web.appClient
	s.b.web.appClient = newAppClient(func(netip.Addr) bool { return false })
	refused("while A is away")
	s.b.web.appClient = line

	// One invited there comes in by themselves, and lets nobody else.
	s.onB("conversations.acceptSharedInvite", invited("mo@b.test"))
	refused("as another came")

	// Let to bring people, they do; and those stay as they are let to no more.
	theirs := s.onA("team.externalTeams.list", nil)["organizations"].([]any)[0].(map[string]any)["team_id"].(string)
	turn := func(action string, nobody bool) {
		t.Helper()
		s.onA("conversations.externalInvitePermissions.set", map[string]string{"channel": s.channel, "target_team": theirs, "action": action})
		eventually(t, "B hears of the "+action, func() bool { return nobodyMore() == nobody })
	}
	turn("upgrade", false)
	ok(t, ada("conversations.invite", ways["conversations.invite"]), "invite")
	turn("downgrade", true)
	ok(t, ada("admin.users.setGuest", ways["admin.users.setGuest"]), "guest of it")
	ok(t, ada("admin.users.remove", map[string]string{"team_id": team, "user_id": tess}), "remove")
	ok(t, ada("admin.users.assign", map[string]string{"team_id": team, "user_id": tess}), "assign")
	if !reads() {
		t.Fatalf("who was in it isn't, as %s is said", said)
	}
	if got := s.refusedOnB("conversations.invite", map[string]string{"channel": s.channel, "users": "U0000000000000000"}); got == nil {
		t.Fatal("anyone is let in")
	}
}
