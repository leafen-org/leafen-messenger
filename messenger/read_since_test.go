package messenger

import (
	"strings"
	"testing"
)

// TestAgentReadsWhatWasAnsweredSince: an agent that reads a conversation from a
// time on is told of the threads begun before it that were answered since — a
// correction stands there, in none of the messages —, and has the address of
// each message it reads.
func TestAgentReadsWhatWasAnsweredSince(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	channel := channelOf(t, routes, admin, "orders")
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": channel, "users": ids[member]}), "invite")
	say := func(text, thread string, more ...string) string {
		t.Helper()
		args := map[string]string{"channel": channel, "text": text, "thread_ts": thread}
		for _, name := range more {
			args[name] = "true"
		}
		return ok(t, call(t, routes, member, "chat.postMessage", args), text)["ts"].(string)
	}
	read := func(method string, args map[string]string) map[string]any {
		t.Helper()
		args["channel"], args["brief"] = channel, "true"
		return ok(t, call(t, routes, admin, method, args), method)
	}
	texts := func(answer map[string]any, name string) (said []string) {
		list, _ := answer[name].([]any)
		for _, one := range list {
			said = append(said, one.(map[string]any)["text"].(string))
		}
		return said
	}
	long := strings.Repeat("a", 2*mostOfThread)
	glue, sand, still := say("Glue, 2 tins", ""), say(long, ""), say("Nails", "")
	say("The small ones", still)
	since := say("Rope", "")
	three := say("3 tins, not 2", glue)
	say("White, too", glue)
	gone := say("Never mind", sand)
	ok(t, call(t, routes, member, "chat.delete", map[string]string{"channel": channel, "ts": gone}), "delete")
	say("Coarse", sand)
	brush := say("Brushes", "")
	say("Wide", brush)
	shown := say("And a bucket", glue, "reply_broadcast")

	// Without a time they are as they were.
	if all := read("conversations.history", map[string]string{}); all["threads_with_new_replies"] != nil {
		t.Fatalf("read whole: %v", all["threads_with_new_replies"])
	}
	new := read("conversations.history", map[string]string{"oldest": since})
	if got := texts(new, "messages"); strings.Join(got, "|") != "And a bucket|Brushes" {
		t.Fatalf("what was written since: %v", got)
	}
	if got := texts(new, "threads_with_new_replies"); len(got) != 2 || got[0] != strings.Repeat("a", mostOfThread)+"…" || got[1] != "Glue, 2 tins" {
		t.Fatalf("the threads answered since: %v", got)
	}
	thread := new["threads_with_new_replies"].([]any)[1].(map[string]any)
	if thread["ts"] != glue || thread["new_replies"] != 2.0 || thread["reply_count"] != 3.0 || thread["username"] == nil || thread["latest_reply"].(string) <= three || thread["latest_reply"].(string) >= shown {
		t.Fatalf("a thread answered since: %v", thread)
	}
	if one := new["threads_with_new_replies"].([]any)[0].(map[string]any); one["new_replies"] != 1.0 {
		t.Fatalf("a deleted reply is counted: %v", one)
	}
	// Until a time, what came after it is none of it.
	if got := read("conversations.history", map[string]string{"oldest": since, "latest": three, "inclusive": "true"}); len(texts(got, "threads_with_new_replies")) != 1 ||
		got["threads_with_new_replies"].([]any)[0].(map[string]any)["new_replies"] != 1.0 {
		t.Fatalf("until a time: %v", got)
	}
	// Said once, beside the first page.
	first := read("conversations.history", map[string]string{"oldest": since, "limit": "1"})
	next := read("conversations.history", map[string]string{"oldest": since, "limit": "1", "cursor": first["response_metadata"].(map[string]any)["next_cursor"].(string)})
	if len(texts(first, "threads_with_new_replies")) != 2 || next["threads_with_new_replies"] != nil || len(texts(next, "messages")) != 1 {
		t.Fatalf("by pages: %v, then %v", first, next)
	}
	replies := read("conversations.replies", map[string]string{"ts": glue, "oldest": since})
	if got := texts(replies, "messages"); strings.Join(got, "|") != "Glue, 2 tins|3 tins, not 2|White, too|And a bucket" {
		t.Fatalf("what was answered since: %v", got)
	}
	// Each where the Web API says it is: whole for one who reads from elsewhere (slackapi.Whole).
	for _, one := range append(append(new["messages"].([]any), new["threads_with_new_replies"].([]any)...), replies["messages"].([]any)...) {
		message := one.(map[string]any)
		link := ok(t, call(t, routes, admin, "chat.getPermalink", map[string]string{"channel": channel, "message_ts": message["ts"].(string)}), "link")["permalink"]
		if said, _ := message["permalink"].(string); "https://leafen.test"+said != link {
			t.Fatalf("the address of %v: %v, not %v", message["text"], message["permalink"], link)
		}
	}
	// A program that reads the conversation has them as the Web API gives them.
	plain := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": channel, "oldest": since}), "plain")
	if plain["threads_with_new_replies"] != nil || plain["messages"].([]any)[0].(map[string]any)["permalink"] != nil {
		t.Fatalf("as the Web API reads: %v", plain)
	}
}
