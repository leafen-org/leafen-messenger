package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Who is told of the workflows that came in with a channel, and turns them off.
// All of them, who looks after the server, the workspace or the channel; one,
// who manages it. Nobody else, whoever brought them in among them once none of
// it is theirs any more: a workflow stopped is stopped for everyone. Turning one
// on is its managers' alone, as it runs as whoever does (openHeld).

// turner is who asks about them, as they stand in the channel's workspace now.
type turner struct {
	me caller
	// here is false for an administrator of the server who isn't in that
	// workspace, and is told no name of it.
	here bool
	// all is true for who may turn any of them off, and looksAfter for those of
	// them who look after the workspace or the channel, not the server alone.
	all, looksAfter bool
	// barred is true for one whom the workspace's settings let have none run.
	barred bool
}

// notTheirsCode is the code the server's own pages say no to anyone else by.
const notTheirsCode = "LEAFEN_BRING_IN_NOT_ALLOWED"

func notTheirs() error { return refuse(notTheirsCode, meant.MessengerBringInNotTheirs) }

// turnerOf finds who asks, a no for whoever is neither in the channel's
// workspace nor looks after the server.
func (w *web) turnerOf(ctx context.Context, by account.Identity, ref broughtRef) (turner, error) {
	data := w.service.Data()
	server := false
	if w.checks.Administrator != nil {
		var err error
		if server, err = w.checks.Administrator(ctx, by.UserID); err != nil {
			return turner{}, err
		}
	}
	me, err := w.standingAs(ctx, by)
	if err != nil && !isRefusal(err) {
		return turner{}, err
	}
	if err != nil {
		me = caller{data: data, account: by, itself: true}
	} else if at := slices.IndexFunc(me.places(), func(place store.Workspace) bool { return place.ID == ref.Workspace }); at >= 0 {
		who := turner{me: me.metIn(me.places()[at]), here: true}
		if who.looksAfter, err = w.administersHere(ctx, who.me, ref.Channel); err != nil {
			return turner{}, err
		}
		who.all = who.looksAfter || server
		if err = w.mayPublish(ctx, who.me); isRefusal(err) {
			who.barred, err = true, nil
		}
		return who, err
	}
	if !server {
		return turner{}, notTheirs()
	}
	places, err := data.Workspaces(ctx)
	if err != nil {
		return turner{}, err
	}
	at := slices.IndexFunc(places, func(place store.Workspace) bool { return place.ID == ref.Workspace })
	if at < 0 {
		return turner{}, refuse("team_not_found", meant.MessengerBringInNotTheirs) // Deleted, with all of it.
	}
	return turner{me: me.metIn(places[at]), all: true}, nil
}

// administersHere says whether someone looks after a workspace they are in, or a channel of it.
func (w *web) administersHere(ctx context.Context, me caller, channelID string) (bool, error) {
	places, whole, err := administered(ctx, me)
	if err != nil || whole || slices.Contains(places, me.workspace.ID) {
		return err == nil, err
	}
	channel, err := me.data.AnyChannel(ctx, me.user.PK, me.workspace.Org, channelID)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return w.mayManage(ctx, me, channel)
}

// manages says whether they manage a workflow that came in, by itself: nobody
// does one that is gone, nor from outside its workspace.
func (who turner) manages(ctx context.Context, one cameWorkflow) (bool, error) {
	if !who.here || one.itself == nil {
		return false, nil
	}
	role, err := who.me.data.WorkflowRole(ctx, *one.itself, who.me.user.PK)
	return role == "manager", err
}

// theirs says whether a workflow that came in is theirs to be told of and to
// turn off, those made of it with it.
func (who turner) theirs(ctx context.Context, one cameWorkflow) (bool, error) {
	if who.all {
		return true, nil
	}
	return who.manages(ctx, one)
}

// reads says whether they are told a workflow's name, and what it does: who
// looks after the server alone is of one they see here by themselves.
func (who turner) reads(ctx context.Context, workflow store.Workflow) (bool, error) {
	if who.looksAfter || !who.here {
		return who.looksAfter, nil
	}
	role, err := who.me.data.WorkflowRole(ctx, workflow, who.me.user.PK)
	return role == "manager" || role == "user" && workflow.Published != "", err
}

// cameWorkflow is a workflow that came in with a channel, as it stands: itself,
// nil once it is deleted, and all that runs as it came — it, and those made of it.
type cameWorkflow struct {
	id     string
	itself *store.Workflow
	runs   []store.Workflow
}

// gone says whether nothing of it is left to turn on or off.
func (one cameWorkflow) gone() bool { return one.itself == nil && len(one.runs) == 0 }

// asItCame says whether nobody changed what it does since.
func (one cameWorkflow) asItCame() bool {
	return didAs(one.itself.Draft) == store.BroughtOf(one.itself.Brought).Did
}

// cameChannel is a channel that came in, and the workflows it came with, in its order.
type cameChannel struct {
	channel   string
	workflows []cameWorkflow
}

// cameTo is what came with a channel, and who asks about it.
func (service *Service) cameTo(ctx context.Context, by account.Identity, id string, brought bringin.Brought) (*web, turner, cameChannel, error) {
	w, data, err := service.opened()
	if err != nil {
		return nil, turner{}, cameChannel{}, err
	}
	ref := broughtRef{}
	if err := json.Unmarshal(brought.Ref, &ref); err != nil {
		return nil, turner{}, cameChannel{}, err
	}
	who, err := w.turnerOf(ctx, by, ref)
	if err != nil {
		return nil, turner{}, cameChannel{}, err
	}
	came, err := data.WorkflowsBrought(ctx, broughtAs(id, brought.N))
	if err != nil {
		return nil, turner{}, cameChannel{}, err
	}
	stand := map[string]cameWorkflow{}
	for at, workflow := range came {
		as := store.BroughtOf(workflow.Brought)
		of := workflowIDComing(id, brought.N, as.Key)
		one := stand[of]
		if workflow.ID == of {
			one.itself = &came[at]
		}
		if workflow.Published != "" && didAs(workflow.Published) == as.Did {
			one.runs = append(one.runs, workflow)
		}
		stand[of] = one
	}
	all := cameChannel{channel: ref.Channel}
	for _, of := range ref.Workflows {
		one := stand[of]
		one.id = of
		all.workflows = append(all.workflows, one)
	}
	return w, who, all, nil
}

// unpublishAll has workflows run no more, as whoever asks turned them off.
func (w *web) unpublishAll(ctx context.Context, me caller, workflows []store.Workflow) error {
	if len(workflows) == 0 {
		return nil
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		for _, one := range workflows {
			if err := w.unpublish(writer, me, one); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	w.announceWorkflows(ctx, me)
	for _, one := range workflows {
		w.outOfHand(ctx, me, one)
	}
	return nil
}
