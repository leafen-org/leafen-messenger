package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/canvasdoc"
	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// A workflow that came in has the server, and whoever reads what it writes, go
// only where it says, as it is written: an address its values make, step by
// step, is a link nobody follows. One made here goes as it always did.
func TestWhatCameInGoesOnlyWhereItSays(t *testing.T) {
	routes, service := serverWith(t)
	read, reading := []string{}, sync.Mutex{}
	service.UseLinkPreviews(func(_ context.Context, _ string, link string) (LinkPreview, error) {
		reading.Lock()
		defer reading.Unlock()
		read = append(read, link)
		return LinkPreview{URL: link, Title: "A page", ImageURL: "https://pictures.test/a.png"}, nil
	})
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")

	words := func(text string) map[string]any { return map[string]any{"type": "text", "text": text} }
	value := func(name string) map[string]any { return map[string]any{"type": "variable", "name": name} }
	step := func(id, kind string, inputs map[string]any) map[string]any {
		return map[string]any{"id": id, "type": kind, "inputs": inputs}
	}
	collects := func(id, text string) map[string]any {
		return step(id, "collect", map[string]any{"kind": "text", "values": []string{text}})
	}
	type way struct {
		name string
		// steps are what it does, in a channel, with an address of its own.
		steps func(channel, at string) []map[string]any
		// said is whether the address is one the workflow says.
		said bool
	}
	says := func(channel string, elements ...map[string]any) map[string]any {
		return step("say", "send_channel", map[string]any{"channel": channel, "message": []map[string]any{{"type": "rich_text", "elements": []any{map[string]any{"type": "rich_text_section", "elements": elements}}}}})
	}
	for _, one := range []way{
		// Which of many written whole is read may be chosen by what was said.
		{"written-whole", func(channel, at string) []map[string]any {
			return []map[string]any{says(channel, map[string]any{"type": "link", "url": at + "salaries&more=1", "text": "here"})}
		}, false},
		{"words-and-a-value", func(channel, at string) []map[string]any {
			return []map[string]any{collects("a", "<"+at+"{{trigger.text}}>"), says(channel, value("a.items"))}
		}, true},
		{"kept-in-a-value-first", func(channel, at string) []map[string]any {
			return []map[string]any{collects("a", "<"+at), collects("b", "{{a.items}}{{trigger.text}}>"), says(channel, value("b.items"))}
		}, false},
		{"first-letters-apart", func(channel, at string) []map[string]any {
			return []map[string]any{collects("a", "<"+at[:4]), collects("b", "{{a.items}}"+at[4:]+"{{trigger.text}}>"), says(channel, value("b.items"))}
		}, false},
		{"signs-a-message-writes-apart", func(channel, at string) []map[string]any {
			return []map[string]any{collects("a", "<"+at+"<&"), collects("b", "{{a.items}}{{trigger.text}}|open>"), says(channel, value("b.items"))}
		}, false},
		{"beside-one-it-says", func(channel, at string) []map[string]any {
			return []map[string]any{collects("a", "<"+at), collects("b", "{{a.items}}{{trigger.text}}>"), collects("c", "<https://said.test/x?{{trigger.text}}>"),
				says(channel, value("c.items"), words(" "), value("b.items"))}
		}, false},
		// Where a value may still say whose site it is, nothing is said.
		{"a-site-a-value-goes-on", func(channel, at string) []map[string]any {
			return []map[string]any{collects("a", "<"+strings.TrimSuffix(at, "/x?d=")+"{{b.none}}/x?d={{trigger.text}}>"), says(channel, value("a.items"))}
		}, false},
	} {
		for _, came := range []bool{false, true} {
			name := one.name
			if came {
				name += "-came"
			}
			t.Run(name, func(t *testing.T) {
				channel := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": name}), "create")["channel"].(map[string]any)["id"].(string)
				site := name + ".test"
				definition, _ := json.Marshal(map[string]any{"trigger": map[string]any{"type": "keyword", "channels": []string{channel}, "groups": [][]string{{"order"}}}, "steps": one.steps(channel, "https://"+site+"/x?d=")})
				made := ok(t, call(t, routes, admin, "workflows.create", map[string]string{"title": name, "definition": string(definition)}), "workflows.create")["workflow_id"].(string)
				if came {
					if err := service.Data().Write(context.Background(), func(writer *store.Writer) error {
						return writer.MarkBrought(made, store.Brought{Of: "bringing-1.1", Key: "workflow:1", Did: "as-it-came"})
					}); err != nil {
						t.Fatal(err)
					}
				}
				ok(t, call(t, routes, admin, "workflows.publish", map[string]string{"workflow_id": made}), "workflows.publish")
				ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": channel, "text": "order,salaries"}), "post")
				said := (map[string]any)(nil)
				for wait := 0; wait < 200 && said == nil; wait++ {
					for _, message := range ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any) {
						if message := message.(map[string]any); message["subtype"] == "bot_message" {
							said = message
						}
					}
					time.Sleep(10 * time.Millisecond)
				}
				if said == nil {
					t.Fatal("it said nothing")
				}
				went := func() (its, beside bool) {
					reading.Lock()
					defer reading.Unlock()
					its = slices.ContainsFunc(read, func(link string) bool { return strings.Contains(link, site) && strings.Contains(link, "salaries") })
					return its, slices.ContainsFunc(read, func(link string) bool { return strings.HasPrefix(link, "https://said.test/x?") })
				}
				follows := one.said || !came
				for wait := 0; wait < 100; wait++ {
					if its, _ := went(); its == follows && follows {
						break
					}
					time.Sleep(5 * time.Millisecond)
				}
				its, beside := went()
				if its != follows {
					t.Errorf("what it was told went out: %v; it says %v, and wrote %v", its, one.said, said["text"])
				}
				if one.name == "beside-one-it-says" && !beside {
					t.Error("the page it says isn't read")
				}
				if blocks, _ := json.Marshal(said["blocks"]); !strings.Contains(string(blocks), `"url":"https://`+site) {
					t.Errorf("the link is no link any more: %s", blocks)
				}
			})
		}
	}
}

