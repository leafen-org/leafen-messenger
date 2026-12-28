package messenger

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// askedOthers counts what a server asks others, by what it is.
type askedOthers struct {
	http.RoundTripper
	mu    sync.Mutex
	count map[string]int
}

func (a *askedOthers) RoundTrip(request *http.Request) (*http.Response, error) {
	a.mu.Lock()
	a.count[request.URL.Path[strings.LastIndex(request.URL.Path, "/")+1:]]++
	a.mu.Unlock()
	return a.RoundTripper.RoundTrip(request)
}

func (a *askedOthers) of(op string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.count[op]
}

// Whom the server keeping a channel never let in, and a copy of before kept in it all
// the same, is in the copy no more once the two have said whom they have, and the log
// says why; whom it lets in is in it on both. It is asked once of them all.
func TestWhoWasNeverLetInGoesFromTheCopy(t *testing.T) {
	s, ctx := newSharing(t, "open"), context.Background()
	const many = 150
	s.share()
	held := s.onA("conversations.create", map[string]string{"name": "held", "is_private": "true"})["channel"].(map[string]any)["id"].(string)
	link := s.onA("conversations.inviteShared", map[string]string{"channel": held, "emails": "mo@b.test", "external_limited": "true"})["url"].(string)
	s.onB("conversations.acceptSharedInvite", map[string]string{"link": link})
	mo := s.onB("auth.test", nil)["user_id"].(string)
	inIt := func(service *Service, channel string) []string {
		pk, err := service.Data().ConversationPK(ctx, channel)
		if err != nil {
			t.Fatal(err)
		}
		in, err := service.Data().MemberIDs(ctx, pk)
		if err != nil {
			t.Fatal(err)
		}
		return in
	}

	// A copy of before let them in, and told nobody.
	team := s.onB("team.info", nil)["team"].(map[string]any)["id"].(string)
	people, tess := []string{}, ok(t, callAt(t, s.atB, lineThird, "tess@b.test", "auth.test", nil), "auth.test")["user_id"].(string)
	letIn := func(channel string) {
		pk, err := s.b.Data().ConversationPK(ctx, channel)
		if err == nil {
			err = s.b.Data().Write(ctx, func(writer *store.Writer) error {
				for _, id := range append(people, tess) {
					user, err := writer.UserNumber(id)
					if err == nil {
						err = writer.JoinInvited(pk, user, s.b.web.now())
					}
					if err != nil {
						return err
					}
				}
				return nil
			})
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := s.b.Data().Write(ctx, func(writer *store.Writer) error {
		people = people[:0]
		for i := range many {
			user, err := writer.Person(fmt.Sprintf("many%011d", i), s.b.web.now())
			if err == nil {
				err = writer.JoinWorkspace(team, user.PK, "member", s.b.web.now())
			}
			if err != nil {
				return err
			}
			people = append(people, user.ID)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	letIn(held)
	letIn(s.channel)
	reads := func(channel string) bool {
		return callAt(t, s.atB, lineThird, "tess@b.test", "conversations.history", map[string]string{"channel": channel})["ok"] == true
	}
	if !reads(held) {
		t.Fatal("they don't read it to begin with")
	}

	// While the server keeping it is not heard, nobody goes.
	count := &askedOthers{RoundTripper: s.b.web.appClient.Transport, count: map[string]int{}}
	s.b.web.appClient.Transport = count
	s.b.web.federation.membersAsk(ctx, s.b.Data())
	eventually(t, "whom it never let in is in the copy no more", func() bool { return len(inIt(s.b, held)) == 2 && !reads(held) })
	eventually(t, "whom it lets in is in it on both", func() bool { return len(inIt(s.a, s.channel)) == many+3 && len(inIt(s.b, s.channel)) == many+3 })
	if in := inIt(s.b, held); !slices.Contains(in, mo) || len(inIt(s.a, held)) != 2 || !reads(s.channel) {
		t.Fatalf("who took an invitation is out: %v", in)
	}
	if asks := count.of(membersMissed); asks != 2 || count.of(store.MemberJoined) != 0 {
		t.Fatalf("asked %d times of two channels: %v", asks, count.count)
	}
	entries := ok(t, callAt(t, s.atB, lineAdmin, "ada@a.test", "admin.logs.list", map[string]string{"limit": "100"}), "logs")["entries"].([]any)
	if !slices.ContainsFunc(entries, func(one any) bool {
		entry := one.(map[string]any)
		return entry["action"] == "user_channel_leave" && entry["details"].(map[string]any)["not_let_in_by_host"] == true && entry["details"].(map[string]any)["alone"] == false
	}) {
		t.Fatalf("the log doesn't say why: %v", entries[0])
	}

	// Asked again, there is nobody to ask of.
	before := count.of("members.asked")
	s.b.web.federation.membersAsk(ctx, s.b.Data())
	eventually(t, "asked again", func() bool { return count.of("members.asked") > before && s.waiting() == 0 })
	if asks := count.of(membersMissed); asks != 2 {
		t.Fatalf("asked again: %d", asks)
	}

	// Of one it is connected with no more, who is in the copy stays.
	letIn(held)
	theirs := s.onA("team.externalTeams.list", nil)["organizations"].([]any)[0].(map[string]any)["team_id"].(string)
	s.onA("team.externalTeams.disconnect", map[string]string{"target_team": theirs})
	eventually(t, "it is cut", func() bool {
		return s.onB("conversations.info", map[string]string{"channel": held})["channel"].(map[string]any)["is_archived"] == true
	})
	s.b.web.federation.membersAsk(ctx, s.b.Data())
	eventually(t, "it is asked", func() bool { return count.of("members.asked") > before+1 })
	if in := inIt(s.b, held); len(in) != many+3 {
		t.Fatalf("out of a copy that ended: %d", len(in))
	}
}

// Whom the server keeping a channel took out of it, or who went by themselves, and a
// copy put back from a backup of before has in it again, goes from the copy, though more
// people may be brought into the channel: the server is asked of them, and lets nobody
// back in by it. Brought in anew they are in it on both.
func TestWhoWentOutIsNotBackByACopyOfBefore(t *testing.T) {
	s, ctx := newSharing(t, "open"), context.Background()
	s.share()
	asTess := func(method string, args map[string]string) map[string]any {
		return callAt(t, s.atB, lineThird, "tess@b.test", method, args)
	}
	in := map[string]string{"channel": s.channel}
	tess := ok(t, asTess("auth.test", nil), "auth.test")["user_id"].(string)
	inIt := func(service *Service) int {
		pk, err := service.Data().ConversationPK(ctx, s.channel)
		if err != nil {
			t.Fatal(err)
		}
		here, err := service.Data().MemberIDs(ctx, pk)
		if err != nil {
			t.Fatal(err)
		}
		return len(here)
	}
	both := func(what string, many int) {
		t.Helper()
		eventually(t, what, func() bool { return inIt(s.a) == many && inIt(s.b) == many })
	}
	invite := func() { s.onB("conversations.invite", map[string]string{"channel": s.channel, "users": tess}) }
	from := inIt(s.a)
	for how, goes := range map[string]func(){
		"taken out there": func() {
			for _, id := range s.onA("conversations.members", in)["members"].([]any) {
				if one := s.onA("users.info", map[string]string{"user": id.(string)})["user"].(map[string]any); one["real_name"] == "Tess Third" {
					s.onA("conversations.kick", map[string]string{"channel": s.channel, "user": id.(string)})
				}
			}
		},
		"gone by themselves": func() { ok(t, asTess("conversations.leave", in), "leave") },
	} {
		invite()
		both(how+": in it", from+1)
		goes()
		both(how, from)
		// The copy has them in it as before.
		pk, err := s.b.Data().ConversationPK(ctx, s.channel)
		if err == nil {
			err = s.b.Data().Write(ctx, func(writer *store.Writer) error {
				user, err := writer.UserNumber(tess)
				if err != nil {
					return err
				}
				return writer.JoinInvited(pk, user, s.b.web.now())
			})
		}
		if err != nil {
			t.Fatal(err)
		}
		s.b.web.federation.membersAsk(ctx, s.b.Data())
		eventually(t, how+": the copy has them no more", func() bool { return inIt(s.b) == from })
		if there := inIt(s.a); there != from {
			t.Fatalf("%s: back in it there: %d, not %d", how, there, from)
		}
	}
	invite()
	both("brought in anew", from+1)
}
