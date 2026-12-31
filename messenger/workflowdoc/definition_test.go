package workflowdoc

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TestNext walks schedules over a month's end, a weekend and the night a
// zone's clocks change.
func TestNext(t *testing.T) {
	at := func(zone, text string) time.Time {
		where, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		when, err := time.ParseInLocation("2006-01-02T15:04", text, where)
		if err != nil {
			t.Fatal(err)
		}
		return when
	}
	const seoul, york = "Asia/Seoul", "America/New_York"
	for _, one := range []struct {
		trigger     Trigger
		after, next string
	}{
		{Trigger{Start: "2026-12-14T08:00", Zone: seoul}, "2026-12-13T10:00", "2026-12-14T08:00"},
		{Trigger{Start: "2026-12-14T08:00", Zone: seoul}, "2026-12-14T08:00", ""},
		{Trigger{Start: "2026-12-14T08:00", Zone: seoul, Every: "daily"}, "2026-12-20T08:00", "2026-12-21T08:00"},
		{Trigger{Start: "2026-12-14T08:00", Zone: seoul, Every: "weekdays"}, "2026-12-18T09:00", "2026-12-21T08:00"},
		{Trigger{Start: "2026-12-14T08:00", Zone: seoul, Every: "weekly", Days: []string{"tue", "thu"}}, "2026-12-15T08:00", "2026-12-17T08:00"},
		{Trigger{Start: "2026-12-31T08:00", Zone: seoul, Every: "monthly"}, "2027-01-31T08:00", "2027-02-28T08:00"},
		{Trigger{Start: "2026-12-14T08:00", Zone: seoul, Every: "yearly"}, "2026-12-14T08:00", "2027-12-14T08:00"},
		{Trigger{Start: "2028-02-29T09:00", Zone: seoul, Every: "yearly"}, "2028-02-29T09:00", "2029-02-28T09:00"},
		{Trigger{Start: "2028-02-29T09:00", Zone: seoul, Every: "yearly"}, "2031-02-28T09:00", "2032-02-29T09:00"},
		{Trigger{Start: "2026-03-01T08:00", Zone: york, Every: "daily"}, "2026-03-07T09:00", "2026-03-08T08:00"},
		// Every so many of them, from the week, month or year of the first.
		{Trigger{Start: "2026-12-14T08:00", Zone: seoul, Every: "daily", Again: Again{Interval: 3}}, "2027-03-01T08:00", "2027-03-02T08:00"},
		{Trigger{Start: "2026-12-16T08:00", Zone: seoul, Every: "weekly", Days: []string{"mon", "wed"}, Again: Again{Interval: 2}}, "2026-12-16T08:00", "2026-12-28T08:00"},
		{Trigger{Start: "2026-12-31T08:00", Zone: seoul, Every: "monthly", Again: Again{Interval: 2}}, "2026-12-31T08:00", "2027-02-28T08:00"},
		{Trigger{Start: "2028-02-29T09:00", Zone: seoul, Every: "yearly", Again: Again{Interval: 4}}, "2028-03-01T09:00", "2032-02-29T09:00"},
		// A month's third Friday, and its last Saturday, the fourth or the fifth.
		{Trigger{Start: "2026-12-18T08:00", Zone: seoul, Every: "monthly", Again: Again{Week: 3}}, "2026-12-18T08:00", "2027-01-15T08:00"},
		{Trigger{Start: "2026-12-26T08:00", Zone: seoul, Every: "monthly", Again: Again{Week: -1}}, "2026-12-26T08:00", "2027-01-30T08:00"},
		{Trigger{Start: "2026-12-26T08:00", Zone: seoul, Every: "monthly", Again: Again{Week: 4}}, "2026-12-26T08:00", "2027-01-23T08:00"},
		// Its last day is one of them, and so is the first of those counted.
		{Trigger{Start: "2026-12-14T08:00", Zone: seoul, Every: "daily", Again: Again{Until: "2026-12-16"}}, "2026-12-15T09:00", "2026-12-16T08:00"},
		{Trigger{Start: "2026-12-14T08:00", Zone: seoul, Every: "daily", Again: Again{Until: "2026-12-16"}}, "2026-12-16T08:00", ""},
		{Trigger{Start: "2026-12-14T08:00", Zone: seoul, Every: "weekdays", Again: Again{Times: 6}}, "2026-12-18T08:00", "2026-12-21T08:00"},
		{Trigger{Start: "2026-12-14T08:00", Zone: seoul, Every: "weekdays", Again: Again{Times: 6}}, "2026-12-21T08:00", ""},
		// A clock the zone's own change passes over is the one before it, that day alone.
		{Trigger{Start: "2026-03-01T02:30", Zone: york, Every: "weekly"}, "2026-03-07T09:00", "2026-03-08T01:30"},
		{Trigger{Start: "2026-03-01T02:30", Zone: york, Every: "weekly"}, "2026-03-09T09:00", "2026-03-15T02:30"},
	} {
		next, err := one.trigger.Next(at(one.trigger.Zone, one.after))
		if err != nil {
			t.Fatalf("%+v: %v", one.trigger, err)
		}
		if one.next == "" {
			if !next.IsZero() {
				t.Errorf("%+v starts again at %s", one.trigger, next)
			}
			continue
		}
		if !next.Equal(at(one.trigger.Zone, one.next)) {
			t.Errorf("%+v after %s: %s, not %s", one.trigger, one.after, next, one.next)
		}
	}
}

