package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// goingOut is a workflow as it is to run from now on: its definition as kept,
// what starts it as it happens, and when its schedule first does.
type goingOut struct {
	text    string
	watches []store.Watch
	next    int64
}

// goesOut is a definition as one is to publish it, who may and which lacks
// nothing.
func (w *web) goesOut(ctx context.Context, me caller, definition workflowdoc.Definition) (*goingOut, error) {
	if err := w.mayPublish(ctx, me); err != nil {
		return nil, err
	}
	if err := w.checked(ctx, me, definition); err != nil {
		bad := &workflowdoc.Bad{}
		if errors.As(err, &bad) {
			return nil, &slackapi.Error{Code: "invalid_workflow", Detail: bad.Step + ": " + bad.Code + " " + bad.Detail}
		}
		return nil, err
	}
	watches, next, err := w.watches(ctx, me, definition.Trigger)
	if err != nil {
		return nil, err
	}
	text, err := json.Marshal(definition)
	return &goingOut{text: string(text), watches: watches, next: next}, err
}

// newStart is a published workflow with what starts it as its draft now has
// it, its steps as they were published.
func (w *web) newStart(ctx context.Context, me caller, workflow store.Workflow) (*goingOut, error) {
	definition, err := restarted(workflow)
	if err != nil {
		return nil, err
	}
	return w.goesOut(ctx, me, definition)
}

func restarted(workflow store.Workflow) (workflowdoc.Definition, error) {
	definition, draft := workflowdoc.Definition{}, workflowdoc.Definition{}
	err := errors.Join(json.Unmarshal([]byte(workflow.Published), &definition), json.Unmarshal([]byte(workflow.Draft), &draft))
	definition.Trigger = draft.Trigger
	return definition, err
}

// startedAs is what a call that changes what starts a workflow publishes of it,
// nothing where it publishes nothing.
func startedAs(workflow store.Workflow, call *slackapi.Call) (workflowdoc.Definition, error) {
	draft, given, err := definitionArg(call)
	if err != nil || !given || workflow.Published == "" {
		return workflowdoc.Definition{}, err
	}
	workflow.Draft = draft
	return restarted(workflow)
}

// write publishes it, as the log says too.
func (out *goingOut) write(writer *store.Writer, me caller, workflow store.Workflow, at time.Time) error {
	if err := writer.PublishWorkflow(workflow, out.text, me.user.PK, out.watches, out.next, at); err != nil {
		return err
	}
	return auditWorkflow(writer, me, workflow, "workflow_v2_published", nil, at)
}

// workflowsPublish has a workflow run as it is now, started by what it
// says, its steps done as the caller from then on.
func (w *web) workflowsPublish(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, workflow, _, err := w.workflow(ctx, call, "manager")
	if err != nil {
		return nil, err
	}
	definition := workflowdoc.Definition{}
	if err := json.Unmarshal([]byte(workflow.Draft), &definition); err != nil {
		return nil, err
	}
	out, err := w.goesOut(ctx, me, definition)
	if err != nil {
		return nil, err
	}
	// As its draft is kept, to the letter: one no different has nothing left to publish.
	out.text = workflow.Draft
	now := w.now()
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := out.write(writer, me, workflow, now); err != nil {
			return err
		}
		// What starts it is fixed as it is first published (keepsStart): its
		// address is given out then.
		if definition.Trigger.Type != workflowdoc.Webhook || startFixed(workflow) {
			return nil
		}
		return auditHook(writer, me, workflow, false, now)
	}); err != nil {
		return nil, err
	}
	w.announceWorkflows(ctx, me)
	w.letIn(ctx, me, workflow, definition)
	// Published anew, its messages with its publisher stand among their apps; it is published without them too.
	if workflow.Published == "" {
		w.atHand(ctx, me, workflow.Bot)
	}
	// Its trigger's ID, which puts it in a channel's lists (workflows.featured.add, workflows.bookmarks.add) whatever starts it.
	published := workflowPublishedAnswer{TriggerID: workflow.Link}
	switch definition.Trigger.Type {
	case workflowdoc.Link:
		published.Link = Prefix + "shortcuts/" + workflow.Link
	case workflowdoc.Webhook:
		hook := w.hookPath(workflow)
		published.Webhook = &hook
	}
	if published.ShutOut, published.HeldBack, err = w.keptFrom(ctx, me, workflow.Bot, definition); err != nil {
		return nil, err
	}
	return slackapi.Answer(published), nil
}

// watches are what starts a workflow as it happens, as its publisher may
// watch it, and when its schedule first does.
func (w *web) watches(ctx context.Context, me caller, trigger workflowdoc.Trigger) ([]store.Watch, int64, error) {
	watches := []store.Watch{}
	switch trigger.Type {
	case workflowdoc.Schedule:
		next, err := trigger.Next(w.now())
		if err != nil || next.IsZero() {
			return nil, 0, &slackapi.Error{Code: "invalid_workflow", Detail: "the time has passed"}
		}
		return nil, next.Unix(), nil
	case workflowdoc.Reaction, workflowdoc.Keyword, workflowdoc.Joined:
		for _, id := range trigger.Channels {
			channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
			if err != nil || !channel.IsMember && channel.Kind != "public" {
				return nil, 0, errors.Join(found(err, "channel_not_found"), slackapi.Refuse("channel_not_found"))
			}
			watches = append(watches, store.Watch{Kind: trigger.Type, Target: channel.PK})
		}
	case workflowdoc.ListItem:
		open, err := w.listByID(ctx, me, trigger.List)
		if err != nil {
			return nil, 0, err
		}
		watches = append(watches, store.Watch{Kind: trigger.Type, Target: open.file.PK})
	}
	return watches, 0, nil
}
