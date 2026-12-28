package messenger

import (
	"strings"
	"testing"
	"time"
)

// at has both servers' clocks run days ahead.
func (s *sharing) at(days int) {
	clock := func() time.Time { return time.Now().Add(time.Duration(days) * 24 * time.Hour) }
	s.a.web.now, s.b.web.now = clock, clock
}

// stands is how each invitation listed at a server stands, by its channel's
// name, with the days it lasts; whole with those decided or run out.
func stands(answer map[string]any) map[string]string {
	found := map[string]string{}
	for _, one := range answer["invites"].([]any) {
		one := one.(map[string]any)
		invite, lasts := one["invite"].(map[string]any), ""
		if ends, said := invite["date_expire"].(float64); said {
			lasts = " " + (time.Duration(ends-invite["date_created"].(float64)) * time.Second).String()
		}
		found[one["channel"].(map[string]any)["name"].(string)] = one["status"].(string) + lasts
	}
	return found
}

func (s *sharing) create(name string) string {
	s.t.Helper()
	return s.onA("conversations.create", map[string]string{"name": name})["channel"].(map[string]any)["id"].(string)
}

const (
	fortnight  = " 336h0m0s"
	allInvites = "conversations.listConnectInvites"
	takes      = "conversations.acceptSharedInvite"
)

var whole = map[string]string{"include_decided": "true"}

// An invitation lasts 14 days, sent by email or by name, one sent before that
// was so too; taken in time, it stays taken.
func TestInvitationLastsFourteenDays(t *testing.T) {
	s := newSharing(t, "taken")
	link := s.invite("mo@b.test")
	if got := stands(s.onA(allInvites, nil))["taken"]; got != "sent"+fortnight {
		t.Fatalf("as it is sent: %q", got)
	}
	s.at(13)
	s.onB(takes, map[string]string{"link": link})
	s.at(20)
	s.onB(takes, map[string]string{"link": link})

	s.at(0)
	s.channel = s.create("late")
	link = s.invite("mo@b.test")
	mo := ""
	for _, one := range s.onA("users.list", map[string]string{"include_external": "true"})["members"].([]any) {
		if person := one.(map[string]any); person["is_external"] == true {
			mo = person["id"].(string)
		}
	}
	named := s.onA("conversations.inviteShared", map[string]string{"channel": s.create("named"), "user_ids": mo})["invite_id"].(string)
	eventually(t, "it is on B", func() bool { return stands(s.onB(allInvites, nil))["named"] == "sent"+fortnight })
	s.at(15)
	for how, args := range map[string]map[string]string{"by email": {"link": link}, "by name": {"invite_id": named}} {
		if got := s.refusedOnB(takes, args); got != "invite_expired" {
			t.Fatalf("%s, after 15 days: %v", how, got)
		}
	}
	// It waits on nobody any more, on either server; asked for all, it says so.
	for at, call := range map[string]func(string, map[string]string) map[string]any{"A": s.onA, "B": s.onB} {
		if got := stands(call(allInvites, nil)); got["named"] != "" || got["late"] != "" {
			t.Fatalf("on %s, still waiting: %v", at, got)
		}
		if got := stands(call(allInvites, whole))["named"]; got != "expired"+fortnight {
			t.Fatalf("on %s: %q", at, got)
		}
	}
}

// Where administrators look first, the 14 days run from when they approve.
func TestInvitationLastsFromItsApproval(t *testing.T) {
	s := newStrict(t)
	s.set("", `"slack_connect_invite_requests":true`)
	channel := s.wide("asked")
	sent := map[string]string{"channel": channel, "emails": "mo@b.test"}
	first, second := ok(t, s.asMo(strictInvite, sent), "ask")["invite_id"].(string), ok(t, s.asMo(strictInvite, sent), "ask again")["invite_id"].(string)
	s.at(10)
	// A session of A's may have ended: it asks for no more than its calls do.
	urls := map[string]string{}
	for _, id := range []string{first, second} {
		s.onA("conversations.requestSharedInvite.approve", map[string]string{"invite_id": id})
	}
	for _, one := range s.onA(allInvites, nil)["invites"].([]any) {
		invite := one.(map[string]any)["invite"].(map[string]any)
		if link, _ := invite["link"].(string); strings.Contains(link, "/connect/") {
			urls[invite["id"].(string)] = link
		}
	}
	s.at(20)
	s.onB(takes, map[string]string{"link": urls[first]})
	s.at(25)
	if got := s.refusedOnB(takes, map[string]string{"link": urls[second]}); got != "invite_expired" {
		t.Fatalf("15 days after its approval: %v", got)
	}
}

// An invitation that was taken is one that was, though the two organizations
// are connected no more; one nobody took is off.
func TestTakenInvitationOutlivesItsSharing(t *testing.T) {
	s := newSharing(t, "taken")
	s.share()
	s.channel = s.create("waiting")
	mo := ""
	for _, one := range s.onA("users.list", map[string]string{"include_external": "true"})["members"].([]any) {
		if person := one.(map[string]any); person["is_external"] == true {
			mo = person["id"].(string)
		}
	}
	s.onA("conversations.inviteShared", map[string]string{"channel": s.channel, "user_ids": mo})
	team := s.onA("team.externalTeams.list", nil)["organizations"].([]any)[0].(map[string]any)["team_id"].(string)
	s.onA("team.externalTeams.disconnect", map[string]string{"target_team": team})
	if got := stands(s.onA(allInvites, whole)); got["taken"] != "approved" || got["waiting"] != "revoked" {
		t.Fatalf("on A: %v", got)
	}
	eventually(t, "B is told", func() bool {
		return s.refusedOnB("chat.postMessage", map[string]string{"channel": s.channelTaken(), "text": "x"}) != nil
	})
	if got := stands(s.onB(allInvites, whole)); got["taken"] != "approved" {
		t.Fatalf("on B: %v", got)
	}
}

// channelTaken is the channel shared first.
func (s *sharing) channelTaken() string {
	for _, one := range s.onB("users.conversations", map[string]string{"types": "public_channel,private_channel"})["channels"].([]any) {
		if channel := one.(map[string]any); channel["name"] == "taken" {
			return channel["id"].(string)
		}
	}
	return ""
}