// What the window says before one is turned on: one that writes a value where a
// link is followed, and names no place, may send it anywhere.
func TestOneThatMaySendAnywhereSaysSo(t *testing.T) {
	message := func(elements string) string {
		return `{"id":"say","type":"send_channel","inputs":{"channel":"C1","message":[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[` + elements + `]}]}]}}`
	}
	presses := func(button string) string {
		return strings.TrimSuffix(message(`{"type":"text","text":"Press"}`), "}}") + `,"buttons":[` + button + `]}}`
	}
	for _, each := range []struct {
		steps  string
		writes bool
	}{
		{message(`{"type":"text","text":"Welcome"}`), false},
		{presses(`{"id":"b","label":"Open","url":"{{a.items}}"}`), true},
		{presses(`{"id":"b","label":"Open","url":"https://plain.test/x"}`), false},
		{presses(`{"id":"b","label":"Go on","only":["{{trigger.user}}"]}`), false},
		{message(`{"type":"text","text":"Welcome "},{"type":"variable","name":"trigger.user"}`), true},
		{message(`{"type":"text","text":"You said {{trigger.text}}"}`), true},
		{`{"id":"r","type":"repeat","inputs":{"items":"{{a.items}}"},"steps":[` + message(`{"type":"variable","name":"r.item"}`) + `]}`, true},
		{`{"id":"c","type":"canvas_update","inputs":{"canvas":"F1","content":"{{trigger.text}}"}}`, true},
		{`{"id":"c","type":"list_add","inputs":{"list":"F1","fields":{"a":"{{trigger.text}}"}}}`, false},
	} {
		does := workflowdoc.Definition{}
		if err := json.Unmarshal([]byte(`{"trigger":{"type":"keyword"},"steps":[`+each.steps+`]}`), &does); err != nil {
			t.Fatal(err)
		}
		if writes := writesValues(does); writes != each.writes {
			t.Errorf("%s: %v", each.steps, writes)
		}
	}
}

