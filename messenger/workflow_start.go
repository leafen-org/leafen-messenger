package messenger

import (
	"cmp"
	"context"
	"encoding/json"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// startFixed is whether how a workflow starts is fixed: once a workflow has
// been published — taken back since, too — what starts it stays the kind it was
// published with; what that kind is told (its channels, its time, its emoji)
// may still change.
func startFixed(workflow store.Workflow) bool {
	return workflow.Published != "" || workflow.PublishedAt != 0
}

// keepsStart refuses a draft that would start a workflow whose start is
// fixed by another kind than the one its draft keeps — the kind it runs by,
// taken back or not (a draft changed so before this was kept goes on as it
// is, so its builder is never stuck).
func keepsStart(workflow store.Workflow, draft string) error {
	if !startFixed(workflow) {
		return nil
	}
	was, now := workflowdoc.Definition{}, workflowdoc.Definition{}
	_ = json.Unmarshal([]byte(workflow.Draft), &was)
	_ = json.Unmarshal([]byte(draft), &now)
	if now.Trigger.Type != was.Trigger.Type {
		return slackapi.Refuse("trigger_fixed")
	}
	return nil
}

// checked says what keeps a definition from being published: what it lacks,
// what its apps' steps do, a schedule that starts it no more, or a button off
// from a time gone by.
func (w *web) checked(ctx context.Context, me caller, definition workflowdoc.Definition) error {
	return cmp.Or(definition.Check(), w.checkAppSteps(ctx, me, definition), definition.Trigger.Passed(w.now()), definition.ButtonsPassed(w.now()))
}
