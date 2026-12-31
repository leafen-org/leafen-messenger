package messenger

import (
	"slices"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// stepLog is what a run keeps of a step it did.
type stepLog struct {
	Step string `json:"step"`
	At   int64  `json:"at"`
	// Pressed is the button that was pressed in the step's message, by its
	// words, PressedBy who did, by ID, and PressedAt when.
	Pressed   string `json:"pressed,omitempty"`
	PressedBy string `json:"pressed_by,omitempty"`
	PressedAt int64  `json:"pressed_at,omitempty"`
	// Ended is when what the step waited for came.
	Ended int64 `json:"ended,omitempty"`
	// Channel is where its message went; Into, which of a branch step's ways
	// the run went by, "" for none; Times, how often a repeat goes round.
	Channel string  `json:"channel,omitempty"`
	Into    *string `json:"into,omitempty"`
	Times   *int    `json:"times,omitempty"`
}

// did keeps in a run's log a step it just did, with what tells one time of it
// from another.
func (state *runState) did(step workflowdoc.Step, began int64) {
	one := stepLog{Step: step.ID, At: began}
	in := frame{}
	if last := len(state.At) - 1; last >= 0 {
		in = state.At[last]
	}
	switch step.Type {
	case "send_channel", "reply":
		message, _ := state.Vars[step.ID+".message"].Is.(map[string]any)
		one.Channel, _ = message["channel"].(string)
	case "branch":
		into := ""
		if slices.ContainsFunc(step.Branches, func(branch workflowdoc.Branch) bool { return branch.ID == in.Block }) {
			into = in.Block
		}
		one.Into = &into
	case "repeat":
		times := 0
		if in.Block == step.ID {
			times = len(in.Over)
		}
		one.Times = &times
	}
	state.Log = append(state.Log, one)
}

// came says what a step waited for came: for the steps after it, and in the
// run's log.
func (state *runState) came(step string, now time.Time) {
	state.Vars[step+".ended"] = workflowdoc.Value{Type: workflowdoc.Time, Is: float64(now.Unix())}
	if last := len(state.Log) - 1; last >= 0 && state.Log[last].Step == step {
		state.Log[last].Ended = now.Unix()
	}
}

// logShown is what a run did, as its log shows it: each step as it was then,
// by its kind — a form by its title too, a branch step by the way it went —,
// and when.
func (state runState) logShown() []runLogLineWire {
	steps := map[string]workflowdoc.Step{}
	state.Definition.Walk(func(step workflowdoc.Step, _ []workflowdoc.Step) { steps[step.ID] = step })
	log := []runLogLineWire{}
	for _, one := range state.Log {
		done := runLogLineWire{Step: one.Step, At: one.At, Pressed: one.Pressed, PressedAt: one.PressedAt, Ended: one.Ended, Channel: one.Channel, Times: one.Times}
		if step, ok := steps[one.Step]; ok {
			done.Type = step.Type
			if step.Type == "form" {
				title := state.formTitle(step)
				done.Title = &title
			}
			if one.Into != nil {
				at := slices.IndexFunc(step.Branches, func(branch workflowdoc.Branch) bool { return branch.ID == *one.Into })
				done.Branch = &at
				if at >= 0 {
					done.Title = &step.Branches[at].Name
				}
			}
		}
		log = append(log, done)
	}
	return log
}

// presses are the presses of a button a run went on with: every one in the log
// of one that something started; of one a press split off, that and those since.
func (state runState) presses(run store.Run, starter string) []runPressWire {
	presses := []runPressWire{}
	for _, one := range state.Log {
		if one.Pressed == "" || run.Source != "" && one.PressedAt < run.StartedAt {
			continue
		}
		who := one.PressedBy
		if who == "" && run.Source != "" {
			who = starter
		} else if ids := state.Vars[one.Step+".user"].IDs(); who == "" && len(ids) > 0 {
			who = ids[0]
		}
		presses = append(presses, runPressWire{At: one.PressedAt, Label: one.Pressed, User: who})
	}
	return presses
}
