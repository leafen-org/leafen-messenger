package messenger

import (
	"strings"
	"testing"
	"time"
)

// TestWorkflowLogSays has a run's log say what each step did: the way a branch
// step went, where a message went, how often a repeat goes round, and when a
// delay was over — which the steps after it are given too.
func TestWorkflowLogSays(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin = "admin00000000001"
	channel := channelOf(t, routes, admin, "logged")
	ways := step("ways", "branch", map[string]any{})
	ways["branches"] = []any{
		map[string]any{"id": "never", "name": "Never", "conditions": []any{map[string]any{"variable": "trigger.user", "operator": "is_empty"}}, "steps": []any{}},
		map[string]any{"id": "otherwise", "name": "Fallback", "steps": []any{step("say", "send_channel", map[string]any{"channel": channel, "message": words("Hello")})}},
	}
	again := step("again", "repeat", map[string]any{"times": "2"})
	again["steps"] = []any{step("note", "send_channel", map[string]any{"channel": channel, "message": words("Round")})}
	id, published := workflowOf(t, routes, admin, "Logged", map[string]any{"type": "link"}, ways, again,
		step("rest", "delay", map[string]any{"seconds": "2"}), step("last", "send_channel", map[string]any{"channel": channel, "message": words("Over at {{rest.ended}}.")}))
	ok(t, call(t, routes, admin, "workflows.triggers.trip", map[string]string{"link": strings.TrimPrefix(published["link"].(string), "/messenger/shortcuts/")}), "trip")
	run := func() map[string]any { return runsOf(t, routes, admin, id)[0].(map[string]any) }
	until(t, "the wait", func() bool { return run()["status"] == "waiting" })
	if log := run()["log"].([]any); log[len(log)-1].(map[string]any)["ended"] != nil {
		t.Fatalf("over while it waits: %v", log)
	}
	time.Sleep(2 * time.Second)
	until(t, "the end", func() bool { return run()["status"] == "completed" })
	log := map[string]map[string]any{}
	for _, one := range run()["log"].([]any) {
		log[one.(map[string]any)["step"].(string)] = one.(map[string]any)
	}
	if way := log["ways"]; way["branch"] != float64(1) || way["title"] != "Fallback" {
		t.Fatalf("the way: %v", way)
	}
	if log["say"]["channel"] != channel || log["again"]["times"] != float64(2) {
		t.Fatalf("the message and the repeat: %v %v", log["say"], log["again"])
	}
	if rest := log["rest"]; rest["ended"] == nil || rest["ended"].(float64) < rest["at"].(float64)+2 {
		t.Fatalf("the delay: %v", rest)
	}
	if texts := textsIn(t, routes, admin, channel); has(texts, "Over at .") {
		t.Fatalf("when the delay was over: %v", texts)
	}
}
