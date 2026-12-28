package messenger

import (
	"context"
	"testing"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
)

// A bot that isn't in a copy of a channel and may write in it all the same — an app let
// into public ones, a workflow — comes into it on no server: what it writes, changes and
// deletes is on both, and neither lists it. The server keeping the channel takes that of
// a bot alone, and none where it lets nobody more in.
func TestBotWritesInACopyFromOutside(t *testing.T) {
	s, ctx := newSharing(t, "open"), context.Background()
	s.share()
	asAda := func(method string, args map[string]string) map[string]any {
		t.Helper()
		return ok(t, callAt(t, s.atB, lineAdmin, "ada@a.test", method, args), method)
	}
	app := asAda("apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Poller"},"features":{"bot_user":{"display_name":"poller"}},
		"oauth_config":{"scopes":{"bot":["chat:write","chat:write.public"]}}}`})["app_id"].(string)
	token := asAda("apps.install", map[string]string{"app_id": app})["bot_token"].(string)
	bot := func(method string, args map[string]any) map[string]any {
		t.Helper()
		return asToken(t, s.b.web.inside, token, method, args)
	}
	members := func(service *Service, channel string) []string {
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
	before := len(members(s.a, s.channel))
	alone := func(when string) {
		t.Helper()
		if there, here := members(s.a, s.channel), members(s.b, s.channel); len(there) != before || len(here) != before {
			t.Fatalf("%s: %d were in it, now %v where it is kept, %v in the copy", when, before, there, here)
		}
	}
	text := func(onB bool, ts string) any { return s.found(onB, ts)["text"] }

	ts := ok(t, bot("chat.postMessage", map[string]any{"channel": s.channel, "text": "from outside"}), "posted")["ts"].(string)
	if text(false, ts) != "from outside" || text(true, ts) != "from outside" {
		t.Fatalf("it is %v there, %v here", text(false, ts), text(true, ts))
	}
	alone("it wrote")
	ok(t, bot("chat.update", map[string]any{"channel": s.channel, "ts": ts, "text": "changed"}), "changed")
	ok(t, bot("chat.postMessage", map[string]any{"channel": s.channel, "text": "a reply", "thread_ts": ts}), "answered")
	if len(s.replies(false, ts)) != 2 || text(false, ts) != "changed" {
		t.Fatalf("there: %v, %v", text(false, ts), s.replies(false, ts))
	}
	gone := ok(t, bot("chat.postMessage", map[string]any{"channel": s.channel, "text": "to go"}), "posted")["ts"].(string)
	ok(t, bot("chat.delete", map[string]any{"channel": s.channel, "ts": gone}), "deleted")
	if s.found(false, gone) != nil {
		t.Fatal("what it deleted is there still")
	}
	alone("it changed, answered and deleted")

	// Someone who isn't a bot says they are outside: they are to come in first.
	copied, err := s.b.Data().ConversationPK(ctx, s.channel)
	if err != nil {
		t.Fatal(err)
	}
	keeper, err := s.b.Data().HostOf(ctx, copied)
	if err != nil {
		t.Fatal(err)
	}
	host, err := s.b.Data().RemoteServerByID(ctx, keeper)
	if err != nil {
		t.Fatal(err)
	}
	refusal := (*slackapi.Error)(nil)
	if _, err := s.b.web.askHost(ctx, s.b.Data(), host, "message.post", map[string]any{"channel": s.channel, "text": "x", "outside": true,
		"user": map[string]any{"id": "U0NOBODY00000", "name": "Nobody"}}); !asRefusal(err, &refusal) || refusal.Code != "not_in_channel" {
		t.Fatalf("someone writes from outside: %v", err)
	}
	alone("someone asked")

	// Where nobody more is let in, a bot isn't either.
	held := s.onA("conversations.create", map[string]string{"name": "held"})["channel"].(map[string]any)["id"].(string)
	link := s.onA("conversations.inviteShared", map[string]string{"channel": held, "emails": "mo@b.test", "external_limited": "true"})["url"].(string)
	s.onB("conversations.acceptSharedInvite", map[string]string{"link": link})
	if got := bot("chat.postMessage", map[string]any{"channel": held, "text": "x"}); got["error"] != "restricted_action" || len(members(s.a, held)) != 2 {
		t.Fatalf("where nobody more is let in: %v, %v", got, members(s.a, held))
	}
}
