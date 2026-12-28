package messenger

import (
	"context"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// What a workflow's steps are refused, known before it runs. A step does what
// whoever published the workflow may do by hand, and is judged as it is done, by
// the same rules (caller.step); here they are asked beforehand of what a workflow
// is known to do, for whoever publishes it to be told where it is to stop and
// whom to ask.

// stepDoing is what a step does that a rule may keep from someone: the method
// that does it by hand, whose rules stand in front of it, the channel's own rule
// of it (mayAct), and what is asked where it is done.
type stepDoing struct {
	method, act string
	asked       func(w *web, ctx context.Context, me caller, step workflowdoc.Step) error
}

func asksPublic(w *web, ctx context.Context, me caller, step workflowdoc.Step) error {
	if step.Word("private") == "true" {
		return nil
	}
	return w.accountMay(ctx, me, "create_public_channel")
}

func asksGroups(w *web, ctx context.Context, me caller, _ workflowdoc.Step) error {
	self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return err
	}
	return w.allowed(ctx, me, isAdmin(self.Role), func(set rules) string { return set.Groups })
}

var stepDoings = map[string]stepDoing{
	"channel_create":  {method: conversationsCreateMethod, asked: asksPublic},
	"channel_archive": {method: conversationsArchiveMethod, act: "can_archive"},
	"channel_restore": {method: conversationsUnarchiveMethod},
	"channel_topic":   {method: conversationsSetTopicMethod, act: "can_set_topic"},
	"channel_add":     {method: conversationsInviteMethod, act: addsPeople},
	"group_create":    {method: usergroupsCreateMethod, asked: asksGroups},
	"group_add":       {method: usergroupsUsersUpdateMethod, asked: asksGroups},
	"group_remove":    {method: usergroupsUsersUpdateMethod, asked: asksGroups},
	"canvas_create":   {method: canvasesCreateMethod},
	"canvas_copy":     {method: canvasesCopyMethod},
	"canvas_tab":      {method: conversationsTabsAddMethod, act: "can_change_tabs"},
	"list_copy":       {method: slackListsCreateMethod},
	// An app's workflows do some of them in its own words.
	slackStep + "archive_channel":        {method: conversationsArchiveMethod, act: "can_archive"},
	slackStep + "update_channel_topic":   {method: conversationsSetTopicMethod, act: "can_set_topic"},
	slackStep + "invite_user_to_channel": {method: conversationsInviteMethod, act: addsPeople},
	slackStep + "add_bookmark":           {method: bookmarksAddMethod, act: "can_change_tabs"},
}

// Why a step is held back (workflowHeldBackWire).
const (
	// heldInChannel: by the channel's rules, which who manages it may change.
	heldInChannel = "channel"
	// heldHere: by what the workspace has whoever publishes it do.
	heldHere = "workspace"
	// heldFromPeople: from someone they may write nothing to.
	heldFromPeople = "people"
	// heldCalls: the message goes, its @channel, @here or @everyone as words.
	heldCalls = "calls"
)

// as is who a workflow's steps are done as, published by someone: judged as
// they are (caller.step), with nothing of the app they may publish it by.
func (me caller) publishing(bot store.User) caller {
	as := caller{data: me.data, itself: true, step: bot, user: me.user, workspace: me.workspace}
	as.account.UserID, as.account.Name, as.account.Email = me.account.UserID, me.account.Name, me.account.Email
	return as
}

// heldBack are the steps of a workflow that do less than they say, done as
// someone who publishes it: those it would stop at, and the messages that would
// call nobody. Each once, for each channel. What comes of its values — a channel
// someone picks in a form — is known only as it runs.
func (w *web) heldBack(ctx context.Context, as caller, definition workflowdoc.Definition) ([]workflowHeldBackWire, error) {
	var held []workflowHeldBackWire
	var failed error
	definition.Placed(func(step workflowdoc.Step, places func(input string) []string) {
		if failed != nil {
			return
		}
		one, err := w.stepHeld(ctx, as, step, places)
		if err != nil {
			failed = err
			return
		}
		for _, new := range one {
			if !slices.ContainsFunc(held, func(had workflowHeldBackWire) bool {
				return had.Step == new.Step && had.Why == new.Why && had.Channel == new.Channel
			}) {
				held = append(held, new)
			}
		}
	})
	return held, failed
}

// takesOver says whether someone who publishes a workflow again as it is has it
// go on where it stops now: whoever published it left, or is held back at more of
// its steps than they are (held), or a channel it writes in keeps it from posting
// and would let it in as they do (admits).
func (w *web) takesOver(ctx context.Context, me caller, workflow store.Workflow, definition workflowdoc.Definition, held []workflowHeldBackWire) bool {
	if workflow.App != "" || w.mayPublish(ctx, me) != nil {
		return false
	}
	if into, _ := w.admits(ctx, me, workflow, definition); len(into) > 0 {
		return true
	}
	if workflow.PublishedBy == me.user.PK {
		return false
	}
	now, err := w.workflows.turn(ctx, me.data, workflow, nil, nil)
	if err != nil {
		gone, _ := refusedOnly(err)
		return gone
	}
	theirs, err := w.heldBack(ctx, now.me, definition)
	return err == nil && len(theirs) > len(held)
}

