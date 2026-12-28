package messenger

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
)

// What someone is asked as an app publishes a workflow of theirs names the
// channels whose posting permissions take it in, and those alone: what changes
// as it is published is what the question told of.
func TestPublishingQuestionTellsWhereItIsLetIn(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	ask := func(who, method, language string, args map[string]string) []string {
		t.Helper()
		form := url.Values{}
		for name, value := range args {
			form.Set(name, value)
		}
		request := httptest.NewRequest(http.MethodPost, Prefix+"api/"+method, strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		got, err := service.AppQuestion(request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: who, SessionID: "s", App: account.App{ID: "app:test.notes"}})), language)
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		return got.Details
	}
	// Kept to administrators for posting, for answering, for both; open; and
	// one of the member's own that no administrator is in.
	made := map[string]string{}
	for name, prefs := range map[string]string{"news": `{"who_can_post":{"type":["admin"]}}`, "answers": `{"can_thread":{"type":["admin"]}}`,
		"both": `{"who_can_post":{"type":["admin"]},"can_thread":{"type":["admin"]}}`, "open": ""} {
		made[name] = channelOf(t, routes, admin, name)
		ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": made[name]}), "join")
		if prefs != "" {
			ok(t, call(t, routes, admin, "admin.conversations.setConversationPrefs", map[string]string{"channel_id": made[name], "prefs": prefs}), "prefs")
		}
	}
	made["hush"] = ok(t, call(t, routes, member, "conversations.create", map[string]string{"name": "hush", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "admin.roles.addAssignments", map[string]string{"role_id": "Rl0A", "entity_ids": made["news"], "user_ids": ids[member]}), "a manager of one")
	rules := func() map[string]string {
		t.Helper()
		all := map[string]string{}
		for name, id := range made {
			if name != "hush" {
				all[name] = asJSON(t, ok(t, call(t, routes, admin, "admin.conversations.getConversationPrefs", map[string]string{"channel_id": id}), "prefs")["prefs"])
			}
		}
		return all
	}
	says := func(id, name string) map[string]any {
		return step(id, "send_channel", map[string]any{"channel": made[name], "message": words("News")})
	}
	reacted := func(name string) map[string]any {
		return map[string]any{"type": "reaction", "channels": []string{made[name]}, "emoji": "wave"}
	}
	link := map[string]any{"type": "link"}
	answer := step("back", "reply", map[string]any{"to": "{{trigger.message}}", "message": words("Seen")})
	runs := "From then on its steps run in your name."
	let := "Channels it becomes allowed to post in: "
	for _, one := range []struct {
		title, who string
		trigger    map[string]any
		steps      []map[string]any
		told       string
		taken      []string
	}{
		{"An administrator's", admin, link, []map[string]any{says("a", "news"), says("b", "both"), says("c", "open")}, let + "#news, #both", []string{"both", "news"}},
		{"Answering", admin, reacted("answers"), []map[string]any{answer}, let + "#answers", []string{"answers"}},
		{"Its messages, where answers are kept", admin, link, []map[string]any{says("a", "answers")}, "", nil},
		{"A manager's of one", member, link, []map[string]any{says("a", "news"), says("b", "both")}, let + "#news", []string{"news"}},
		{"Anyone's", third, link, []map[string]any{says("a", "news")}, "", nil},
		{"Where all post", admin, link, []map[string]any{says("a", "open")}, "", nil},
	} {
		draft := map[string]string{"title": one.title, "definition": asJSON(t, map[string]any{"trigger": one.trigger, "steps": one.steps})}
		id := map[string]string{"workflow_id": ok(t, call(t, routes, one.who, "workflows.create", draft), "create")["workflow_id"].(string)}
		wanted := []string{runs}
		if one.told != "" {
			wanted = append(wanted, one.told)
		}
		before := rules()
		if told := ask(one.who, "workflows.publish", "en", id); !slices.Equal(told, wanted) {
			t.Errorf("%s: %q, not %q", one.title, told, wanted)
		}
		if after := rules(); asJSON(t, after) != asJSON(t, before) {
			t.Fatalf("%s: asking changed %v to %v", one.title, before, after)
		}
		ok(t, call(t, routes, one.who, "workflows.publish", id), "publish")
		taken := []string{}
		for name, now := range rules() {
			if now != before[name] {
				taken = append(taken, name)
			}
		}
		if slices.Sort(taken); !slices.Equal(taken, append([]string{}, one.taken...)) {
			t.Errorf("%s: let into %q, not %q", one.title, taken, one.taken)
		}
		// In already, nothing changes as it is published again.
		if told := ask(one.who, "workflows.publish", "en", id); !slices.Equal(told, wanted[:1]) {
			t.Errorf("%s, again: %q", one.title, told)
		}
	}

	// A channel's manager whom the account types keep from its posting permissions
	// lets nothing in, and is told of nothing.
	ok(t, call(t, routes, admin, "admin.accountTypes.set", map[string]string{"permission": "edit_posting_permissions", "kinds": "owner,admin"}), "kinds")
	kept := map[string]string{"workflow_id": ok(t, call(t, routes, member, "workflows.create", map[string]string{"title": "Kept", "definition": asJSON(t, map[string]any{"trigger": link, "steps": []any{says("a", "news")}})}), "create")["workflow_id"].(string)}
	before := rules()
	if told := ask(member, "workflows.publish", "en", kept); !slices.Equal(told, []string{runs}) {
		t.Errorf("a manager kept from the permissions: %q", told)
	}
	ok(t, call(t, routes, member, "workflows.publish", kept), "publish")
	if after := rules(); asJSON(t, after) != asJSON(t, before) {
		t.Errorf("a manager kept from the permissions let it in: %v, not %v", after, before)
	}

	// What starts it going out with a change lets it in as publishing does.
	there := step("say", "send_channel", map[string]any{"channel": "{{trigger.channel}}", "message": words("Hi")})
	id, _ := workflowOf(t, routes, admin, "Moved", reacted("open"), there)
	moved := map[string]string{"workflow_id": id, "publish_trigger": "true", "definition": asJSON(t, map[string]any{"trigger": reacted("both"), "steps": []any{there, says("later", "news")}})}
	if told := ask(admin, "workflows.update", "ko", moved); len(told) != 2 || told[1] != "이 워크플로가 글을 올릴 수 있게 되는 채널: #both" {
		t.Errorf("its start moved: %q", told)
	}

	// Nobody is told the name of a channel they don't see, nor is it changed.
	ok(t, call(t, routes, member, "conversations.invite", map[string]string{"channel": made["hush"], "users": ids[admin]}), "invite")
	ok(t, call(t, routes, admin, "admin.conversations.setConversationPrefs", map[string]string{"channel_id": made["hush"], "prefs": `{"who_can_post":{"type":["admin"]}}`}), "prefs")
	hidden := map[string]string{"workflow_id": ok(t, call(t, routes, admin, "workflows.create", map[string]string{"title": "Hush", "definition": asJSON(t, map[string]any{"trigger": link, "steps": []any{says("a", "hush")}})}), "create")["workflow_id"].(string)}
	if told := ask(admin, "workflows.publish", "en", hidden); len(told) != 2 || told[1] != let+"#hush" {
		t.Errorf("one they are in: %q", told)
	}
	ok(t, call(t, routes, admin, "conversations.leave", map[string]string{"channel": made["hush"]}), "leave")
	if told := ask(admin, "workflows.publish", "en", hidden); len(told) != 1 {
		t.Errorf("one they don't see: %q", told)
	}
}
