package messenger

import (
	"slices"
	"strings"
	"testing"
)

// runEnds starts a workflow and says how that run of it ended: "" for done,
// else why it stopped.
func runEnds(t *testing.T, channel, workflow string, who func(string, map[string]string) map[string]any) string {
	t.Helper()
	runs := func() map[string]map[string]any {
		found := map[string]map[string]any{}
		for _, one := range ok(t, who("workflows.runs.list", map[string]string{"workflow_id": workflow}), "runs")["runs"].([]any) {
			found[one.(map[string]any)["id"].(string)] = one.(map[string]any)
		}
		return found
	}
	before, why := runs(), ""
	ok(t, who("workflows.triggers.trip", map[string]string{"workflow_id": workflow, "channel": channel}), "trip")
	until(t, "a run's end", func() bool {
		for id, run := range runs() {
			if before[id] == nil && (run["status"] == "completed" || run["status"] == "failed") {
				why, _ = run["error"].(string)
				return true
			}
		}
		return false
	})
	return why
}

// A workflow writes in a channel kept to some for posting only where its bot
// may, whoever published it: looked at at each run, so what the channel's rules
// are by then decides.
func TestWorkflowPostsWhereItMay(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	news := channelOf(t, routes, admin, "news")
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": news, "users": ids[member] + "," + ids[third]}), "invite")
	keep := func(prefs string) {
		t.Helper()
		ok(t, call(t, routes, admin, "admin.conversations.setConversationPrefs", map[string]string{"channel_id": news, "prefs": prefs}), "prefs")
	}
	const only, anyone = `{"who_can_post":{"type":["admin"]},"can_thread":null}`, `{"who_can_post":null,"can_thread":null}`
	link := map[string]any{"type": "link"}
	send := func(text string) map[string]any {
		return step("say", "send_channel", map[string]any{"channel": news, "message": words(text)})
	}
	ran := func(publisher, id string) string {
		t.Helper()
		return runEnds(t, news, id, func(method string, args map[string]string) map[string]any {
			return call(t, routes, publisher, method, args)
		})
	}
	count := func(text string) int {
		found := 0
		for _, one := range textsIn(t, routes, admin, news) {
			if one == text {
				found++
			}
		}
		return found
	}
	const kept, threads = "restricted_action_non_threadable_channel", "restricted_action_thread_only_channel"

	keep(only)
	theirs, published := workflowOf(t, routes, member, "Theirs", link, send("From a member"))
	shut, _ := published["shut_out"].([]any)
	if len(shut) != 1 || shut[0].(map[string]any)["channel"] != news || !slices.Contains(shut[0].(map[string]any)["managers"].([]any), any(ids[admin])) {
		t.Fatalf("publishing it says where it can't post, and whom to ask: %v", published)
	}
	if why := ran(member, theirs); why != threads || count("From a member") != 0 {
		t.Fatalf("published by who may not: %q, %d said", why, count("From a member"))
	}
	aside, _ := workflowOf(t, routes, member, "Aside", link, step("say", "send_ephemeral", map[string]any{"channel": news, "users": []string{ids[third]}, "message": words("To one")}))
	if why := ran(member, aside); why != threads {
		t.Fatalf("said to one there alone: %q", why)
	}

	// Its rules as they are at the run.
	keep(anyone)
	if why := ran(member, theirs); why != "" || count("From a member") != 1 {
		t.Fatalf("open to everyone: %q", why)
	}
	keep(only)
	if why := ran(member, theirs); why != threads || count("From a member") != 1 {
		t.Fatalf("kept to some again: %q", why)
	}
	// Let in by its bot, and taken out.
	bot := ok(t, call(t, routes, member, "workflows.info", map[string]string{"workflow_id": theirs}), "info")["workflow"].(map[string]any)["bot"].(string)
	keep(`{"who_can_post":{"type":["admin"],"user":["` + bot + `"]},"can_thread":null}`)
	if why := ran(member, theirs); why != "" || count("From a member") != 2 {
		t.Fatalf("let in: %q", why)
	}
	keep(only)
	if why := ran(member, theirs); why != threads {
		t.Fatalf("taken out: %q", why)
	}

	// An admin's goes by its bot as well: let in as they publish it, stopped once
	// it is taken out or the channel is kept to some since, and let in anew as they
	// publish it again, as it is.
	published = ok(t, call(t, routes, admin, "workflows.create", map[string]string{"title": "As admin",
		"definition": asJSON(t, map[string]any{"trigger": link, "steps": []any{send("From an admin")}})}), "create")
	as := published["workflow_id"].(string)
	again := func(what string, said int) {
		t.Helper()
		if more, _ := ok(t, call(t, routes, admin, "workflows.info", map[string]string{"workflow_id": as}), "info")["workflow"].(map[string]any)["take_over"].(bool); more != (said > 1) {
			t.Fatalf("%s: publishing it as it is changes something: %v", what, more)
		}
		if shut := ok(t, call(t, routes, admin, "workflows.publish", map[string]string{"workflow_id": as}), "publish")["shut_out"]; shut != nil {
			t.Fatalf("%s: shut out of what who publishes it manages: %v", what, shut)
		}
		if why := ran(admin, as); why != "" || count("From an admin") != said {
			t.Fatalf("%s: %q", what, why)
		}
	}
	again("published by an admin", 1)
	keep(only)
	if why := ran(admin, as); why != threads || count("From an admin") != 1 {
		t.Fatalf("an admin's, taken out: %q", why)
	}
	again("published again", 2)
	keep(anyone)
	if why := ran(admin, as); why != "" {
		t.Fatalf("open to everyone again: %q", why)
	}
	keep(only)
	if why := ran(admin, as); why != threads || count("From an admin") != 3 {
		t.Fatalf("kept to some since: %q", why)
	}
	// One who may post there by hand, and doesn't manage it, is told whom to ask.
	keep(`{"who_can_post":{"type":["admin"],"user":["` + ids[member] + `"]},"can_thread":null}`)
	theirs, published = workflowOf(t, routes, member, "Of one who may", link, send("From one who may"))
	if shut, _ := published["shut_out"].([]any); len(shut) != 1 {
		t.Fatalf("published by who may post by hand alone: %v", published)
	}
	if why := ran(member, theirs); why != threads || count("From one who may") != 0 {
		t.Fatalf("published by who may post by hand: %q", why)
	}

	// What it shows to who started it alone goes by no rule of who posts there,
	// and lets it in nowhere; what is shown to others goes by it.
	keep(only)
	alone := func(users ...string) map[string]any {
		return step("say", "send_ephemeral", map[string]any{"channel": news, "users": users, "message": words("To one")})
	}
	for _, who := range []string{admin, member} {
		own, published := workflowOf(t, routes, who, "To its own", link, alone("{{trigger.user}}"))
		if published["shut_out"] != nil {
			t.Fatalf("%s: shown to who starts it: %v", who, published)
		}
		if why := ran(who, own); why != "" {
			t.Fatalf("%s: shown to who started it: %q", who, why)
		}
	}
	if listed := ok(t, call(t, routes, admin, "admin.conversations.getConversationPrefs", map[string]string{"channel_id": news}), "prefs")["prefs"].(map[string]any)["who_can_post"].(map[string]any)["user"]; listed != nil {
		t.Fatalf("let in for words nobody else sees: %v", listed)
	}
	both, _ := workflowOf(t, routes, admin, "To others too", link, alone("{{trigger.user}}", ids[third]))
	if why := ran(admin, both); why != "" {
		t.Fatalf("let in, shown to others: %q", why)
	}
	keep(only)
	if why := ran(admin, both); why != threads {
		t.Fatalf("taken out, shown to others: %q", why)
	}

	// A reply goes by who may answer there.
	keep(anyone)
	at := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": news, "text": "A notice"}), "post")["ts"].(string)
	answers, _ := workflowOf(t, routes, member, "Answers", map[string]any{"type": "reaction", "channels": []string{news}, "emoji": "eyes"},
		step("say", "reply", map[string]any{"to": "{{trigger.message}}", "message": words("An answer")}))
	keep(`{"who_can_post":{"type":["admin"]},"can_thread":{"type":["admin"]}}`)
	ok(t, call(t, routes, third, "reactions.add", map[string]string{"channel": news, "timestamp": at, "name": "eyes"}), "react")
	why := ""
	until(t, "the answer's end", func() bool {
		runs := runsOf(t, routes, member, answers)
		if len(runs) == 0 {
			return false
		}
		why, _ = runs[0].(map[string]any)["error"].(string)
		return runs[0].(map[string]any)["status"] != "running"
	})
	if why != kept {
		t.Fatalf("an answer where only admins answer: %q", why)
	}
	if replies := ok(t, call(t, routes, admin, "conversations.replies", map[string]string{"channel": news, "ts": at}), "replies")["messages"].([]any); len(replies) != 1 {
		t.Fatalf("answered where only admins answer: %v", replies)
	}

	// One that writes where it was started, its start moved by who manages the
	// channel it is moved to: let in there, as publishing it does.
	ok(t, call(t, routes, admin, "admin.roles.addAssignments", map[string]string{"role_id": "Rl0A", "entity_ids": news, "user_ids": ids[member]}), "a manager of the channel")
	open := channelOf(t, routes, member, "open")
	moved := func(channel string) map[string]any {
		return map[string]any{"type": "reaction", "channels": []string{channel}, "emoji": "wave"}
	}
	there := step("say", "send_channel", map[string]any{"channel": "{{trigger.channel}}", "message": words("Where it started")})
	id, _ := workflowOf(t, routes, member, "Moved", moved(open), there)
	ok(t, call(t, routes, member, "workflows.update", map[string]string{"workflow_id": id, "publish_trigger": "true",
		"definition": asJSON(t, map[string]any{"trigger": moved(news), "steps": []any{there}})}), "its start moved")
	ok(t, call(t, routes, third, "reactions.add", map[string]string{"channel": news, "timestamp": at, "name": "wave"}), "react")
	until(t, "said in the channel its start was moved to", func() bool { return count("Where it started") == 1 })
}

