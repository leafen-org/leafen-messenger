package messenger

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// uploadFor has whoever calls upload a file, put nowhere yet, and answers its ID.
func uploadFor(t *testing.T, routes http.Handler, name string, by func(method string, args map[string]string) map[string]any) string {
	t.Helper()
	got := ok(t, by("files.getUploadURLExternal", map[string]string{"filename": name, "length": strconv.Itoa(len(name))}), "upload url")
	if status, _, said := raw(t, routes, http.MethodPost, got["upload_url"].(string), name); status != http.StatusOK {
		t.Fatalf("the bytes: %d %s", status, said)
	}
	return got["file_id"].(string)
}

// TestAuditLogHasEveryFilePutOnAMessage puts files on messages every way there
// is — several at once, in a thread, in a direct message, on a message there was,
// with one forwarded, later, by an app — and has the log say of each that it was
// uploaded, and where it was shared. One put nowhere is uploaded alone.
func TestAuditLogHasEveryFilePutOnAMessage(t *testing.T) {
	routes, service, ids := listServer(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	plans := channelOf(t, routes, admin, "plans")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	direct := ok(t, call(t, routes, member, "conversations.open", map[string]string{"users": ids[admin]}), "open")["channel"].(map[string]any)["id"].(string)
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Synthetic Filer"},"features":{"bot_user":{"display_name":"filer"}},` +
		`"oauth_config":{"scopes":{"bot":["files:write","channels:join"]}}}`}), "an app")["app_id"].(string)
	bot := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	asBot := func(method string, args map[string]string) map[string]any {
		given := map[string]any{}
		for name, value := range args {
			given[name] = value
		}
		return asToken(t, routes, bot, method, given)
	}
	mine := func(method string, args map[string]string) map[string]any {
		return call(t, routes, member, method, args)
	}
	seen := map[string]bool{}
	// left are the records of files new since it was asked last: "what was done, to which file, where", the oldest first.
	left := func() []string {
		said := []string{}
		for _, one := range slices.Backward(ok(t, call(t, routes, admin, "admin.logs.list", map[string]string{"limit": "500", "kinds": "file"}), "the log")["entries"].([]any)) {
			entry := one.(map[string]any)
			if seen[entry["id"].(string)] {
				continue
			}
			seen[entry["id"].(string)] = true
			line := strings.TrimPrefix(entry["action"].(string), "file_") + " " + entry["entity"].(map[string]any)["file"].(map[string]any)["name"].(string)
			if channel, put := entry["details"].(map[string]any)["channel"].(map[string]any); put {
				line += " " + channel["id"].(string)
			}
			said = append(said, line)
		}
		return said
	}
	put := func(by func(string, map[string]string) map[string]any, args map[string]string, names ...string) {
		t.Helper()
		files := []string{}
		for _, name := range names {
			files = append(files, `{"id":"`+uploadFor(t, routes, name, by)+`","title":"`+name+`"}`)
		}
		args["files"] = "[" + strings.Join(files, ",") + "]"
		ok(t, by("files.completeUploadExternal", args), "complete")
	}
	leaves := func(what string, want ...string) {
		t.Helper()
		if got := left(); !slices.Equal(got, want) {
			t.Errorf("%s left %q, not %q", what, got, want)
		}
	}
	said := ok(t, mine("chat.postMessage", map[string]string{"channel": plans, "text": "SYNTHETIC WORDS"}), "post")["ts"].(string)
	put(mine, map[string]string{"channel_id": plans}, "one.txt", "two.txt")
	leaves("two at once", "uploaded one.txt", "uploaded two.txt", "shared one.txt "+plans, "shared two.txt "+plans)
	put(mine, map[string]string{"channel_id": plans, "thread_ts": said}, "thread.txt")
	leaves("in a thread", "uploaded thread.txt", "shared thread.txt "+plans)
	put(mine, map[string]string{"channel_id": direct}, "direct.txt")
	leaves("in a direct message", "uploaded direct.txt", "shared direct.txt "+direct)
	put(mine, map[string]string{}, "alone.txt")
	leaves("put nowhere", "uploaded alone.txt")
	ok(t, mine("chat.update", map[string]string{"channel": plans, "ts": said, "text": "SYNTHETIC WORDS", "file_ids": uploadFor(t, routes, "after.txt", mine)}), "update")
	leaves("on a message there was", "uploaded after.txt", "shared after.txt "+plans)
	ok(t, mine("chat.postMessage", map[string]string{"channel": direct, "text": "look", "forwards": `[{"channel_id":"` + plans + `","ts":"` + said + `"}]`,
		"files": `[{"id":"` + uploadFor(t, routes, "along.txt", mine) + `"}]`}), "forward")
	leaves("with one forwarded", "uploaded along.txt", "shared along.txt "+direct, "shared after.txt "+direct)
	later := ok(t, mine("chat.scheduleMessage", map[string]string{"channel": plans, "text": "later", "post_at": atSoon(),
		"files": `[{"id":"` + uploadFor(t, routes, "later.txt", mine) + `"}]`}), "schedule")["scheduled_message_id"].(string)
	leaves("for later", "uploaded later.txt")
	ok(t, mine("chat.sendScheduledMessage", map[string]string{"channel": plans, "scheduled_message_id": later}), "send")
	leaves("as it went", "shared later.txt "+plans)
	ok(t, asBot("conversations.join", map[string]string{"channel": plans}), "join")
	put(asBot, map[string]string{"channel_id": plans}, "bot.txt")
	leaves("by an app", "uploaded bot.txt", "shared bot.txt "+plans)
}

// TestAuditLogHasFilesFromAnotherServer has someone of another organization put a
// file in a channel shared with theirs: the log of the server that keeps the
// channel says both, as of one of its own.
func TestAuditLogHasFilesFromAnotherServer(t *testing.T) {
	s := newSharing(t, "plans")
	s.share()
	s.fileAt(s.atB, lineMember, "mo@b.test", s.channel, "theirs.txt")
	eventually(t, "both records", func() bool {
		found := []string{}
		for _, one := range slices.Backward(ok(t, callAt(t, s.atA, lineAdmin, "ada@a.test", "admin.logs.list", map[string]string{"kinds": "file"}), "the log")["entries"].([]any)) {
			found = append(found, one.(map[string]any)["action"].(string))
		}
		return slices.Equal(found, []string{"file_uploaded", "file_shared"})
	})
}
