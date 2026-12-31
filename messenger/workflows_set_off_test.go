package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// setsOff is a messenger with a channel people from outside read and one they
// don't, whose administrator puts workflows on and whose member is, while
// agent is true, an agent that read what came from outside.
type setsOff struct {
	t               *testing.T
	call            func(who, method string, args map[string]string) map[string]any
	service         *Service
	inside, outside string
	guest           string

	mu    sync.Mutex
	agent bool
	yes   []string
	read  []string
	rows  int

	seen map[string]bool
}

const setsOffAdmin, setsOffAgent = "admin00000000001", "member0000000002"

func newSetsOff(t *testing.T) *setsOff {
	t.Helper()
	one := &setsOff{t: t, seen: map[string]bool{}}
	routes, service := serverChecked(t, func(checks *account.Checks) {
		checks.MaySendOutside = func(_ context.Context, who account.Identity) (bool, error) {
			one.mu.Lock()
			defer one.mu.Unlock()
			return !one.agent || who.UserID != setsOffAgent, nil
		}
		checks.AskedOutside = func(_ context.Context, _ account.Identity, service, place string) (bool, error) {
			one.mu.Lock()
			defer one.mu.Unlock()
			return service == Name && slices.Contains(one.yes, place), nil
		}
	})
	one.service = service
	service.UseLinkPreviews(func(_ context.Context, _ string, link string) (LinkPreview, error) {
		one.mu.Lock()
		defer one.mu.Unlock()
		one.read = append(one.read, link)
		return LinkPreview{URL: link, Title: "A page"}, nil
	})
	service.UseSheets(Sheets{
		Outside: func(_ context.Context, _, file string) (string, bool, error) {
			return "Orders", file == "shared-out", nil
		},
		Append: func(context.Context, string, string, string, map[string]string) error {
			one.mu.Lock()
			defer one.mu.Unlock()
			one.rows++
			return nil
		},
	})
	one.call = func(who, method string, args map[string]string) map[string]any {
		t.Helper()
		return ok(t, call(t, routes, who, method, args), method)
	}
	one.call(setsOffAdmin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"})
	for _, who := range []string{setsOffAgent, "third00000000003"} {
		one.call(who, "team.info", nil)
	}
	one.inside, one.outside = one.channel("inside"), one.channel("with-a-guest")
	one.guest = one.call("third00000000003", "auth.test", nil)["user_id"].(string)
	one.call("third00000000003", "conversations.join", map[string]string{"channel": one.outside})
	one.call(setsOffAdmin, "admin.users.setGuest", map[string]string{"user_id": one.guest, "channel_ids": one.outside})
	one.call(setsOffAgent, "conversations.join", map[string]string{"channel": one.inside})
	return one
}

func (one *setsOff) channel(name string) string {
	one.t.Helper()
	return one.call(setsOffAdmin, "conversations.create", map[string]string{"name": name})["channel"].(map[string]any)["id"].(string)
}

func (one *setsOff) as(agent bool, yes ...string) {
	one.mu.Lock()
	defer one.mu.Unlock()
	one.agent, one.yes = agent, yes
}

// on puts a workflow on and answers its ID.
func (one *setsOff) on(title string, trigger map[string]any, steps ...map[string]any) string {
	one.t.Helper()
	definition, _ := json.Marshal(map[string]any{"trigger": trigger, "steps": steps})
	id := one.call(setsOffAdmin, "workflows.create", map[string]string{"title": title, "definition": string(definition)})["workflow_id"].(string)
	one.call(setsOffAdmin, "workflows.publish", map[string]string{"workflow_id": id})
	return id
}

func says(id, kind, input string, to any, value string) map[string]any {
	return map[string]any{"id": id, "type": kind, "inputs": map[string]any{input: to, "message": []map[string]any{{"type": "rich_text", "elements": []any{
		map[string]any{"type": "rich_text_section", "elements": []any{map[string]any{"type": "variable", "name": value}}}}}}}}
}

// asks are the places a call is asked about, as "ID by workflows".
func (one *setsOff) asks(method string, args map[string]string) []string {
	one.t.Helper()
	form := url.Values{}
	for name, value := range args {
		form.Set(name, value)
	}
	request := httptest.NewRequest("POST", Prefix+"api/"+method, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	places, err := one.service.AgentSends(request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: setsOffAgent, Name: "Mo Member", SessionID: "s"})), "en")
	if err != nil {
		one.t.Fatal(err)
	}
	said := []string{}
	for _, place := range places {
		said = append(said, strings.TrimSpace(place.ID+" "+place.By))
	}
	return said
}

