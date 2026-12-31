package messenger

import (
	"context"
	"encoding/json"
	"time"

	"leafen.org/leafen/internal/clockback"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What waits in the messenger for a while, rather than for a time someone
// chose — a workflow at a step that waits a day, an event an app is told again
// in a minute —, waits by the clock too, and one that ran ahead and was put
// back left it waiting for as long as the clock had been ahead. A run waits its
// step's time anew, from the minute the clock was put back; an event goes now;
// and so does the look at who is outside their hours.
//
// A clock that was behind for longer than is waited has the runs wait anew too,
// from days before the one it is. Each keeps the wait it had, and takes it up
// again as the clock is put right: else it went on that many days early.

// waited is a wait that was begun anew, as it was: until when, and since when.
type waited struct {
	Due   int64 `json:"due"`
	Begun int64 `json:"begun"`
}

// waitsBroughtBack are the changes that bring what waits back, from a moment on.
func (w *web) waitsBroughtBack(ctx context.Context, data *store.Store, from, now time.Time) ([]func(*store.Writer) error, error) {
	changes := []func(*store.Writer) error{func(writer *store.Writer) error { return longestWaits(writer, now) }}
	runs, err := data.RunsWaitingAfter(ctx, now.Add(clockback.Slack))
	if err != nil {
		return nil, err
	}
	for _, run := range runs {
		// One that began to wait by a clock that was right waits for the right time.
		if !clockback.Ahead(time.Unix(run.UpdatedAt, 0), now) {
			continue
		}
		state := runState{}
		if json.Unmarshal([]byte(run.State), &state) != nil {
			continue
		}
		due := w.workflows.waitsAnew(ctx, data, run, &state, from)
		if due == 0 || due >= run.DueAt {
			continue
		}
		state.Waited = &waited{Due: run.DueAt, Begun: run.UpdatedAt}
		change, err := waitChanged(run, state, due, from.Unix())
		if err != nil {
			return nil, err
		}
		changes = append(changes, change)
	}
	return changes, nil
}

// waitsPutRight has the runs whose wait a clock that was behind had begin anew
// wait as they did, once it is put right (clockback.Watch.PutOn).
func (w *web) waitsPutRight(ctx context.Context, data *store.Store, now time.Time) error {
	runs, err := data.RunsWaitingAfter(ctx, time.Unix(0, 0))
	if err != nil {
		return err
	}
	changes := []func(*store.Writer) error{}
	for _, run := range runs {
		state := runState{}
		if json.Unmarshal([]byte(run.State), &state) != nil || state.Waited == nil || clockback.Ahead(time.Unix(state.Waited.Begun, 0), now) {
			continue
		}
		had := *state.Waited
		state.Waited = nil
		change, err := waitChanged(run, state, had.Due, had.Begun)
		if err != nil {
			return err
		}
		changes = append(changes, change)
	}
	return changedTogether(ctx, data, changes)
}

// waitChanged is the change that has a run where it waits do so until and since other moments.
func waitChanged(run store.Run, state runState, due, begun int64) (func(*store.Writer) error, error) {
	kept, err := json.Marshal(state)
	if err != nil {
		return nil, err
	}
	since := run.UpdatedAt
	run.State, run.DueAt, run.UpdatedAt = string(kept), due, begun
	return func(writer *store.Writer) error { return writer.WaitAnew(run, since) }, nil
}

// changedTogether makes changes in one write, none where there are none.
func changedTogether(ctx context.Context, data *store.Store, changes []func(*store.Writer) error) error {
	if len(changes) == 0 {
		return nil
	}
	return data.Write(ctx, func(writer *store.Writer) error {
		for _, change := range changes {
			if err := change(writer); err != nil {
				return err
			}
		}
		return nil
	})
}

// longestWaits has the events to be told apps, and the people looked at, that
// wait longer than they do between two times wait no more.
func longestWaits(writer *store.Writer, now time.Time) error {
	ahead := now.Add(clockback.Slack)
	for tries := range len(retries) + 2 {
		longest := time.Duration(0)
		if tries > 0 {
			longest = retryAfter(tries-1, true)
		}
		if err := writer.TellNow(tries, tries > len(retries), ahead.Add(longest), now); err != nil {
			return err
		}
	}
	return writer.OffHoursLookedAfter(ahead.Add(offHoursLook))
}

// waitsAnew is when a run goes on whose wait begins at a moment, 0 where that
// can't be told.
func (engine *workflowEngine) waitsAnew(ctx context.Context, data *store.Store, run store.Run, state *runState, from time.Time) int64 {
	step := state.stepOf(run.WaitingFor)
	if len(step.Buttons()) > 0 {
		// A button is off from a time that was named, or so many days after one.
		return 0
	}
	if step.Type != "delay" {
		// An app's: so long, whenever it begins.
		return from.Unix() + run.DueAt - run.UpdatedAt
	}
	// Weekdays are other days from another day on, and a time that was named stays.
	workflow, err := data.WorkflowByID(ctx, run.Workflow)
	if err != nil {
		return 0
	}
	turn, err := engine.turn(ctx, data, workflow, &run, state)
	if err != nil {
		return 0
	}
	wait, err := turn.delay(step, from)
	if err != nil {
		return 0
	}
	return wait.due
}
