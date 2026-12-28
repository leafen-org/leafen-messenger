package messenger

import (
	"slices"
	"strings"
	"testing"
)

// A workflow's step does what whoever published it may do by hand, and no more:
// what a channel's rules, their kind of account or the workspace's rules keep
// from them stops the run there, and publishing says so beforehand.
func TestWorkflowStepsDoWhatTheirPublisherMay(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	off := map[string]any{"enabled": false}
	link := map[string]any{"type": "link"}
	canvas := ok(t, call(t, routes, member, "canvases.create", map[string]string{"title": "Plan"}), "canvas")["canvas_id"].(string)
	given := func(channel string) {
		ok(t, call(t, routes, member, "canvases.access.set", map[string]string{"canvas_id": canvas, "access_level": "read", "channel_ids": channel}), "given")
	}
	// The kinds of account last, as what they may do is the whole workspace's.
	for _, one := range []struct {
		name       string
		prefs      map[string]any
		permission string
		step       func(channel string) map[string]any
		held       string
	}{
		{name: "archive by the channel's rules", prefs: map[string]any{"can_archive": off}, held: heldInChannel,
			step: func(channel string) map[string]any {
				return step("do", "channel_archive", map[string]any{"channel": channel})
			}},
		{name: "topic by the channel's rules", prefs: map[string]any{"can_set_topic": off}, held: heldInChannel,
			step: func(channel string) map[string]any {
				return step("do", "channel_topic", map[string]any{"channel": channel, "topic": "By a workflow"})
			}},
		{name: "a tab by the channel's rules", prefs: map[string]any{"can_change_tabs": off}, held: heldInChannel,
			step: func(channel string) map[string]any {
				given(channel)
				return step("do", "canvas_tab", map[string]any{"channel": channel, "canvas": canvas})
			}},
		{name: "archive by the kind of account", permission: "archive_channel", held: heldHere,
			step: func(channel string) map[string]any {
				return step("do", "channel_archive", map[string]any{"channel": channel})
			}},
		{name: "a public channel by the kind of account", permission: "create_public_channel", held: heldHere,
			step: func(channel string) map[string]any {
				return step("do", "channel_create", map[string]any{"name": "made-by-a-workflow"})
			}},
	} {
		name := one.name
		channel := channelOf(t, routes, admin, "room-"+strings.ReplaceAll(strings.ReplaceAll(name, " ", "-"), "'", ""))
		ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": channel, "users": ids[member]}), "invite")
		theirs, published := workflowOf(t, routes, member, name, link, one.step(channel))
		if published["held_back"] != nil {
			t.Fatalf("%s: held back before any rule: %v", name, published)
		}
		if one.permission == "" {
			ok(t, call(t, routes, admin, "admin.conversations.setConversationPrefs", map[string]string{"channel_id": channel, "prefs": asJSON(t, one.prefs)}), "prefs")
		} else {
			ok(t, call(t, routes, admin, "admin.accountTypes.set", map[string]string{"permission": one.permission, "kinds": "owner,admin"}), "kinds")
		}
		held := ok(t, call(t, routes, member, "workflows.publish", map[string]string{"workflow_id": theirs}), "publish")["held_back"]
		list, _ := held.([]any)
		if len(list) != 1 || list[0].(map[string]any)["why"] != one.held || list[0].(map[string]any)["step"] != one.step(channel)["type"] {
			t.Fatalf("%s: publishing says where it stops: %v", name, held)
		}
		if managers := list[0].(map[string]any)["managers"].([]any); one.held == heldInChannel && !slices.Contains(managers, any(ids[admin])) {
			t.Fatalf("%s: and whom to ask: %v", name, held)
		}
		ran := func(id string) string {
			t.Helper()
			return runEnds(t, channel, id, func(method string, args map[string]string) map[string]any {
				return call(t, routes, member, method, args)
			})
		}
		if why := ran(theirs); why != "restricted_action" {
			t.Fatalf("%s: a member's: %q", name, why)
		}
		// An admin who manages it too takes it over as it is.
		ok(t, call(t, routes, member, "workflows.update", map[string]string{"workflow_id": theirs, "managers": asJSON(t, []string{ids[member], ids[admin], ids[third]})}), "managers")
		stops := func(who string) any {
			return ok(t, call(t, routes, who, "workflows.info", map[string]string{"workflow_id": theirs}), "info")["workflow"].(map[string]any)["take_over"]
		}
		if stops(admin) != true || stops(member) != nil || stops(third) != nil {
			t.Fatalf("%s: who may take it over: %v %v %v", name, stops(admin), stops(member), stops(third))
		}
		if again := ok(t, call(t, routes, admin, "workflows.publish", map[string]string{"workflow_id": theirs}), "publish"); again["held_back"] != nil {
			t.Fatalf("%s: an admin's is held back: %v", name, again)
		}
		if why := ran(theirs); why != "" {
			t.Fatalf("%s: an admin's: %q", name, why)
		}
	}
}

