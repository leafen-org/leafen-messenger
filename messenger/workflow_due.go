package messenger

import (
	"context"
	"encoding/json"
	"time"

	"leafen.org/leafen/internal/clockback"
	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// due goes on with every run whose turn came: those a server left running,
// and those whose time to go on did; and starts the scheduled workflows.
func (engine *workflowEngine) due(ctx context.Context) {
	data := engine.web.service.Data()
	if data == nil {
		return
	}
	now := engine.web.now()
	if runs, err := data.RunsToDo(ctx, now, 200); err == nil {
		for _, run := range runs {
			engine.goOn(run.ID)
		}
	}
	workflows, err := data.DueWorkflows(ctx, now)
	if err != nil {
		return
	}
	for _, workflow := range workflows {
		definition := workflowdoc.Definition{}
		if json.Unmarshal([]byte(workflow.Published), &definition) != nil {
			continue
		}
		what := happening{how: workflowdoc.Schedule}
		next, given := engine.nextStart(ctx, data, workflow, definition, now)
		what.data = given
		at := int64(0)
		if !next.IsZero() {
			at = next.Unix()
		}
		before, err := engine.web.restoredPast(ctx, workflow.NextAt)
		if err != nil {
			continue
		}
		since, err := data.StartedSince(ctx, workflow.ID, workflowdoc.Schedule, workflow.NextAt)
		if err != nil {
			continue
		}
		if err := data.Write(ctx, func(writer *store.Writer) error { return writer.NextStart(workflow.ID, at) }); err != nil {
			continue
		}
		// One it started at already doesn't start it again: before the data came back from a backup
		// (restored_times.go), or late, by a clock that was right (clock_back.go).
		if before || !since.IsZero() && clockback.Passed(time.Unix(workflow.NextAt, 0), since, now) {
			continue
		}
		_, _ = engine.start(ctx, data, workflow, what)
	}
}

// nextStart is when a schedule starts a workflow next after a time, the zero
// time where it doesn't any more, and what an app's workflow is given as it does.
func (engine *workflowEngine) nextStart(ctx context.Context, data *store.Store, workflow store.Workflow, definition workflowdoc.Definition, after time.Time) (time.Time, map[string]any) {
	if definition.App != "" {
		return appDue(ctx, data, workflow, after)
	}
	next, err := definition.Trigger.Next(after)
	if err != nil {
		return time.Time{}, nil
	}
	return next, nil
}
