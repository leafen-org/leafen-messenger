package messenger

import (
	"testing"
	"time"
)

// Direct messages between two organizations end for both as one disconnects
// the other, and the connection made again alone opens none of them. Either of
// the two opens them again, as they first were opened — not while a workspace
// keeps its people inside —, and they go on: the same, all said before in them,
// with one line of the end and one of the going on on each side.
func TestEndedDirectMessagesGoOn(t *testing.T) {
	s := newSharing(t, "ended-dms")
	s.share()
	hello := s.post("Synthetic hello")
	reply := s.onB("chat.postMessage", map[string]string{"channel": s.channel, "text": "Synthetic hello back"})["ts"].(string)
	var adaOnB, moOnA string
	eventually(t, "each known to the other", func() bool {
		if there := s.found(true, hello); there != nil {
			adaOnB = there["user"].(string)
		}
		if there := s.found(false, reply); there != nil {
			moOnA = there["user"].(string)
		}
		return adaOnB != "" && moOnA != ""
	})
	openOnA := map[string]string{"users": moOnA}
	dm := s.onA("conversations.open", openOnA)["channel"].(map[string]any)["id"].(string)
	in := func(channel string) map[string]string { return map[string]string{"channel": channel} }
	lines := func(onB bool) (said []string) {
		call := s.onA
		if onB {
			call = s.onB
		}
		for _, one := range call("conversations.history", in(dm))["messages"].([]any) {
			message := one.(map[string]any)
			word, _ := message["subtype"].(string)
			if word == "" {
				word = message["text"].(string)
			} else if message["frozen"] != "1" {
				t.Fatalf("a line that says not that it ended or goes on: %v", message)
			}
			said = append([]string{word}, said...)
		}
		return said
	}
	reads := func(what string, words ...string) {
		t.Helper()
		var a, b []string
		same := func(said []string) bool {
			if len(said) != len(words) {
				return false
			}
			for at := range words {
				if said[at] != words[at] {
					return false
				}
			}
			return true
		}
		for range 100 {
			if a, b = lines(false), lines(true); same(a) && same(b) {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("%s: %v on A, %v on B, not %v", what, a, b, words)
	}
	say := func(text string) map[string]string { return map[string]string{"channel": dm, "text": text} }
	refusedOnA := func(method string, args map[string]string) any {
		return callAt(t, s.atA, lineAdmin, "ada@a.test", method, args)["error"]
	}
	cut := func() {
		t.Helper()
		team := s.onA("team.externalTeams.list", nil)["organizations"].([]any)[0].(map[string]any)["team_id"].(string)
		s.onA("team.externalTeams.disconnect", map[string]string{"target_team": team})
		eventually(t, "it ended on B", func() bool { return s.refusedOnB("chat.postMessage", say("Synthetic never")) == "is_archived" })
	}
	mayReopen := func(call func(string, map[string]string) map[string]any) any {
		return call("conversations.rules", in(dm))["may_reopen"]
	}
	eventually(t, "it is on B", func() bool {
		return callAt(t, s.atB, lineMember, "mo@b.test", "conversations.info", in(dm))["ok"] == true
	})
	s.onB("chat.postMessage", say("Synthetic before"))
	cut()
	reads("ended", "Synthetic before", "channel_archive")
	// B hears that the conversation ended before it hears that they aren't connected.
	eventually(t, "B knows they are disconnected", func() bool { return mayReopen(s.onB) != true })
	if got := refusedOnA("conversations.open", openOnA); got != "not_connected" || mayReopen(s.onA) == true {
		t.Fatalf("opened while disconnected: %v", got)
	}

	// Connected again, by another channel: they are as they were.
	again := s.onA("conversations.create", map[string]string{"name": "ended-again"})["channel"].(map[string]any)["id"].(string)
	link := s.onA("conversations.inviteShared", map[string]string{"channel": again, "emails": "mo@b.test"})["url"].(string)
	s.onB("conversations.acceptSharedInvite", map[string]string{"link": link})
	if a, b := refusedOnA("chat.postMessage", say("Synthetic never")), s.refusedOnB("chat.postMessage", say("Synthetic never")); a != "is_archived" || b != "is_archived" {
		t.Fatalf("written in once connected again: %v on A, %v on B", a, b)
	}
	if mayReopen(s.onA) != true || mayReopen(s.onB) != true {
		t.Fatal("neither may open it again")
	}
	// Read by its ID, it stays ended.
	s.onA("conversations.open", in(dm))
	// B's workspace connects with no one, or not by direct messages.
	set := func(on string) {
		t.Helper()
		ok(t, callAt(t, s.atB, lineAdmin, "ada@a.test", "admin.settings.set", map[string]string{"settings": `{"slack_connect_enabled":` + on + `}`}), "settings")
	}
	set("false")
	if got := refusedOnA("conversations.open", openOnA); got != "restricted_action" {
		t.Fatalf("opened with a workspace that connects with no one: %v", got)
	}
	if got := s.refusedOnB("conversations.open", map[string]string{"users": adaOnB}); got != "restricted_action" || mayReopen(s.onB) == true {
		t.Fatalf("opened from a workspace that connects with no one: %v", got)
	}
	reads("kept inside", "Synthetic before", "channel_archive")
	set("true")

	// Opened by the one whose server has the copy.
	if got := s.onB("conversations.open", map[string]string{"users": adaOnB})["channel"].(map[string]any)["id"]; got != dm {
		t.Fatalf("opened again as %v, not %s", got, dm)
	}
	reads("opened again on B", "Synthetic before", "channel_archive", "channel_unarchive")
	// By who did, on both sides.
	if by := s.onB("conversations.history", in(dm))["messages"].([]any)[0].(map[string]any)["user"]; by != s.onB("auth.test", nil)["user_id"] {
		t.Fatalf("on B, opened again by %v", by)
	}
	if by := s.onA("conversations.history", in(dm))["messages"].([]any)[0].(map[string]any)["user"]; by != moOnA {
		t.Fatalf("on A, opened again by %v, not %s", by, moOnA)
	}
	s.onA("chat.postMessage", say("Synthetic after"))
	s.onB("chat.postMessage", say("Synthetic after that"))
	reads("said again", "Synthetic before", "channel_archive", "channel_unarchive", "Synthetic after", "Synthetic after that")

	// Ended again, and opened by the one whose server keeps it.
	cut()
	s.onB("conversations.acceptSharedInvite", map[string]string{"link": s.invite("mo@b.test")})
	if got := s.onA("conversations.open", openOnA)["channel"].(map[string]any)["id"]; got != dm {
		t.Fatalf("opened again as %v, not %s", got, dm)
	}
	eventually(t, "it goes on on B", func() bool { return s.refusedOnB("chat.postMessage", say("Synthetic at last")) == nil })
	reads("opened again on A", "Synthetic before", "channel_archive", "channel_unarchive", "Synthetic after", "Synthetic after that", "channel_archive", "channel_unarchive", "Synthetic at last")

	// By an invitation to direct messages, which connects the two again too.
	cut()
	link = s.onA("conversations.inviteSharedDM", map[string]string{"email": "mo@b.test"})["url"].(string)
	if got := s.onB("conversations.acceptSharedInvite", map[string]string{"link": link})["channel_id"]; got != dm {
		t.Fatalf("invited to %v, not %s", got, dm)
	}
	s.onB("chat.postMessage", say("Synthetic by invitation"))
	s.onA("chat.postMessage", say("Synthetic thanks"))
	reads("by invitation", "Synthetic before", "channel_archive", "channel_unarchive", "Synthetic after", "Synthetic after that", "channel_archive", "channel_unarchive", "Synthetic at last",
		"channel_archive", "channel_unarchive", "Synthetic by invitation", "Synthetic thanks")
}
