package messenger

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// heldBack holds a server's word of one kind on its way to another until it is let go.
type heldBack struct {
	http.RoundTripper
	op    string
	until chan struct{}
}

func (one heldBack) RoundTrip(request *http.Request) (*http.Response, error) {
	if strings.HasSuffix(request.URL.Path, "/"+one.op) {
		<-one.until
	}
	return one.RoundTripper.RoundTrip(request)
}

// Two servers one of which cut the other off are connected again by an invitation
// taken while the word of that is still on its way: it doesn't end what was made
// after it, and what either says from then on reaches the other.
func TestConnectedAgainBeforeTheCutIsHeard(t *testing.T) {
	for name, taking := range map[string]func(*sharing) string{
		"by the one cut off": func(s *sharing) string {
			channel := s.onA("conversations.create", map[string]string{"name": "anew"})["channel"].(map[string]any)["id"].(string)
			link := s.onA("conversations.inviteShared", map[string]string{"channel": channel, "emails": "mo@b.test", "external_limited": "false"})["url"].(string)
			s.onB("conversations.acceptSharedInvite", map[string]string{"link": link})
			return channel
		},
		"by the one that cut": func(s *sharing) string {
			channel := s.onB("conversations.create", map[string]string{"name": "anew"})["channel"].(map[string]any)["id"].(string)
			link := s.onB("conversations.inviteShared", map[string]string{"channel": channel, "emails": "ada@a.test", "external_limited": "false"})["url"].(string)
			s.onA("conversations.acceptSharedInvite", map[string]string{"link": link})
			return channel
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSharing(t, "cut")
			held := heldBack{RoundTripper: s.a.web.appClient.Transport, op: "team.disconnected", until: make(chan struct{})}
			client := *s.a.web.appClient
			client.Transport = held
			s.a.web.appClient, s.a.web.tailnetClient = &client, &client
			s.share()
			hello := s.post("Synthetic hello")
			eventually(t, "it is on B", func() bool { return s.found(true, hello) != nil })
			team := s.onA("team.externalTeams.list", nil)["organizations"].([]any)[0].(map[string]any)["team_id"].(string)
			s.onA("team.externalTeams.disconnect", map[string]string{"target_team": team})
			// Its word comes a second later, whatever was done meanwhile.
			time.AfterFunc(time.Second, func() { close(held.until) })
			s.channel = taking(s)
			eventually(t, "the cut is heard", func() bool { return s.waiting() == 0 })
			said := s.post("Synthetic after")
			eventually(t, "what A says is on B", func() bool { return s.found(true, said) != nil })
			back := s.onB("chat.postMessage", map[string]string{"channel": s.channel, "text": "Synthetic back"})["ts"].(string)
			eventually(t, "what B says is on A", func() bool { return s.found(false, back) != nil })
		})
	}
}
