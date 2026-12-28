package workflowdoc

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestDefinitionAsDescribed takes a workflow written by the words of the
// wire's description of `definition` alone: every field it names is one, and
// a button it says stays does.
func TestDefinitionAsDescribed(t *testing.T) {
	steps := `[
		{"id": "say", "type": "send_channel", "inputs": {"channel": "C1", "message": [{"type": "rich_text", "elements": []}], "buttons": [
			{"id": "yes", "label": "Yes", "style": "primary", "once": false},
			{"id": "no", "label": "No", "style": "danger", "once": true, "only": ["U1", "{{trigger.user}}"], "until": "2027-03-01", "tz": "Asia/Seoul"},
			{"id": "more", "label": "More", "url": "https://example.com/{{trigger.user}}"}]}},
		{"id": "ways", "type": "branch", "branches": [
			{"id": "w1", "name": "Yes", "any": true, "conditions": [{"variable": "say.button", "operator": "is", "value": "Yes"}], "steps": [
				{"id": "ask", "type": "form", "inputs": {"title": "Why", "questions": [
					{"id": "q", "label": "Why", "type": "select", "hint": "One", "required": true, "options": ["a", "b"], "default": "a"}]}}]},
			{"id": "w2", "name": "Rest", "steps": []}]},
		{"id": "who", "type": "collect", "inputs": {"kind": "user", "values": ["U1", "{{say.user}}"]}},
		{"id": "each", "type": "repeat", "inputs": {"items": "{{who.items}}"}, "steps": [
			{"id": "tell", "type": "send_user", "inputs": {"users": ["{{each.item}}"], "message": [{"type": "rich_text", "elements": []}]}}]},
		{"id": "wait", "type": "delay", "inputs": {"weekdays": "2"}}]`
	for _, trigger := range []string{
		`{"type": "link"}`,
		`{"type": "schedule", "start": "2026-12-14T08:00", "tz": "Asia/Seoul", "every": "weekly", "days": ["mon", "thu"], "interval": 2, "times": 5}`,
		`{"type": "schedule", "start": "2026-12-14T08:00", "tz": "Asia/Seoul", "every": "monthly", "week": -1, "until": "2027-03-01"}`,
		`{"type": "webhook", "variables": [{"key": "who", "type": "user"}]}`,
		`{"type": "reaction", "channels": ["C1"], "emoji": "tada", "emojis": ["eyes"], "once": true}`,
		`{"type": "keyword", "channels": ["C1"], "groups": [["help", "me"], ["broken"]]}`,
		`{"type": "joined", "channels": ["C1"]}`,
		`{"type": "list_item", "list": "F1", "on": "updated", "column": "Col1", "equals": "Done"}`,
	} {
		definition := Definition{}
		reader := json.NewDecoder(strings.NewReader(`{"trigger": ` + trigger + `, "steps": ` + steps + `}`))
		reader.DisallowUnknownFields()
		if err := reader.Decode(&definition); err != nil {
			t.Fatalf("%s: %v", trigger, err)
		}
		if err := definition.Check(); err != nil {
			t.Fatalf("%s: %v", trigger, err)
		}
		say := definition.Steps[0]
		if buttons := say.Buttons(); len(buttons) != 2 || !buttons[0].Stays() || buttons[1].Stays() || !say.Stays() {
			t.Fatalf("the buttons: %+v", buttons)
		}
	}
}
