package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// tell tells those a run is with how it stands: the one its form waits for
// is given the form; who started it and who sent in the last form, that it
// waits, goes on or ended — never a form that is another's to fill in.
func (engine *workflowEngine) tell(ctx context.Context, data *store.Store, workflow store.Workflow, run store.Run, state runState) {
	object := runObject(workflow, run, state)
	if run.WaitingUser != 0 {
		engine.tellOf(ctx, data, workflow, object, run.WaitingUser)
	}
	object.Form = nil
	others := []int64{run.StartedBy}
	if state.Filler != "" {
		if filler, _, err := data.UserPK(ctx, state.Filler); err == nil {
			others = append(others, filler)
		}
	}
	engine.tellOf(ctx, data, workflow, object, slices.DeleteFunc(others, func(one int64) bool { return one == 0 || one == run.WaitingUser })...)
}

// tellOf tells people how a run stands, as their screens show it.
func (engine *workflowEngine) tellOf(ctx context.Context, data *store.Store, workflow store.Workflow, object runWire, people ...int64) {
	// Someone of another server is told through it.
	engine.web.tellOutsiders(ctx, data, object, people...)
	accounts, err := data.AccountsOf(ctx, people)
	if err != nil {
		return
	}
	to := []string{}
	for _, account := range accounts {
		to = append(to, account)
	}
	object.Image = runPicture(ctx, data, workflow)
	engine.web.live.Send(to, runTold(object))
}
