package messenger

import (
	"context"
	"encoding/json"
	"errors"

	"leafen.org/leafen/leafen-messenger/messenger/ids"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// Workflows: made and published by whoever manages them, started by what their
// trigger says, run by the engine. The Web API has only the methods of a
// channel's featured workflows (workflows.featured.*); the others' names and
// shapes are ours, a channel's bookmarked ones' shaped as those
// (workflow_featured.go).
func (w *web) registerWorkflows(api *slackapi.API) {
	api.Handle(workflowsListMethod, reading(w.workflowsList))
	api.Handle(workflowsInfoMethod, reading(w.workflowsInfo))
	api.Handle(workflowsCreateMethod, changing(w.workflowsCreate))
	api.Handle(workflowsUpdateMethod, changing(w.workflowsUpdate))
	api.Handle(workflowsSetPhotoMethod, slackapi.Method{Authed: true, Effect: slackapi.Changing, MaxBody: photoMost + 1<<20, Run: w.workflowsPhoto})
	api.Handle(workflowsPublishMethod, changing(w.workflowsPublish))
	api.Handle(workflowsUnpublishMethod, changing(w.workflowsUnpublish))
	api.Handle(workflowsDuplicateMethod, changing(w.workflowsDuplicate))
	api.Handle(workflowsDeleteMethod, changing(w.workflowsDelete))
	api.Handle(workflowsRunsListMethod, reading(w.workflowsRuns))
	api.Handle(workflowsRunsWaitingMethod, reading(w.workflowsWaiting))
	api.Handle(workflowsRunsCancelMethod, changing(w.workflowsCancel))
	api.Handle(workflowsResponsesMethod, reading(w.workflowsResponses))
	api.Handle(workflowsTriggersTripMethod, changing(w.workflowsTrip))
	api.Handle(workflowsStepsSubmitMethod, changing(w.workflowsSubmit))
	api.Handle(workflowsStepsPressMethod, changing(w.workflowsPress))
	w.registerChannelWorkflows(api)
}

// workflow is the workflow a call names, refused to someone who may do less
// with it than asked ("manager", "user").
func (w *web) workflow(ctx context.Context, call *slackapi.Call, least string) (caller, store.Workflow, string, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, store.Workflow{}, "", err
	}
	workflow, role, err := w.workflowByID(ctx, me, arg(call, "workflow_id"))
	if err == nil && least == "manager" && role != "manager" {
		err = slackapi.Refuse("restricted_action")
	}
	return me, workflow, role, err
}

func (w *web) workflowByID(ctx context.Context, me caller, id string) (store.Workflow, string, error) {
	workflow, err := me.data.WorkflowByID(ctx, id)
	if err == nil && workflow.Workspace != me.workspace.ID {
		err = store.ErrNotFound
	}
	if err != nil {
		return workflow, "", found(err, "workflow_not_found")
	}
	if me.remote != "" {
		role, err := w.outsiderWorkflow(ctx, me, workflow)
		return workflow, role, err
	}
	role, err := me.data.WorkflowRole(ctx, workflow, me.user.PK)
	if err == nil && (role == "" || role == "user" && workflow.Published == "") {
		err = slackapi.Refuse("workflow_not_found")
	}
	return workflow, role, err
}

func (w *web) workflowsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	workflows, err := me.data.Workflows(ctx, me.workspace.ID, me.user.PK)
	if err != nil {
		return nil, err
	}
	makers := []int64{}
	for _, workflow := range workflows {
		makers = append(makers, workflow.CreatedBy, workflow.Bot)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, makers)
	if err != nil {
		return nil, err
	}
	objects := []workflowWire{}
	for _, workflow := range workflows {
		role, err := me.data.WorkflowRole(ctx, workflow, me.user.PK)
		if err != nil {
			return nil, err
		}
		object := workflowObject(workflow, role, people)
		object.Reacts = w.reactsHere(ctx, me, workflow)
		objects = append(objects, object)
	}
	return slackapi.Answer(workflowsListAnswer{Workflows: objects}), nil
}

// reactsHere is what starts a published workflow by a reaction, where the
// caller reads: a reaction there says it starts it. nil for any other start.
func (w *web) reactsHere(ctx context.Context, me caller, workflow store.Workflow) *workflowReactsWire {
	definition := workflowdoc.Definition{}
	if workflow.Published == "" || json.Unmarshal([]byte(workflow.Published), &definition) != nil || definition.Trigger.Type != workflowdoc.Reaction {
		return nil
	}
	reacts := workflowReactsWire{Emojis: definition.Trigger.Reacted(), Channels: []string{}, Once: definition.Trigger.Once}
	for _, id := range definition.Trigger.Channels {
		if channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id); err == nil && (channel.IsMember || channel.Kind == "public") {
			reacts.Channels = append(reacts.Channels, id)
		}
	}
	return &reacts
}

