package workflowdoc

import (
	"slices"
	"strings"
	"time"
)

// Button is one of a message's buttons: pressed, the workflow goes on (into
// the branch that asks for it) or an address opens.
type Button struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Style string `json:"style,omitempty"`
	URL   string `json:"url,omitempty"`
	// Once is written as false for one that stays (Stays). A workflow from
	// before buttons stayed says nothing of it: its buttons go once pressed.
	Once *bool `json:"once,omitempty"`
	// Only are the people who alone may press it, by ID or as a value before
	// it, none for anyone.
	Only []string `json:"only,omitempty"`
	// Until is when it is off from: a day, from its beginning, or a day and a
	// time ("2026-03-01T15:04"), both in Zone's, or a value before it that is
	// one; or so many Days after that.
	Until string `json:"until,omitempty"`
	Days  int    `json:"days,omitempty"`
	Zone  string `json:"tz,omitempty"`
}

// MostOffDays is how many days after a time a button may be off from.
const MostOffDays = 999

// Stays says whether a button is there after a press, for the same person
// and any other to press again: each press goes on with a run of its own.
func (button Button) Stays() bool { return button.Once != nil && !*button.Once }

// Buttons are a message's that the workflow waits for: not those that only
// open an address.
func (step Step) Buttons() []Button {
	buttons := []Button{}
	step.Input("buttons", &buttons)
	return slices.DeleteFunc(buttons, func(button Button) bool { return button.URL != "" })
}

// Goes are the buttons, by ID, that a press of one takes away: all of them
// where the step says a press of any does (exclusive); else the one pressed,
// where it goes once pressed. A step from before it said which has all that go
// once pressed go together.
func (step Step) Goes(pressed Button) []string {
	exclusive := false
	said := step.Input("exclusive", &exclusive)
	goes := []string{}
	for _, one := range step.Buttons() {
		if exclusive || !pressed.Stays() && (one.ID == pressed.ID || !said && !one.Stays()) {
			goes = append(goes, one.ID)
		}
	}
	return goes
}

// Stays says whether any of a step's buttons is there after a press: a run at
// it waits on, and the press goes on with one of its own.
func (step Step) Stays() bool {
	buttons := step.Buttons()
	return slices.ContainsFunc(buttons, func(button Button) bool { return len(step.Goes(button)) < len(buttons) })
}

// Off is when a button is off from, the zero time for one that never is — or
// is off from a value that says no time.
func (button Button) Off(vars Vars) (time.Time, error) {
	if button.Until == "" {
		return time.Time{}, nil
	}
	zone, err := time.LoadLocation(button.Zone)
	if err != nil {
		return time.Time{}, err
	}
	from, err := vars.One(button.Until).Moment(zone)
	if err != nil || from.IsZero() {
		return time.Time{}, err
	}
	return from.AddDate(0, 0, button.Days), nil
}

// Moment is the time a value is — one of Unix seconds, or a day, with or
// without a time, in a zone's; the zero time for one that says nothing.
func (value Value) Moment(zone *time.Location) (time.Time, error) {
	if at, ok := value.Is.(float64); ok {
		return time.Unix(int64(at), 0).In(zone), nil
	}
	words := strings.TrimSpace(value.Words())
	if words == "" {
		return time.Time{}, nil
	}
	if at, err := time.ParseInLocation("2006-01-02T15:04", words, zone); err == nil {
		return at, nil
	}
	return time.ParseInLocation(time.DateOnly, words, zone)
}

// AllOff is when the last of a step's buttons is off from, but those gone; the
// zero time where one of them never is, or none is left.
func (step Step) AllOff(vars Vars, gone []string) time.Time {
	last := time.Time{}
	for _, button := range step.Buttons() {
		if slices.Contains(gone, button.ID) {
			continue
		}
		off, err := button.Off(vars)
		if err != nil || off.IsZero() {
			return time.Time{}
		}
		if off.After(last) {
			last = off
		}
	}
	return last
}

// Left says whether a step's buttons, but those gone, have one left that can
// be pressed at a time.
func (step Step) Left(vars Vars, gone []string, now time.Time) bool {
	return slices.ContainsFunc(step.Buttons(), func(button Button) bool {
		off, err := button.Off(vars)
		return !slices.Contains(gone, button.ID) && (err != nil || off.IsZero() || now.Before(off))
	})
}

// checkButtons says what a message's buttons can't: more than there may be,
// one without words, one for nobody, or one off from what is no time.
func (step Step) checkButtons() error {
	buttons := []Button{}
	if step.Input("buttons", &buttons); len(buttons) > MostButtons {
		return bad(step.ID, "too_many_buttons", "at most %d", MostButtons)
	}
	if slices.ContainsFunc(buttons, func(button Button) bool { return strings.TrimSpace(button.Label) == "" }) {
		return bad(step.ID, "missing_input", "buttons")
	}
	for _, button := range step.Buttons() {
		_, err := button.Off(nil)
		if err != nil || button.Only != nil && len(button.Only) == 0 || button.Days < 0 || button.Days > MostOffDays || button.Days != 0 && button.Until == "" {
			return bad(step.ID, "missing_input", "buttons")
		}
	}
	return nil
}

// ButtonsPassed says that a message has a button off from a time that has
// passed, which nobody could press however soon the workflow runs.
func (definition Definition) ButtonsPassed(now time.Time) error {
	var wrong error
	definition.Walk(func(step Step, _ []Step) {
		for _, button := range step.Buttons() {
			if off, err := button.Off(nil); wrong == nil && err == nil && !off.IsZero() && !now.Before(off) {
				wrong = bad(step.ID, "button_passed", "%s", button.Label)
			}
		}
	})
	return wrong
}