// What a workflow says calls everyone where whoever published it may; else its
// call stays as words, as in a message of theirs.
func TestWorkflowCallsWhomItsPublisherMay(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	room := channelOf(t, routes, admin, "room")
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": room, "users": ids[member]}), "invite")
	calling := []any{map[string]any{"type": "rich_text", "elements": []any{map[string]any{"type": "rich_text_section",
		"elements": []any{map[string]any{"type": "broadcast", "range": "channel"}, map[string]any{"type": "text", "text": " look"}}}}}}
	say := step("say", "send_channel", map[string]any{"channel": room, "message": calling})
	theirs, _ := workflowOf(t, routes, member, "Theirs", map[string]any{"type": "link"}, say)
	last := func() string {
		ran := runEnds(t, room, theirs, func(method string, args map[string]string) map[string]any {
			return call(t, routes, member, method, args)
		})
		if ran != "" {
			t.Fatalf("it goes all the same: %q", ran)
		}
		return textsIn(t, routes, admin, room)[0]
	}
	if said := last(); said != "<!channel> look" {
		t.Fatalf("where everyone may be called: %q", said)
	}
	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"everyone":"admins"}`}), "rules")
	held := ok(t, call(t, routes, member, "workflows.info", map[string]string{"workflow_id": theirs}), "info")["workflow"].(map[string]any)["held_back"].([]any)
	if len(held) != 1 || held[0].(map[string]any)["why"] != heldCalls || held[0].(map[string]any)["channel"] != room {
		t.Fatalf("its builder says the call stays words: %v", held)
	}
	if said := last(); said != "@channel look" {
		t.Fatalf("where admins alone call everyone: %q", said)
	}
}

// A run goes on as who published the steps it does: an admin who publishes others
// since lends it nothing, and one who takes the same steps over goes on with them.
func TestRunGoesOnAsWhoPublishedItsSteps(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	room := channelOf(t, routes, admin, "room")
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": room, "users": ids[member]}), "invite")
	ok(t, call(t, routes, admin, "admin.conversations.setConversationPrefs", map[string]string{"channel_id": room, "prefs": `{"can_set_topic":{"enabled":false}}`}), "prefs")
	link := map[string]any{"type": "link"}
	asks := step("ask", "send_channel", map[string]any{"channel": room, "message": words("Go on?"), "buttons": []map[string]any{{"id": "yes", "label": "Yes"}}})
	topic := func(text string) map[string]any {
		return step("topic", "channel_topic", map[string]any{"channel": room, "topic": text})
	}
	for _, one := range []struct {
		name   string
		second []any
		end    string
	}{{"others", []any{asks, topic("Another")}, "restricted_action"}, {"the same", []any{asks, topic("First")}, ""}} {
		id, _ := workflowOf(t, routes, member, one.name, link, asks, topic("First"))
		ok(t, call(t, routes, member, "workflows.update", map[string]string{"workflow_id": id, "managers": asJSON(t, []string{ids[member], ids[admin]})}), "managers")
		ok(t, call(t, routes, member, "workflows.triggers.trip", map[string]string{"workflow_id": id, "channel": room}), "trip")
		run := ""
		until(t, "it waits at its button", func() bool {
			for _, had := range runsOf(t, routes, member, id) {
				if had.(map[string]any)["status"] == "waiting" {
					run = had.(map[string]any)["id"].(string)
				}
			}
			return run != ""
		})
		asked := ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": room, "limit": "1"}), "history")["messages"].([]any)[0].(map[string]any)["ts"].(string)
		ok(t, call(t, routes, admin, "workflows.update", map[string]string{"workflow_id": id, "definition": asJSON(t, map[string]any{"trigger": link, "steps": one.second})}), "changed")
		ok(t, call(t, routes, admin, "workflows.publish", map[string]string{"workflow_id": id}), "publish")
		ok(t, call(t, routes, member, "workflows.steps.press", map[string]string{"channel": room, "ts": asked, "value": run + "|ask|yes"}), "press")
		why, ended := "", false
		until(t, "its end", func() bool {
			for _, had := range runsOf(t, routes, admin, id) {
				if one := had.(map[string]any); one["id"] == run && (one["status"] == "completed" || one["status"] == "failed") {
					why, _ = one["error"].(string)
					ended = true
				}
			}
			return ended
		})
		if why != one.end {
			t.Fatalf("published since with %s steps: %q", one.name, why)
		}
	}
}
