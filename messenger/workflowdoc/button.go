package workflowdoc

import (
	"slices"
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
	// it, none for anyone; Until the day it is off from, in Zone's time.
	Only  []string `json:"only,omitempty"`
	Until string   `json:"until,omitempty"`
	Zone  string   `json:"tz,omitempty"`
}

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

// Stays says whether any of a step's buttons does: a run at it waits on
// after every press.
func (step Step) Stays() bool { return slices.ContainsFunc(step.Buttons(), Button.Stays) }

// Off is when a button is off from, the zero time for one that never is.
func (button Button) Off() (time.Time, error) {
	if button.Until == "" {
		return time.Time{}, nil
	}
	zone, err := time.LoadLocation(button.Zone)
	if err != nil {
		return time.Time{}, err
	}
	return time.ParseInLocation(time.DateOnly, button.Until, zone)
}

// checkButtons says what a message's buttons can't: more than there may be,
// one for nobody, or one off from a day that is none.
func (step Step) checkButtons() error {
	if buttons := []Button{}; step.Input("buttons", &buttons) && len(buttons) > MostButtons {
		return bad(step.ID, "too_many_buttons", "at most %d", MostButtons)
	}
	for _, button := range step.Buttons() {
		if _, err := button.Off(); err != nil || button.Only != nil && len(button.Only) == 0 {
			return bad(step.ID, "missing_input", "buttons")
		}
	}
	return nil
}