// A channel shared with another server goes by its host's rules, whichever
// side the workflow is on.
func TestWorkflowPostsAcrossServersWhereItMay(t *testing.T) {
	atA, atB, _ := sharedPair(t)
	asA := func(method string, args map[string]string) map[string]any {
		return callAt(t, atA, "admin00000000001", "ada@a.test", method, args)
	}
	mo := func(method string, args map[string]string) map[string]any {
		return callAt(t, atB, "member0000000002", "mo@b.test", method, args)
	}
	channel := ok(t, asA("conversations.create", map[string]string{"name": "bulletin"}), "create")["channel"].(map[string]any)["id"].(string)
	link := ok(t, asA("conversations.inviteShared", map[string]string{"channel": channel, "emails": "mo@b.test", "external_limited": "false"}), "invite")["url"].(string)
	ok(t, mo("conversations.acceptSharedInvite", map[string]string{"link": link}), "accept")
	published := func(who func(string, map[string]string) map[string]any, text string) string {
		definition := asJSON(t, map[string]any{"trigger": map[string]any{"type": "link"}, "steps": []any{step("say", "send_channel", map[string]any{"channel": channel, "message": words(text)})}})
		id := ok(t, who("workflows.create", map[string]string{"title": text, "definition": definition}), "create")["workflow_id"].(string)
		ok(t, who("workflows.publish", map[string]string{"workflow_id": id}), "publish")
		return id
	}
	ran := func(who func(string, map[string]string) map[string]any, id string) string {
		return runEnds(t, channel, id, who)
	}
	theirs, ours := published(mo, "Synthetic from B"), published(asA, "Synthetic from A")
	if why := ran(mo, theirs); why != "" {
		t.Fatalf("open to everyone, from B: %q", why)
	}
	ok(t, asA("admin.conversations.setConversationPrefs", map[string]string{"channel_id": channel, "prefs": `{"who_can_post":{"type":["admin"]}}`}), "prefs")
	if why := ran(mo, theirs); !strings.HasPrefix(why, "restricted_action") {
		t.Fatalf("kept to the host's admins, from B: %q", why)
	}
	if why := ran(asA, ours); !strings.HasPrefix(why, "restricted_action") {
		t.Fatalf("its host's admin's, from before it was kept to some: %q", why)
	}
	ok(t, asA("workflows.publish", map[string]string{"workflow_id": ours}), "publish again")
	if why := ran(asA, ours); why != "" {
		t.Fatalf("its host's admin's, published again: %q", why)
	}
	said := map[string]int{}
	for _, one := range ok(t, asA("conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any) {
		text, _ := one.(map[string]any)["text"].(string)
		said[text]++
	}
	if said["Synthetic from B"] != 1 || said["Synthetic from A"] != 1 {
		t.Fatalf("what the channel has: %v", said)
	}
}