func TestCheck(t *testing.T) {
	read := func(text string) Definition {
		definition := Definition{}
		if err := json.Unmarshal([]byte(text), &definition); err != nil {
			t.Fatal(err)
		}
		return definition
	}
	form := `{"id":"f","type":"form","inputs":{"title":"T","questions":[{"id":"q","label":"Q","type":"short"}]}}`
	for text, want := range map[string]string{
		`{"trigger":{},"steps":[]}`:                                                                      "no_trigger",
		`{"trigger":{"type":"link"},"steps":[]}`:                                                         "no_steps",
		`{"trigger":{"type":"link"},"steps":[` + form + `]}`:                                             "",
		`{"trigger":{"type":"joined","channels":["C1"]},"steps":[` + form + `]}`:                         "nobody_to_ask",
		`{"trigger":{"type":"link"},"steps":[{"id":"s","type":"send_channel","inputs":{"channel":""}}]}`: "missing_input",
		`{"trigger":{"type":"link"},"steps":[{"id":"s","type":"delay","inputs":{"seconds":"5"}},{"id":"s","type":"delay","inputs":{"seconds":"5"}}]}`: "invalid_step",
		`{"trigger":{"type":"link"},"steps":[{"id":"r","type":"repeat","inputs":{"times":"250"},"steps":[` + form + `]}]}`:                            "too_many_items",
		`{"trigger":{"type":"link"},"steps":[{"id":"r","type":"repeat","inputs":{"times":"100"},"steps":[` + form + `]}]}`:                            "",
	} {
		err, got := read(text).Check(), ""
		if err != nil {
			got = err.(*Bad).Code
		}
		if got != want {
			t.Errorf("%s: %q, not %q", text, got, want)
		}
	}
}

