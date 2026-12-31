package messenger

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// answered does something once a server's asking of one kind is answered, before
// whoever asked hears the answer.
type answered struct {
	http.RoundTripper
	op   string
	then func()
}

func (one answered) RoundTrip(request *http.Request) (*http.Response, error) {
	answer, err := one.RoundTripper.RoundTrip(request)
	if err == nil && strings.HasSuffix(request.URL.Path, "/"+one.op) {
		one.then()
	}
	return answer, err
}

// onceAnswered has a server do something the first time an asking of its is answered.
func onceAnswered(service *Service, op string, then func()) {
	client := *service.web.appClient
	client.Transport = answered{client.Transport, op, sync.OnceFunc(then)}
	service.web.appClient, service.web.tailnetClient = &client, &client
}

// direct is a direct message between A's administrator and B's member, kept by A
// and there on B.
func (s *sharing) direct() (dm, moOnA string) {
	s.t.Helper()
	s.share()
	reply := s.onB("chat.postMessage", map[string]string{"channel": s.channel, "text": "Synthetic hello"})["ts"].(string)
	eventually(s.t, "B's member is known to A", func() bool {
		if there := s.found(false, reply); there != nil {
			moOnA = there["user"].(string)
		}
		return moOnA != ""
	})
	dm = s.onA("conversations.open", map[string]string{"users": moOnA})["channel"].(map[string]any)["id"].(string)
	eventually(s.t, "it is on B", func() bool {
		return callAt(s.t, s.atB, lineMember, "mo@b.test", "conversations.info", map[string]string{"channel": dm})["ok"] == true
	})
	eventually(s.t, "all of it came", func() bool {
		left, err := s.b.Data().Filling(s.t.Context())
		return s.waiting() == 0 && err == nil && len(left) == 0
	})
	s.channel = dm
	return dm, moOnA
}

// A copy whose messages are asked for once more while a page of them is on its way
// has what was said since that page was read as well: its host tells nothing of what
// is said while it finds out where whoever is in it is at home, and has it filled
// after.
func TestCopyFilledAgainWhileItFills(t *testing.T) {
	s := newSharing(t, "filled-again")
	dm, _ := s.direct()
	ctx, a, b := t.Context(), s.a.Data(), s.b.Data()
	onA, err := a.ConversationPK(ctx, dm)
	if err != nil {
		t.Fatal(err)
	}
	onB, err := b.ConversationPK(ctx, dm)
	if err != nil {
		t.Fatal(err)
	}
	read, goesOn := make(chan struct{}), make(chan struct{})
	onceAnswered(s.b, "channel.history", func() {
		close(read)
		<-goesOn
	})
	if err := b.Write(ctx, func(writer *store.Writer) error { return writer.Fill(onB) }); err != nil {
		t.Fatal(err)
	}
	s.b.web.federation.fill(onB)
	<-read

	shared, err := a.SharedServers(ctx, onA)
	if err != nil || len(shared) != 1 {
		t.Fatalf("shared with %v: %v", shared, err)
	}
	server := shared[0].ID
	if err := a.Write(ctx, func(writer *store.Writer) error {
		return writer.WaitsToMeet(serverTarget+server, server, dm, 0, `{"channel":"`+dm+`"}`, s.a.web.now())
	}); err != nil {
		t.Fatal(err)
	}
	s.a.web.federation.forget()
	meanwhile := s.post("Synthetic meanwhile")
	if err := a.Write(ctx, func(writer *store.Writer) error { return writer.ForgetOutgoing(store.MeetTarget + server) }); err != nil {
		t.Fatal(err)
	}
	s.a.web.federation.forget()
	if err := s.a.web.tellOpenedAgain(ctx, a, onA, ""); err != nil {
		t.Fatal(err)
	}
	eventually(t, "B is told of it again", func() bool { return s.waiting() == 0 })
	close(goesOn)
	eventually(t, "what was said meanwhile is on B", func() bool { return s.found(true, meanwhile) != nil })
	eventually(t, "nothing more is to come", func() bool {
		left, err := b.Filling(ctx)
		return err == nil && len(left) == 0
	})
}

// What a server that gave way has is asked for once more in the same way.
func TestComingAskedForAgain(t *testing.T) {
	s := newSharing(t, "coming-again")
	dm, _ := s.direct()
	ctx, a := t.Context(), s.a.Data()
	pk, err := a.ConversationPK(ctx, dm)
	if err != nil {
		t.Fatal(err)
	}
	const server = "SOTHER"
	keep := func(does func(*store.Writer) error) {
		t.Helper()
		if err := a.Write(ctx, does); err != nil {
			t.Fatal(err)
		}
	}
	keep(func(writer *store.Writer) error { return writer.ComesFrom(pk, server) })
	was, _, still, err := a.Coming(ctx, pk, server)
	if err != nil || !still {
		t.Fatalf("to come: %v %v", still, err)
	}
	keep(func(writer *store.Writer) error { return writer.ComesFrom(pk, server) })
	keep(func(writer *store.Writer) error { return writer.CameTo(pk, server, was, 0, 0) })
	now, _, still, err := a.Coming(ctx, pk, server)
	if err != nil || !still {
		t.Fatalf("asked for again as the last page came, and not to come: %v %v", still, err)
	}
	keep(func(writer *store.Writer) error { return writer.CameTo(pk, server, now, 0, 0) })
	if _, _, still, err = a.Coming(ctx, pk, server); err != nil || still {
		t.Fatalf("still to come once it all did: %v %v", still, err)
	}
}

// Direct messages that ended go on as someone takes an invitation to them: while
// their server hears so, whoever invited them isn't told that it won't have them.
func TestTakingAnInvitationReachesWhoTakesIt(t *testing.T) {
	s := newSharing(t, "taking")
	dm, _ := s.direct()
	said := s.post("Synthetic before")
	eventually(t, "it is on B", func() bool { return s.found(true, said) != nil })
	team := s.onA("team.externalTeams.list", nil)["organizations"].([]any)[0].(map[string]any)["team_id"].(string)
	s.onA("team.externalTeams.disconnect", map[string]string{"target_team": team})
	eventually(t, "the cut is heard", func() bool { return s.waiting() == 0 })
	link := s.onA("conversations.inviteSharedDM", map[string]string{"email": "mo@b.test"})["url"].(string)
	// B hears the answer only once A has told all it had to tell.
	onceAnswered(s.b, "invite.accept", func() {
		eventually(t, "A has told all it had to", func() bool {
			meets, err := s.a.Data().OutgoingTargets(t.Context(), store.MeetTarget)
			return s.waiting() == 0 && err == nil && len(meets) == 0
		})
	})
	if got := s.onB("conversations.acceptSharedInvite", map[string]string{"link": link})["channel_id"]; got != dm {
		t.Fatalf("invited to %v, not %s", got, dm)
	}
	after := s.post("Synthetic after")
	eventually(t, "what A says is on B", func() bool { return s.found(true, after) != nil })
	ada := s.onA("auth.test", nil)["user_id"].(string)
	own := s.onA("conversations.open", map[string]string{"users": ada})["channel"].(map[string]any)["id"].(string)
	if told := s.onA("conversations.history", map[string]string{"channel": own})["messages"].([]any); len(told) != 0 {
		t.Fatalf("who invited them is told: %v", told)
	}
}