// workflowsInfo is a workflow as its card shows it and, for who manages it,
// as its builder does: what is being edited, who may do what with it.
func (w *web) workflowsInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	var workflow store.Workflow
	var role string
	if link := arg(call, "link"); link != "" {
		found, err := me.data.WorkflowByLink(ctx, link)
		if errors.Is(err, store.ErrNotFound) {
			return nil, slackapi.Refuse("workflow_not_found")
		} else if err != nil {
			return nil, err
		}
		workflow, role, err = w.workflowByID(ctx, me, found.ID)
		if err != nil {
			return nil, err
		}
	} else if workflow, role, err = w.workflowByID(ctx, me, arg(call, "workflow_id")); err != nil {
		return nil, err
	}
	managers, chosen, err := me.data.WorkflowPeople(ctx, workflow.ID)
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, append(append([]int64{workflow.CreatedBy, workflow.Bot}, managers...), chosen...))
	if err != nil {
		return nil, err
	}
	object := workflowObject(workflow, role, people)
	if role == "manager" {
		w.built(ctx, me, &object, workflow, people, managers, chosen)
	}
	return slackapi.Answer(workflowInfoAnswer{Workflow: object}), nil
}

// definitionArg reads a call's definition of a workflow: only its shape is
// checked, as one being made is kept before it is whole.
func definitionArg(call *slackapi.Call) (string, bool, error) {
	definition := workflowdoc.Definition{}
	given, err := structured(call, "definition", &definition)
	if err != nil || !given {
		return "", false, err
	}
	if definition.Steps == nil {
		definition.Steps = []workflowdoc.Step{}
	}
	kept, err := json.Marshal(definition)
	if err == nil && len(kept) > 1<<20 {
		err = slackapi.Refuse("too_large")
	}
	return string(kept), true, err
}

func (w *web) workflowsCreate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	if err := w.mayPublish(ctx, me); err != nil {
		return nil, err
	}
	draft, given, err := definitionArg(call)
	if err != nil {
		return nil, err
	}
	if !given {
		draft = `{"trigger":{},"steps":[]}`
	}
	title, about := arg(call, "title"), arg(call, "description")
	if !workflowdoc.Titled(title, about) {
		return nil, slackapi.Refuse("invalid_name")
	}
	workflow, err := w.newWorkflow(ctx, me, store.Workflow{Title: title, About: about, Draft: draft})
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(workflowMadeAnswer{WorkflowID: workflow.ID}), nil
}

func (w *web) newWorkflow(ctx context.Context, me caller, workflow store.Workflow) (store.Workflow, error) {
	var err error
	if workflow.ID, err = ids.Named("Wf", 10); err != nil {
		return workflow, err
	}
	if workflow.Link, err = ids.Named("Ft", 10); err != nil {
		return workflow, err
	}
	if workflow.Secret, err = hookSecret(me.data); err != nil {
		return workflow, err
	}
	workflow.Org, workflow.Workspace, workflow.CreatedBy, workflow.CreatedAt = me.workspace.Org, me.workspace.ID, me.user.PK, w.now().Unix()
	bot, err := ids.New(ids.User)
	if err != nil {
		return workflow, err
	}
	return workflow, me.data.Write(ctx, func(writer *store.Writer) error {
		if workflow.Bot, err = writer.NewBot(bot, workflow.Org, workflow.Title, w.now()); err != nil {
			return err
		}
		if err := writer.NewWorkflow(workflow); err != nil {
			return err
		}
		return auditWorkflow(writer, me, workflow, "workflow_created", nil, w.now())
	})
}