func TestValues(t *testing.T) {
	vars := Vars{"trigger.user": {Type: User, Is: "U1"}, "ask.size": {Type: Text, Is: "Big"}, "ask.tags": {Type: Texts, Is: []any{"a", "b"}}, "n.n": {Type: Number, Is: 12.0}, "n.below": {Type: Number, Is: -2.5}}
	if got := vars.Fill("{{ask.size}} {{n.n}} {{ask.tags}} {{gone.x}}."); got != "Big 12 a, b ." {
		t.Errorf("filled: %q", got)
	}
	if got := vars.One("{{trigger.user}}"); got.Type != User || got.IDs()[0] != "U1" {
		t.Errorf("a whole value: %v", got)
	}
	for _, one := range []struct {
		condition Condition
		holds     bool
	}{
		{Condition{"ask.size", "is", "big"}, true}, {Condition{"ask.size", "is_not", "Big"}, false},
		{Condition{"ask.tags", "contains", "b"}, true}, {Condition{"gone.x", "is_empty", ""}, true},
		{Condition{"n.n", "greater", "9"}, true},
		// That number too, by its size: "12" is not less than "9", nor -2.5 more than -2.
		{Condition{"n.n", "at_least", "12"}, true}, {Condition{"n.n", "at_least", "12.01"}, false}, {Condition{"n.n", "at_least", "9"}, true},
		{Condition{"n.n", "at_most", "12.0"}, true}, {Condition{"n.n", "at_most", "9"}, false}, {Condition{"n.n", "at_most", "100"}, true},
		{Condition{"n.below", "at_least", "-2.5"}, true}, {Condition{"n.below", "at_least", "-2"}, false}, {Condition{"n.below", "at_most", "-2"}, true},
		{Condition{"n.n", "at_least", "{{n.below}}"}, true}, {Condition{"n.n", "at_most", "{{n.below}}"}, false},
		// An answer left empty, and one that is no number, is neither.
		{Condition{"gone.x", "at_most", "3"}, false}, {Condition{"gone.x", "at_least", "3"}, false}, {Condition{"ask.size", "at_most", "3"}, false},
		// One made before asks a number for a part of it as it did.
		{Condition{"n.n", "contains", "2"}, true},
	} {
		if got := one.condition.Holds(vars); got != one.holds {
			t.Errorf("%+v: %v", one.condition, got)
		}
	}
	raw, err := vars.FillBlocks(json.RawMessage(`[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"text","text":"Hi {{trigger.user}}!"}]}]}]`), Shape{})
	if err != nil {
		t.Fatal(err)
	}
	var blocks []any
	if err := json.Unmarshal(raw, &blocks); err != nil {
		t.Fatal(err)
	}
	parts := blocks[0].(map[string]any)["elements"].([]any)[0].(map[string]any)["elements"].([]any)
	if len(parts) != 3 || parts[1].(map[string]any)["user_id"] != "U1" {
		t.Errorf("the blocks: %s", raw)
	}
}

// TestTextNames has what an app or a message names in plain words — a
// person, a channel, an address — named in the message those words go into,
// and leaves what the workflow's maker wrote as it is.
func TestTextNames(t *testing.T) {
	vars := Vars{"app.greeting": {Type: Text, Is: "Hi <@U1>, see <#C2|plans> &amp; <https://a.test/x|this>"}}
	raw, err := vars.FillBlocks(json.RawMessage(`[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"text","text":"<@U9> {{app.greeting}}"}]}]}]`), Shape{})
	if err != nil {
		t.Fatal(err)
	}
	const want = `[{"elements":[{"elements":[{"text":"<@U9> ","type":"text"},{"text":"Hi ","type":"text"},{"type":"user","user_id":"U1"},{"text":", see ","type":"text"},` +
		`{"channel_id":"C2","type":"channel"},{"text":" & ","type":"text"},{"text":"this","type":"link","url":"https://a.test/x"}],"type":"rich_text_section"}],"type":"rich_text"}]`
	got := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">", `\u0026`, "&").Replace(string(raw))
	if got != want {
		t.Fatalf("got %s", got)
	}
}

// Weekdays after a moment are the same time of day with Saturdays and Sundays
// not counted, over a change of the clocks too.
func TestAfterWeekdays(t *testing.T) {
	york, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range []struct {
		from string
		days int
		want string
	}{
		{"2027-03-01T09:30", 1, "2027-03-02T09:30"},  // Monday to Tuesday
		{"2027-03-05T09:30", 1, "2027-03-08T09:30"},  // Friday to Monday
		{"2027-03-06T09:30", 1, "2027-03-08T09:30"},  // Saturday to Monday
		{"2027-03-07T09:30", 5, "2027-03-12T09:30"},  // Sunday to Friday
		{"2027-03-10T09:30", 10, "2027-03-24T09:30"}, // two weeks, the clocks put on between
	} {
		from, err := time.ParseInLocation("2006-01-02T15:04", one.from, york)
		if err != nil {
			t.Fatal(err)
		}
		if got := AfterWeekdays(from, one.days).Format("2006-01-02T15:04"); got != one.want {
			t.Errorf("%s and %d weekdays: %s, want %s", one.from, one.days, got, one.want)
		}
	}
}