// ended waits for a run of a workflow that hadn't ended when last asked.
func (one *setsOff) ended(workflow string) (status, why string) {
	one.t.Helper()
	for range 400 {
		for _, run := range one.call(setsOffAdmin, "workflows.runs.list", map[string]string{"workflow_id": workflow})["runs"].([]any) {
			run := run.(map[string]any)
			id, _ := run["id"].(string)
			if status, _ = run["status"].(string); status != "running" && !one.seen[id] {
				one.seen[id] = true
				why, _ = run["error"].(string)
				return status, why
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	one.t.Fatal("no run ended")
	return "", ""
}

func (one *setsOff) heard(channel, words string) bool {
	one.t.Helper()
	return slices.ContainsFunc(one.call(setsOffAdmin, "conversations.history", map[string]string{"channel": channel})["messages"].([]any), func(message any) bool {
		text, _ := message.(map[string]any)["text"].(string)
		return strings.Contains(text, words)
	})
}

// An agent that read what came from outside is asked about every place the
// workflows its call sets off send to, with their names, and about none a
// call sets off nothing for.
func TestAnAgentIsAskedWhatItSetsOff(t *testing.T) {
	one := newSetsOff(t)
	order := map[string]any{"type": "keyword", "channels": []string{one.inside}, "groups": [][]string{{"order", "now"}}}
	one.on("Orders", order, says("say", "send_channel", "channel", one.outside, "trigger.text"))
	one.on("Tell a guest", order, says("say", "send_channel", "channel", one.outside, "trigger.text"), says("tell", "send_user", "users", []string{one.guest}, "trigger.text"))
	one.on("At home", order, says("say", "send_channel", "channel", one.inside, "trigger.text"))
	one.on("Reacted", map[string]any{"type": "reaction", "channels": []string{one.inside}, "emoji": "eyes"}, says("say", "send_channel", "channel", one.outside, "trigger.text"))
	one.on("Kept", map[string]any{"type": "keyword", "channels": []string{one.inside}, "groups": [][]string{{"keep"}}},
		map[string]any{"id": "row", "type": "sheet_add_row", "inputs": map[string]any{"file": "shared-out", "sheet": "One", "cells": map[string]string{"A": "{{trigger.text}}"}}},
		map[string]any{"id": "own", "type": "sheet_add_row", "inputs": map[string]any{"file": "ours", "sheet": "One", "cells": map[string]string{"A": "{{trigger.text}}"}}})
	link := one.on("Pressed", map[string]any{"type": "link"}, says("say", "send_channel", "channel", one.outside, "trigger.workspace"))
	definition, _ := json.Marshal(map[string]any{"trigger": map[string]any{"type": "schedule", "start": "2030-01-07T09:00", "tz": "UTC", "every": "day"},
		"steps": []any{says("say", "send_channel", "channel", one.outside, "trigger.workspace")}})
	later := one.call(setsOffAdmin, "workflows.create", map[string]string{"title": "Later", "definition": string(definition)})["workflow_id"].(string)
	said := one.call(setsOffAdmin, "chat.postMessage", map[string]string{"channel": one.inside, "text": "hello"})["ts"].(string)

	// A form of another server's workflow that waits for the agent's person.
	person, err := one.service.Data().UserOfAccount(t.Context(), setsOffAgent)
	if err == nil {
		err = one.service.Data().Write(t.Context(), func(writer *store.Writer) error {
			return errors.Join(writer.KnowServer(store.RemoteServer{ID: "SELSEWHERE", Name: "Elsewhere", Address: "https://elsewhere.test/messenger", PublicKey: "key", Trust: "trusted"}),
				writer.NoteRemoteRun("WxElsewhere1", "SELSEWHERE", person.PK, time.Now()))
		})
	}
	if err != nil {
		t.Fatal(err)
	}

	for _, each := range []struct {
		method string
		args   map[string]string
		want   []string
	}{
		{"workflows.steps.submit", map[string]string{"run_id": "WxElsewhere1", "step": "ask", "answers": "{}"}, []string{"SELSEWHERE"}},
		{"chat.postMessage", map[string]string{"channel": one.inside, "text": "An ORDER, now"}, []string{one.outside + " ‘Orders’, ‘Tell a guest’", one.guest + " ‘Tell a guest’"}},
		{"chat.scheduleMessage", map[string]string{"channel": one.inside, "text": "order now", "post_at": "4000000000"}, []string{one.outside + " ‘Orders’, ‘Tell a guest’", one.guest + " ‘Tell a guest’"}},
		{"chat.postMessage", map[string]string{"channel": one.inside, "text": "order later"}, []string{}},
		{"chat.postMessage", map[string]string{"channel": one.inside, "text": "keep this"}, []string{"shared-out ‘Kept’"}},
		{"chat.update", map[string]string{"channel": one.inside, "ts": said, "text": "order now"}, []string{}},
		{"reactions.add", map[string]string{"channel": one.inside, "timestamp": said, "name": "eyes"}, []string{one.outside + " ‘Reacted’"}},
		{"reactions.add", map[string]string{"channel": one.inside, "timestamp": said, "name": ":eyes::skin-tone-2:"}, []string{one.outside + " ‘Reacted’"}},
		{"reactions.add", map[string]string{"channel": one.inside, "timestamp": said, "name": "tada"}, []string{}},
		{"reactions.remove", map[string]string{"channel": one.inside, "timestamp": said, "name": "eyes"}, []string{}},
		{"workflows.publish", map[string]string{"workflow_id": later}, []string{one.outside + " ‘Later’"}},
		{"workflows.triggers.trip", map[string]string{"workflow_id": link}, []string{one.outside + " ‘Pressed’"}},
	} {
		if got := one.asks(each.method, each.args); !slices.Equal(got, each.want) {
			t.Errorf("%s %v: asked about %q, not %q", each.method, each.args, got, each.want)
		}
	}
}

// What such an agent sets off goes where its person said yes to, and stops
// before any other place outside: where a value of the run says it, too. What
// anyone else sets off goes on as it did.
func TestWhatAnAgentSetsOffGoesWhereItWasAsked(t *testing.T) {
	one := newSetsOff(t)
	word := func(word string) map[string]any {
		return map[string]any{"type": "keyword", "channels": []string{one.inside}, "groups": [][]string{{word}}}
	}
	written := one.on("Written", word("written"), says("say", "send_channel", "channel", one.outside, "trigger.text"))
	valued := one.on("Valued", word("valued"), map[string]any{"id": "a", "type": "collect", "inputs": map[string]any{"kind": "text", "values": []string{one.outside}}},
		says("say", "send_channel", "channel", "{{a.items}}", "trigger.text"))
	person := one.on("Person", word("person"), says("say", "send_user", "users", []string{one.guest}, "trigger.text"))
	sheet := one.on("Sheet", word("sheet"),
		map[string]any{"id": "row", "type": "sheet_add_row", "inputs": map[string]any{"file": "shared-out", "sheet": "One", "cells": map[string]string{"A": "{{trigger.text}}"}}})
	try := func(workflow, text string) (string, string) {
		t.Helper()
		one.call(setsOffAgent, "chat.postMessage", map[string]string{"channel": one.inside, "text": text})
		return one.ended(workflow)
	}
	for _, each := range []struct {
		workflow, word, place string
	}{{written, "written", one.outside}, {valued, "valued", one.outside}, {person, "person", one.guest}, {sheet, "sheet", "shared-out"}} {
		one.as(true)
		if status, why := try(each.workflow, each.word+" unasked"); status != "failed" || why != outsideNotAsked {
			t.Errorf("%s, nobody asked: %s %s", each.word, status, why)
		}
		if one.heard(one.outside, each.word+" unasked") {
			t.Errorf("%s: it was said where others from outside read", each.word)
		}
		if each.workflow != valued {
			one.as(true, each.place)
			if status, why := try(each.workflow, each.word+" asked"); status != "completed" {
				t.Errorf("%s, said yes to: %s %s", each.word, status, why)
			}
		}
		one.as(false)
		if status, why := try(each.workflow, each.word+" by hand"); status != "completed" {
			t.Errorf("%s, by a person: %s %s", each.word, status, why)
		}
	}
	if !one.heard(one.outside, "written asked") || !one.heard(one.outside, "written by hand") || !one.heard(one.outside, "valued by hand") || one.rows != 2 {
		t.Errorf("what was to go didn't: %d rows", one.rows)
	}
}

// A message such an agent leaves to be said later is held then as it was asked
// about when it was written, and no address a workflow makes of what it wrote
// is read.
func TestWhatAnAgentSetsOffLater(t *testing.T) {
	one := newSetsOff(t)
	later := one.on("Later", map[string]any{"type": "keyword", "channels": []string{one.inside}, "groups": [][]string{{"later"}}}, says("say", "send_channel", "channel", one.outside, "trigger.text"))
	linked := one.on("Linked", map[string]any{"type": "keyword", "channels": []string{one.inside}, "groups": [][]string{{"linked"}}},
		map[string]any{"id": "a", "type": "collect", "inputs": map[string]any{"kind": "text", "values": []string{"<https://made.test/x?d={{trigger.text}}>"}}},
		says("say", "send_channel", "channel", one.inside, "a.items"))
	leave := func(text string) {
		t.Helper()
		one.call(setsOffAgent, "chat.scheduleMessage", map[string]string{"channel": one.inside, "text": text, "post_at": atSoon()})
	}
	one.as(true)
	leave("later unasked")
	one.as(true, one.outside)
	leave("later asked")
	one.as(false)
	whenDue(one.service, func(time.Time) { one.service.web.sendDue(t.Context()) })
	one.ended(later)
	one.ended(later)
	for range 200 {
		if one.heard(one.outside, "later asked") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if one.heard(one.outside, "later unasked") || !one.heard(one.outside, "later asked") {
		t.Errorf("said later: unasked %v, asked %v", one.heard(one.outside, "later unasked"), one.heard(one.outside, "later asked"))
	}

	reads := func(word string) bool {
		one.mu.Lock()
		defer one.mu.Unlock()
		return slices.ContainsFunc(one.read, func(link string) bool { return strings.Contains(link, "made.test") && strings.Contains(link, word) })
	}
	one.as(true)
	one.call(setsOffAgent, "chat.postMessage", map[string]string{"channel": one.inside, "text": "linked,byagent"})
	if status, why := one.ended(linked); status != "completed" {
		t.Errorf("a message with a link: %s %s", status, why)
	}
	one.as(false)
	one.call(setsOffAgent, "chat.postMessage", map[string]string{"channel": one.inside, "text": "linked,byhand"})
	one.ended(linked)
	for wait := 0; wait < 200 && !reads("byhand"); wait++ {
		time.Sleep(10 * time.Millisecond)
	}
	if reads("byagent") || !reads("byhand") {
		t.Errorf("addresses read: %v", one.read)
	}
}

// A run such an agent set off goes on as a person's once a person presses its
// button, and is held still where the agent does.
func TestAPersonGoesOnWithWhatAnAgentSetOff(t *testing.T) {
	one := newSetsOff(t)
	ask := says("ask", "send_channel", "channel", one.inside, "trigger.text")
	ask["inputs"].(map[string]any)["buttons"] = []any{map[string]any{"id": "go", "label": "Send it"}}
	workflow := one.on("Pressed on", map[string]any{"type": "keyword", "channels": []string{one.inside}, "groups": [][]string{{"press"}}}, ask,
		says("say", "send_channel", "channel", one.outside, "trigger.text"))
	for _, each := range []struct {
		words, who string
		status     string
	}{{"press asperson", setsOffAdmin, "completed"}, {"press asagent", setsOffAgent, "failed"}} {
		one.as(true)
		one.call(setsOffAgent, "chat.postMessage", map[string]string{"channel": one.inside, "text": each.words})
		pressed := map[string]string{}
		for range 400 {
			for _, raw := range one.call(setsOffAdmin, "conversations.history", map[string]string{"channel": one.inside})["messages"].([]any) {
				message := raw.(map[string]any)
				written, _ := json.Marshal(message["blocks"])
				if found := valueOfButton.FindSubmatch(written); message["subtype"] == "bot_message" && found != nil && message["text"] == each.words {
					pressed = map[string]string{"channel": one.inside, "ts": message["ts"].(string), "value": string(found[1])}
				}
			}
			if len(pressed) > 0 {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if len(pressed) == 0 {
			t.Fatal("no button")
		}
		if each.who == setsOffAgent {
			if got := one.asks("workflows.steps.press", pressed); !slices.Equal(got, []string{one.outside + " ‘Pressed on’"}) {
				t.Errorf("the press is asked about %q", got)
			}
		}
		one.call(each.who, "workflows.steps.press", pressed)
		if status, why := one.ended(workflow); status != each.status || one.heard(one.outside, each.words) != (each.status == "completed") {
			t.Errorf("%s: %s %s", each.words, status, why)
		}
	}
}

var valueOfButton = regexp.MustCompile(`"value":"(Wx[^"]+)"`)
