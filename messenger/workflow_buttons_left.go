package messenger

import (
	"context"
	"encoding/json"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// buttonsLeft has the runs that wait for a press from before they said where
// the messages of their buttons are, and until when they wait, say both: one
// whose buttons are all off, or whose messages were deleted, ends as one of now
// does. Once as the messenger starts; it says whether it was done.
func (engine *workflowEngine) buttonsLeft(ctx context.Context) bool {
	data := engine.web.service.Data()
	if data == nil {
		return false
	}
	runs, err := data.RunsUnplaced(ctx)
	if err != nil {
		return false
	}
	changes := []func(*store.Writer) error{}
	for _, run := range runs {
		state := runState{}
		if json.Unmarshal([]byte(run.State), &state) != nil {
			continue
		}
		at := state.stepOf(run.WaitingFor)
		if len(at.Buttons()) == 0 {
			continue
		}
		workflow, err := data.WorkflowByID(ctx, run.Workflow)
		if err != nil || workflow.Bot == 0 {
			continue
		}
		// A clock put back since wrote them earlier than the run began.
		places, err := data.ButtonsOf(ctx, workflow.Bot, run.ID, run.WaitingFor, time.Unix(run.StartedAt, 0).Add(-24*time.Hour))
		if err != nil {
			return false
		}
		if len(places) == 0 {
			changes = append(changes, func(writer *store.Writer) error {
				return writer.EndWaiting(run, "canceled", store.RunMessageGone, engine.web.now())
			})
			continue
		}
		state.Stands = []stand{}
		for _, place := range places {
			state.Stands = append(state.Stands, stand{place.Conversation, place.TS})
		}
		change, err := waitChanged(run, state, offAt(at, state.Vars, state.gone(at)), run.UpdatedAt)
		if err != nil {
			continue
		}
		changes = append(changes, change)
	}
	return changedTogether(ctx, data, changes) == nil
}
