package messenger

import "testing"

// What the people of the channel a canvas is of may do with it is said as of
// any channel's it is given to, for those of another server in the channel
// too: read it, comment on it, write it, or no longer open it. Its owner writes
// it whatever is said.
func TestAChannelsCanvasTakesItsLevel(t *testing.T) {
	atA, atB, channel := sharedPair(t)
	const admin, member = "admin00000000001", "member0000000002"
	onA := func(method string, args map[string]string) map[string]any {
		return callAt(t, atA, admin, "ada@a.test", method, args)
	}
	made := ok(t, onA("conversations.canvases.create", map[string]string{"channel_id": channel,
		"document_content": `{"type":"markdown","markdown":"# Synthetic plan"}`}), "create")["canvas_id"].(string)
	// The other server learns of it as it reads the channel's tabs.
	ok(t, callAt(t, atB, member, "mo@b.test", "conversations.tabs.list", map[string]string{"channel": channel}), "tabs on B")
	writing := `[{"operation":"insert_at_end","document_content":{"type":"markdown","markdown":"more"}}]`
	// What each answers for the people there: read, comment, write.
	there := func() [3]string {
		said := [3]string{}
		for at, one := range []struct {
			method string
			args   map[string]string
		}{
			{"canvases.getContent", map[string]string{"canvas_id": made}},
			{"files.comments.add", map[string]string{"file": made, "text": "a word"}},
			{"canvases.edit", map[string]string{"canvas_id": made, "changes": writing}},
		} {
			answer := callAt(t, atB, member, "mo@b.test", one.method, one.args)
			if said[at] = "ok"; answer["ok"] != true {
				said[at], _ = answer["error"].(string)
			}
		}
		return said
	}
	level := func(level string) {
		t.Helper()
		if level == "" {
			ok(t, onA("canvases.access.delete", map[string]string{"canvas_id": made, "channel_ids": channel}), "taken away")
			return
		}
		ok(t, onA("canvases.access.set", map[string]string{"canvas_id": made, "access_level": level, "channel_ids": channel}), level)
	}
	want := func(when string, want [3]string) {
		t.Helper()
		if got := there(); got != want {
			t.Errorf("%s, read, comment and write are %q, not %q", when, got, want)
		}
		ok(t, onA("canvases.edit", map[string]string{"canvas_id": made, "changes": writing}), "its owner writes, "+when)
	}
	const no = "restricted_action"
	want("with nothing said", [3]string{"ok", "ok", "ok"})
	level("read")
	want("only read", [3]string{"ok", no, no})
	level("comment")
	want("commented on", [3]string{"ok", "ok", no})
	level("write")
	want("written", [3]string{"ok", "ok", "ok"})
	level("")
	want("taken away", [3]string{"canvas_not_found", "file_not_found", "canvas_not_found"})
}