// workflowsUpdate keeps what a workflow's builder changed: its name, what
// it says of itself, its steps, and who manages, starts and
// copies it — or, alone, a new web request address (newHook). What runs
// stays as it was published.
func (w *web) workflowsUpdate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, workflow, _, err := w.workflow(ctx, call, "manager")
	if err != nil {
		return nil, err
	}
	if flag(call, "new_webhook") {
		return w.newHook(ctx, me, workflow)
	}
	draft, given, err := definitionArg(call)
	if err != nil {
		return nil, err
	}
	// What starts one that is published goes out with the change where it is asked to, its steps waiting to be
	// published: one taken back meanwhile keeps it in its draft alone.
	out := (*goingOut)(nil)
	if given {
		if err := keepsStart(workflow, draft); err != nil {
			return nil, err
		}
		workflow.Draft = draft
		if flag(call, "publish_trigger") && workflow.Published != "" {
			if out, err = w.newStart(ctx, me, workflow); err != nil {
				return nil, err
			}
		}
	}
	for name, field := range map[string]*string{"title": &workflow.Title, "description": &workflow.About} {
		if _, there := call.Args[name]; there {
			*field = arg(call, name)
		}
	}
	if !workflowdoc.Titled(workflow.Title, workflow.About) {
		return nil, slackapi.Refuse("invalid_name")
	}
	was := workflow.Usable
	if usable := arg(call, "usable"); usable != "" {
		if usable != "everyone" && usable != "managers" && usable != "chosen" {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		workflow.Usable = usable
	}
	if copyable := arg(call, "copyable"); copyable != "" {
		if copyable != "everyone" && copyable != "managers" {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		workflow.Copyable = copyable
	}
	managers, chosen, err := me.data.WorkflowPeople(ctx, workflow.ID)
	if err != nil {
		return nil, err
	}
	before := chosen
	_, withManagers := call.Args["managers"]
	_, withChosen := call.Args["chosen"]
	for name, list := range map[string]*[]int64{"managers": &managers, "chosen": &chosen} {
		if _, there := call.Args[name]; !there {
			continue
		}
		given, err := names(call, name)
		if err != nil {
			return nil, err
		}
		people, err := w.groupPeople(ctx, me.metIn(me.workspace), given)
		if err != nil {
			return nil, err
		}
		*list = nil
		for _, person := range people {
			*list = append(*list, person.PK)
		}
	}
	if len(managers) == 0 {
		return nil, slackapi.Refuse("no_managers")
	}
	// Whom it was and is for as the log keeps it, by name: those chosen before stay chosen while it is for everyone, so
	// it may be theirs again with none of them added (workflowPeople).
	whoWas := startedBy(was, store.Reach{Users: w.workflowPeopleIDs(ctx, me, before)})
	whoIs := startedBy(workflow.Usable, store.Reach{Users: w.workflowPeopleIDs(ctx, me, chosen)})
	names := w.namesOf(ctx, me, whoWas, whoIs)
	workflow.UpdatedBy, workflow.UpdatedAt = me.user.PK, w.now().Unix()
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if withManagers || withChosen {
			if err := w.workflowPeople(writer, me, workflow, managers, chosen); err != nil {
				return err
			}
		}
		if err := writer.NameBot(workflow.Bot, workflow.Org, workflow.Title, w.now()); err != nil {
			return err
		}
		// Whether connected organizations find and run it.
		if _, there := call.Args["outside"]; there {
			if err := writer.SetWorkflowOutside(workflow.ID, flag(call, "outside")); err != nil {
				return err
			}
		}
		if workflow.Usable != was {
			said := map[string]any{"previous_value": names(whoWas), "new_value": names(whoIs)}
			if err := auditWorkflow(writer, me, workflow, "workflow_trigger_permission_set", said, w.now()); err != nil {
				return err
			}
		}
		if err := writer.SaveWorkflow(workflow); err != nil || out == nil {
			return err
		}
		return out.write(writer, me, workflow, w.now())
	}); err != nil {
		return nil, err
	}
	if _, err := w.personChanged(ctx, me, workflow.Bot); err != nil {
		return nil, err
	}
	if out != nil {
		workflow.Published = out.text
		w.announceWorkflows(ctx, me)
		going := workflowdoc.Definition{}
		_ = json.Unmarshal([]byte(out.text), &going)
		w.letIn(ctx, me, workflow, going)
	}
	definition := workflowdoc.Definition{}
	_ = json.Unmarshal([]byte(workflow.Draft), &definition)
	shut, held, err := w.keptFrom(ctx, me, workflow.Bot, definition)
	return slackapi.Answer(workflowCheckedAnswer{Changes: changesOf(workflow), Problem: problem(w.checked(ctx, me, definition)), ShutOut: shut, HeldBack: held}), err
}

// workflowsPhoto gives a workflow its picture.
func (w *web) workflowsPhoto(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, workflow, _, err := w.workflow(ctx, call, "manager")
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{workflow.Bot})
	if err != nil {
		return nil, err
	}
	return w.putPhoto(ctx, me, store.User{PK: workflow.Bot, ID: people[workflow.Bot].ID}, call)
}

// announceWorkflows tells a workspace that the workflows one may start
// changed.
func (w *web) announceWorkflows(ctx context.Context, me caller) {
	w.sendToWorkspace(ctx, me, realtime.Event(slackapi.Fields(workflowsChangedEventWire{Type: workflowsChangedEvent})))
}

func (w *web) workflowsUnpublish(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, workflow, _, err := w.workflow(ctx, call, "manager")
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return w.unpublish(writer, me, workflow) }); err != nil {
		return nil, err
	}
	w.announceWorkflows(ctx, me)
	w.outOfHand(ctx, me, workflow)
	return slackapi.Result{}, nil
}

func (w *web) workflowsDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, workflow, _, err := w.workflow(ctx, call, "manager")
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return w.deleteWorkflow(writer, me, workflow) }); err != nil {
		return nil, err
	}
	w.announceWorkflows(ctx, me)
	w.outOfHand(ctx, me, workflow)
	return slackapi.Result{}, nil
}