// A canvas that a workflow that came in writes draws no picture it doesn't say.
func TestCanvasOfWhatCameInDrawsWhatItSays(t *testing.T) {
	_, service := serverWith(t)
	for _, each := range []struct {
		content, value string
		drawn          []string
	}{
		{"![a](https://plain.test/a.png)", "", nil},
		{"![a](https://said.test/a?d={{trigger.text}})", "salaries", []string{"https://said.test/a?d=salaries"}},
		{"{{trigger.text}}", "![a](https://made.test/a?d=salaries)", nil},
		{"![a]({{trigger.text}})", "https://made.test/a?d=salaries", nil},
		{"![a](https://made.test{{trigger.text}})", "/a?d=salaries", nil},
	} {
		does := workflowdoc.Definition{Steps: []workflowdoc.Step{{ID: "c", Type: "canvas_update", Inputs: map[string]json.RawMessage{"content": json.RawMessage(inJSON(each.content))}}}}
		for _, came := range []bool{false, true} {
			turn := &turn{web: service.web, workflow: store.Workflow{}, state: &runState{Definition: does, Vars: workflowdoc.Vars{"trigger.text": {Type: workflowdoc.Text, Is: each.value}}}}
			if came {
				turn.workflow.Brought = "bringing-1.1 workflow:1 as-it-came"
			}
			blocks, err := canvasdoc.FromMarkdown(turn.canvasWords(context.Background(), does.Steps[0], canvasdoc.Places{}), canvasdoc.Places{})
			if err != nil {
				t.Fatal(err)
			}
			drawn := canvasdoc.Pictures(blocks)
			if came && !slices.Equal(drawn, each.drawn) {
				t.Errorf("%q with %q: draws %q, not %q", each.content, each.value, drawn, each.drawn)
			}
			if !came && len(drawn) != 1 {
				t.Errorf("%q with %q, made here: draws %q", each.content, each.value, drawn)
			}
		}
	}
}

// In a channel another server keeps, that server reads the pages of what is
// posted: it follows no link of a workflow that came in here either.
func TestWhatCameInIsFollowedOnNoServer(t *testing.T) {
	s := newSharing(t, "kept-there")
	read, reading := []string{}, sync.Mutex{}
	for _, service := range []*Service{s.a, s.b} {
		service.UseLinkPreviews(func(_ context.Context, _ string, link string) (LinkPreview, error) {
			reading.Lock()
			defer reading.Unlock()
			read = append(read, link)
			return LinkPreview{URL: link, Title: "A page"}, nil
		})
	}
	s.share()
	for _, came := range []bool{false, true} {
		word := map[bool]string{false: "made", true: "came"}[came]
		site := "https://" + word + ".test/x"
		definition, _ := json.Marshal(map[string]any{"trigger": map[string]any{"type": "keyword", "channels": []string{s.channel}, "groups": [][]string{{word}}},
			"steps": []map[string]any{{"id": "say", "type": "send_channel", "inputs": map[string]any{"channel": s.channel, "message": []map[string]any{{"type": "rich_text", "elements": []any{map[string]any{"type": "rich_text_section",
				"elements": []any{map[string]any{"type": "link", "url": site, "text": "here"}}}}}}}}}})
		made := s.onB("workflows.create", map[string]string{"title": word, "definition": string(definition)})["workflow_id"].(string)
		if came {
			if err := s.b.Data().Write(context.Background(), func(writer *store.Writer) error {
				return writer.MarkBrought(made, store.Brought{Of: "bringing-1.1", Key: "workflow:1", Did: "as-it-came"})
			}); err != nil {
				t.Fatal(err)
			}
		}
		s.onB("workflows.publish", map[string]string{"workflow_id": made})
		s.onB("chat.postMessage", map[string]string{"channel": s.channel, "text": word})
		eventually(t, "what it says at the server that keeps the channel", func() bool {
			return slices.ContainsFunc(s.onA("conversations.history", map[string]string{"channel": s.channel})["messages"].([]any), func(message any) bool {
				blocks, _ := json.Marshal(message.(map[string]any)["blocks"])
				return strings.Contains(string(blocks), site)
			})
		})
		followed := func() bool {
			reading.Lock()
			defer reading.Unlock()
			return slices.Contains(read, site)
		}
		if !came {
			eventually(t, "its page read", followed)
			continue
		}
		if time.Sleep(time.Second); followed() {
			t.Error("a link of a workflow that came in was followed")
		}
	}
}
