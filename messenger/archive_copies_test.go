package messenger

import "testing"

func (s *sharing) onBAsAdmin(method string, args map[string]string) map[string]any {
	s.t.Helper()
	return callAt(s.t, s.atB, lineAdmin, "ada@a.test", method, args)
}

// The server that keeps a channel says whether it is archived: its copies are
// with it, and only it brings them back. A server that put its copy away by
// itself keeps it so.
func TestKeeperArchivesItsChannelEverywhere(t *testing.T) {
	s := newSharing(t, "plans")
	s.share()
	in := map[string]string{"channel": s.channel}
	is := func(what string, archived, byHost bool) {
		t.Helper()
		eventually(t, what, func() bool {
			channel := s.onB("conversations.info", in)["channel"].(map[string]any)
			return (channel["is_archived"] == true) == archived && (channel["is_archived_by_host"] == true) == byHost
		})
	}
	ok(t, s.onBAsAdmin("conversations.join", in), "join")
	first := s.post("Synthetic plans")
	eventually(t, "it is on B", func() bool { return s.found(true, first) != nil })

	s.onA("conversations.archive", in)
	is("archived with A's", true, true)
	if got := s.refusedOnB("chat.postMessage", map[string]string{"channel": s.channel, "text": "Synthetic"}); got != "is_archived" {
		t.Fatalf("written in: %v", got)
	}
	for method, args := range map[string]map[string]string{"conversations.unarchive": in, "admin.conversations.unarchive": {"channel_id": s.channel}} {
		if got := s.onBAsAdmin(method, args); got["error"] != "restricted_action" || got["detail"] != "archived_by_its_keeper" {
			t.Fatalf("%s by B's administrator: %v", method, got)
		}
	}
	// Reacted to it still is, as any archived channel's messages are.
	s.onB("reactions.add", map[string]string{"channel": s.channel, "timestamp": first, "name": "eyes"})
	eventually(t, "the reaction is on A", func() bool { return s.found(false, first)["reactions"] != nil })
	s.onA("conversations.unarchive", in)
	is("back with A's", false, false)
	s.onB("chat.postMessage", map[string]string{"channel": s.channel, "text": "Synthetic again"})

	// B's own putting away is B's to undo, whatever A does meanwhile.
	ok(t, s.onBAsAdmin("conversations.archive", in), "archive on B")
	is("put away by B", true, false)
	s.onA("conversations.archive", in)
	is("archived there too", true, true)
	s.onA("conversations.unarchive", in)
	is("put away by B still", true, false)
	ok(t, s.onBAsAdmin("conversations.unarchive", in), "unarchive on B")
	is("open", false, false)
}

// In a copy whose sharing ended nothing is reacted to, and it says so before
// anyone tries.
func TestEndedCopyTakesNoReactions(t *testing.T) {
	s := newSharing(t, "ended")
	s.share()
	in := map[string]string{"channel": s.channel}
	ts := s.post("Synthetic")
	eventually(t, "it is on B", func() bool { return s.found(true, ts) != nil })
	if got := s.onB("conversations.rules", in); got["no_reactions"] == true {
		t.Fatalf("shared: %v", got)
	}
	team := s.onA("team.externalTeams.list", nil)["organizations"].([]any)[0].(map[string]any)["team_id"].(string)
	s.onA("team.externalTeams.disconnect", map[string]string{"target_team": team})
	eventually(t, "it says so", func() bool {
		return callAt(t, s.atB, lineMember, "mo@b.test", "conversations.rules", in)["no_reactions"] == true
	})
	if got := s.refusedOnB("reactions.add", map[string]string{"channel": s.channel, "timestamp": ts, "name": "eyes"}); got != "not_connected" {
		t.Fatalf("reacted to: %v", got)
	}
}
