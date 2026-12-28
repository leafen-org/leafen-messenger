package messenger

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// between is what is between some servers: which can't be reached now, and
// what each was sent.
type between struct {
	http.RoundTripper
	mu   sync.Mutex
	off  map[string]bool
	sent map[string]string
}

func (b *between) RoundTrip(request *http.Request) (*http.Response, error) {
	body := []byte{}
	if request.Body != nil {
		body, _ = io.ReadAll(request.Body)
		request.Body = io.NopCloser(bytes.NewReader(body))
	}
	b.mu.Lock()
	off := b.off[request.URL.Host]
	if !off {
		b.sent[request.URL.Host] += string(body)
	}
	b.mu.Unlock()
	if off {
		return nil, errors.New("off")
	}
	return b.RoundTripper.RoundTrip(request)
}

func (b *between) turn(at string, off bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.off[strings.TrimPrefix(strings.TrimSuffix(at, "/messenger"), "http://")] = off
}

func (b *between) sentTo(at string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.sent[strings.TrimPrefix(strings.TrimSuffix(at, "/messenger"), "http://")]
}

// Direct messages, a group and an invitation opened with people of a third server while
// the one they were met through is off go to their own servers once it is on and theirs
// is, with all that was said in them; none of it goes to the one between. Who opened
// them hears whom they haven't reached for an hour, and whom they won't reach at all. One
// whose opening was let go before goes on as something is said in it.
func TestOpenedWhileWhoIntroducesIsOff(t *testing.T) {
	ctx := context.Background()
	net := &between{off: map[string]bool{}, sent: map[string]string{}}
	services, at := []*Service{}, []string{}
	for range 3 {
		routes, service := serverWith(t)
		listen := httptest.NewServer(routes)
		t.Cleanup(listen.Close)
		client := newAppClient(func(netip.Addr) bool { return true })
		net.RoundTripper, client.Transport = client.Transport, net
		service.web.appClient, service.web.tailnetClient = client, client
		filesFor(service)
		response, err := http.Get(listen.URL + "/messenger/.well-known/leafen-messenger")
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		services, at = append(services, service), append(at, listen.URL+"/messenger")
		ok(t, callAt(t, at[len(at)-1], lineAdmin, "ada@a.test", "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")
		for _, who := range []string{lineAdmin, lineMember, lineThird} {
			ok(t, callAt(t, at[len(at)-1], who, who+"@x.test", "team.info", nil), "team.info")
		}
	}
	all, between, here, there := at, at[0], at[1], at[2]
	call := func(at, who, method string, args map[string]string) map[string]any {
		t.Helper()
		return ok(t, callAt(t, at, who, who+"@x.test", method, args), method)
	}
	channel := call(between, lineAdmin, "conversations.create", map[string]string{"name": "partners"})["channel"].(map[string]any)["id"].(string)
	for _, one := range []string{here, there} {
		link := call(between, lineAdmin, "conversations.inviteShared", map[string]string{"channel": channel, "emails": lineMember + "@x.test", "external_limited": "false"})["url"].(string)
		call(one, lineMember, "conversations.acceptSharedInvite", map[string]string{"link": link})
	}
	call(there, lineThird, "conversations.join", map[string]string{"channel": channel})
	texts := func(at, who, in string) []string {
		found := []string{}
		messages, _ := callAt(t, at, who, who+"@x.test", "conversations.history", map[string]string{"channel": in, "limit": "50"})["messages"].([]any)
		for _, one := range messages {
			found = append(found, one.(map[string]any)["text"].(string))
		}
		slices.Reverse(found)
		return found
	}
	// Someone as they are known here, met by what they said.
	met := func(at, who string) string {
		t.Helper()
		id := ""
		call(at, who, "chat.postMessage", map[string]string{"channel": channel, "text": "I am " + who + " of " + strconv.Itoa(slices.Index(all, at))})
		eventually(t, "someone met", func() bool {
			for _, one := range call(here, lineMember, "conversations.history", map[string]string{"channel": channel})["messages"].([]any) {
				if message := one.(map[string]any); message["text"] == "I am "+who+" of "+strconv.Itoa(slices.Index(all, at)) {
					id = message["user"].(string)
				}
			}
			return id != ""
		})
		return id
	}
	ada, cy, tess := met(between, lineAdmin), met(there, lineMember), met(there, lineThird)
	data, web := services[1].Data(), services[1].web
	hosts, err := data.TrustedServers(ctx)
	if err != nil || len(hosts) != 1 {
		t.Fatalf("known here to begin with: %v, %v", hosts, err)
	}
	host := hosts[0].ID
	open := func(users string, said ...string) string {
		t.Helper()
		id := call(here, lineMember, "conversations.open", map[string]string{"users": users})["channel"].(map[string]any)["id"].(string)
		for _, text := range said {
			call(here, lineMember, "chat.postMessage", map[string]string{"channel": id, "text": text})
		}
		return id
	}
	// The lines the opener is told, in their direct messages with themselves.
	own := call(here, lineMember, "auth.test", nil)["user_id"].(string)
	told := func(word string) int {
		count := 0
		for _, text := range texts(here, lineMember, open(own)) {
			if strings.Contains(text, word) {
				count++
			}
		}
		return count
	}

	net.turn(between, true)
	// Someone their own server has no more, as nobody here heard yet.
	gone := call(there, lineThird, "auth.test", nil)["user_id"].(string)
	call(there, lineAdmin, "admin.users.remove", map[string]string{"user_id": gone})
	nobody := open(tess, "anyone there")
	group, direct := open(ada+","+cy, "to all one", "to all two"), open(cy, "just us one")
	mine := call(here, lineMember, "conversations.create", map[string]string{"name": "mine"})["channel"].(map[string]any)["id"].(string)
	call(here, lineMember, "conversations.inviteShared", map[string]string{"channel": mine, "user_ids": cy})
	web.now = func() time.Time { return time.Now().Add(tellsLate + time.Minute) }
	for range 2 {
		if err := web.openingsLate(ctx, data, host); err != nil {
			t.Fatal(err)
		}
	}
	web.now = time.Now
	if got := told("hasn’t reached"); got != 3 {
		t.Fatalf("told %d times of three that waited an hour", got)
	}

	// The one between is on, and theirs off.
	net.turn(there, true)
	net.turn(between, false)
	web.federation.isThere(host)
	eventually(t, "they wait to be introduced", func() bool {
		waits, err := data.OutgoingTo(ctx, store.MeetTarget+host, 10)
		return err == nil && len(waits) == 4
	})
	call(here, lineMember, "chat.postMessage", map[string]string{"channel": direct, "text": "just us two"})
	net.turn(there, false)
	web.federation.isThere(host)
	eventually(t, "the group and what was said in it are on both", func() bool {
		want := []string{"to all one", "to all two"}
		return slices.Equal(texts(there, lineMember, group), want) && slices.Equal(texts(between, lineAdmin, group), want)
	})
	eventually(t, "the direct messages are at their own server", func() bool {
		return slices.Equal(texts(there, lineMember, direct), []string{"just us one", "just us two"})
	})
	eventually(t, "the invitation is", func() bool {
		return strings.Contains(net.sentTo(there), `"mine"`) && len(call(there, lineMember, "conversations.listConnectInvites", nil)["invites"].([]any)) == 1
	})
	call(there, lineMember, "chat.postMessage", map[string]string{"channel": direct, "text": "just us three"})
	eventually(t, "answered", func() bool { return len(texts(here, lineMember, direct)) == 3 })
	if strings.Contains(net.sentTo(between), "just us") {
		t.Fatal("the one between was sent what the two said")
	}

	eventually(t, "told whom it won't reach", func() bool { return told("didn’t reach") == 1 })
	call(here, lineMember, "chat.postMessage", map[string]string{"channel": nobody, "text": "still nobody"})
	time.Sleep(300 * time.Millisecond)
	if got := told("didn’t reach"); got != 1 {
		t.Fatalf("told %d times of the same", got)
	}
}

// A conversation whose opening was let go once, as before it waited, is told of anew as
// something is said in it.
func TestOpeningLetGoIsToldAnew(t *testing.T) {
	s, ctx := newSharing(t, "open"), context.Background()
	s.share()
	mo := ""
	s.onB("chat.postMessage", map[string]string{"channel": s.channel, "text": "hello from B"})
	eventually(t, "met", func() bool {
		for _, one := range s.onA("conversations.history", map[string]string{"channel": s.channel})["messages"].([]any) {
			if message := one.(map[string]any); message["text"] == "hello from B" {
				mo = message["user"].(string)
			}
		}
		return mo != ""
	})
	net := &between{RoundTripper: s.a.web.appClient.Transport, off: map[string]bool{}, sent: map[string]string{}}
	s.a.web.appClient.Transport = net
	net.turn(s.atB, true)
	direct := s.onA("conversations.open", map[string]string{"users": mo})["channel"].(map[string]any)["id"].(string)
	s.onA("chat.postMessage", map[string]string{"channel": direct, "text": "before"})
	kept, err := s.a.Data().OutgoingTargets(ctx, serverTarget)
	if err != nil || len(kept) != 1 {
		t.Fatalf("%v %v", kept, err)
	}
	if err := s.a.Data().Write(ctx, func(writer *store.Writer) error { return writer.ForgetOutgoing(kept[0]) }); err != nil {
		t.Fatal(err)
	}
	net.turn(s.atB, false)
	s.a.web.federation.isThere(strings.TrimPrefix(kept[0], serverTarget))
	s.onA("chat.postMessage", map[string]string{"channel": direct, "text": "after"})
	eventually(t, "it is there, with all said in it", func() bool {
		messages, _ := callAt(t, s.atB, lineMember, "mo@b.test", "conversations.history", map[string]string{"channel": direct})["messages"].([]any)
		return len(messages) == 2
	})
}