// stepHeld is heldBack of one step.
func (w *web) stepHeld(ctx context.Context, as caller, step workflowdoc.Step, places func(input string) []string) ([]workflowHeldBackWire, error) {
	switch step.Type {
	case "send_channel", slackStep + "send_message":
		return w.callsHeld(ctx, as, step, slices.Concat(places("channel"), places("channel_id")))
	case "reply":
		return w.callsHeld(ctx, as, step, places("to"))
	case "send_user", "list_notify":
		people := []string{}
		step.Input("users", &people)
		for _, id := range people {
			person, err := as.data.PersonByID(ctx, as.workspace, id)
			if errors.Is(err, store.ErrNotFound) {
				continue
			} else if err != nil {
				return nil, err
			}
			if held, err := refusedOnly(w.writesTo(ctx, as, person)); err != nil || held {
				return heldFor(held, step, heldFromPeople), err
			}
		}
		return nil, nil
	}
	doing, ruled := stepDoings[step.Type]
	if !ruled {
		return nil, nil
	}
	channels := []store.Channel{}
	for _, id := range slices.Concat(places("channel"), places("channel_id")) {
		// One they can't see is the step's own to answer.
		if channel, err := as.data.ConversationByID(ctx, as.user.PK, as.workspace, id); err == nil && (channel.IsMember || channel.Kind == "public") {
			channels = append(channels, channel)
		}
	}
	args := map[string]any{"is_private": step.Word("private") == "true"}
	if len(channels) > 0 {
		args["channel"], args["channel_id"] = channels[0].ID, channels[0].ID
	}
	err := w.api.May(ctx, doing.method, as, args)
	if err == nil && doing.asked != nil {
		err = doing.asked(w, ctx, as, step)
	}
	if held, err := refusedOnly(err); err != nil || held {
		return heldFor(held, step, heldHere), err
	}
	var found []workflowHeldBackWire
	for _, channel := range channels {
		if doing.act == "" {
			break
		}
		if held, err := refusedOnly(w.refuseAct(ctx, as, channel, doing.act)); err != nil {
			return nil, err
		} else if !held {
			continue
		}
		managers, err := as.data.Managers(ctx, channel.PK)
		if err != nil {
			return nil, err
		}
		found = append(found, workflowHeldBackWire{Step: step.Type, Why: heldInChannel, Channel: channel.ID, Managers: append([]string{}, managers...)})
	}
	return found, nil
}

// callsHeld is a message's calls on everyone that would stay words, where it is
// known to go.
func (w *web) callsHeld(ctx context.Context, as caller, step workflowdoc.Step, places []string) ([]workflowHeldBackWire, error) {
	text := slackWords(string(step.Inputs["message"]))
	if text == "" {
		text = step.Word("message")
	}
	calls := callsEveryone.FindAllString(text, -1)
	if len(calls) == 0 {
		return nil, nil
	}
	var found []workflowHeldBackWire
	for _, id := range places {
		channel, err := as.data.ConversationByID(ctx, as.user.PK, as.workspace, id)
		if err != nil {
			continue
		}
		if held, err := refusedOnly(w.mayCall(ctx, as, channel, strings.Join(calls, " "))); err != nil {
			return nil, err
		} else if held {
			found = append(found, workflowHeldBackWire{Step: step.Type, Why: heldCalls, Channel: channel.ID, Managers: []string{}})
		}
	}
	return found, nil
}

func heldFor(held bool, step workflowdoc.Step, why string) []workflowHeldBackWire {
	if !held {
		return nil
	}
	return []workflowHeldBackWire{{Step: step.Type, Why: why, Managers: []string{}}}
}

// refusedOnly tells a refusal from what failed.
func refusedOnly(err error) (bool, error) {
	if refusal := (&slackapi.Error{}); errors.As(err, &refusal) {
		return true, nil
	}
	return false, err
}

// writesTo refuses a direct message to someone that whoever published a workflow
// couldn't open themselves; to themselves it always goes.
func (w *web) writesTo(ctx context.Context, me caller, person store.Person) error {
	if person.PK == me.user.PK {
		return nil
	}
	if err := w.api.May(ctx, conversationsOpenMethod, me, map[string]any{"users": person.ID}); err != nil {
		return err
	}
	return w.unparted(ctx, me, "im", []int64{me.user.PK, person.PK})
}
