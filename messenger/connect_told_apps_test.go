package messenger

import (
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"
)

// proxied is a server by its own address, as a handler of the test's.
func proxied(t *testing.T, at string) *httputil.ReverseProxy {
	t.Helper()
	target, err := url.Parse(strings.TrimSuffix(at, "/messenger"))
	if err != nil {
		t.Fatal(err)
	}
	return &httputil.ReverseProxy{Rewrite: func(request *httputil.ProxyRequest) { request.SetURL(target) }}
}

// An invitation to direct messages taken is told as one to a channel is, but
// only to an app that acts for one of the two: who writes to whom is theirs.
func TestDirectInvitationToldToItsOwnAlone(t *testing.T) {
	s := newSharing(t, "public")
	const kind = "shared_channel_invite_accepted"
	theirs := listeningFor(t, proxied(t, s.atA), lineMember, nil, nil, []string{"im:read"}, []string{kind})
	bot := listeningFor(t, proxied(t, s.atA), lineAdmin, []string{"im:read"}, []string{kind}, nil, nil)
	link := ok(t, callAt(t, s.atA, lineMember, "mo@a.test", "conversations.inviteSharedDM", map[string]string{"email": "mo@b.test"}), "invite")["url"].(string)
	made := s.onB(takes, map[string]string{"link": link})["channel_id"]
	told := theirs.heard(t, kind)
	channel, invite := told["channel"].(map[string]any), told["invite"].(map[string]any)
	if channel["is_im"] != true || channel["id"] != made || invite["recipient_email"] != "mo@b.test" || told["approval_required"] != false || told["accepting_user"] == nil {
		t.Fatalf("told: %v", told)
	}
	// Taken again it is the same, told no more; one to a channel is told the bot too.
	s.onB(takes, map[string]string{"link": link})
	s.share()
	if told := bot.heard(t, kind); told["channel"].(map[string]any)["is_im"] != false {
		t.Fatalf("a bot of the workspace's was told of another's: %v", told)
	}
}

// A private channel shared with another organization is heard of by who may read
// private channels, not by who reads public ones alone.
func TestPrivateSharingHeardByItsScope(t *testing.T) {
	s := newSharing(t, "public")
	private := listeningFor(t, proxied(t, s.atA), lineAdmin, []string{"groups:read"}, []string{"channel_shared"}, nil, nil)
	public := listeningFor(t, proxied(t, s.atA), lineAdmin, []string{"channels:read"}, []string{"channel_shared"}, nil, nil)
	open := s.channel
	s.channel = s.onA("conversations.create", map[string]string{"name": "private", "is_private": "true"})["channel"].(map[string]any)["id"].(string)
	for _, one := range s.onA("users.list", nil)["members"].([]any) {
		if person := one.(map[string]any); person["is_bot"] == true && person["is_workflow_bot"] != true {
			_ = callAt(t, s.atA, lineAdmin, "ada@a.test", "conversations.invite", map[string]string{"channel": s.channel, "users": person["id"].(string)})
		}
	}
	shut := s.channel
	s.share()
	s.channel = open
	s.share()
	if got := private.heard(t, "channel_shared")["channel"]; got != shut {
		t.Fatalf("groups:read was told of %v, not %s", got, shut)
	}
	if got := public.heard(t, "channel_shared")["channel"]; got != open {
		t.Fatalf("channels:read was told of %v, not %s", got, open)
	}
}
