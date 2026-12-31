package messenger

import (
	"context"
	"errors"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// Where a workflow may write. A channel kept to some for posting takes its
// messages where its bot is among those who post there, whoever published it:
// who manages the channel sees it named there, and one they take out writes no
// more. It is looked at as each step is done, so a channel's rules changed since
// are what it goes by.

// workflowMayPost is mayPost of a workflow's step: it refuses what the workflow
// would say in a channel, or in a thread there, that its bot may not, and in
// other conversations what whoever published it may not.
func (w *web) workflowMayPost(ctx context.Context, publisher caller, channel store.Channel, thread, broadcast bool) error {
	as := publisher
	as.itself, as.step = false, store.User{}
	if channel.Kind == "public" || channel.Kind == "private" {
		as.user = publisher.step
	}
	return w.mayPost(ctx, as, channel, thread, broadcast)
}

// keptFrom is what someone who publishes a workflow is told beforehand that it
// can't do: the channels it couldn't write in (shutOut), and the steps it is held
// back at (heldBack).
func (w *web) keptFrom(ctx context.Context, me caller, bot int64, definition workflowdoc.Definition) ([]workflowShutOutWire, []workflowHeldBackWire, error) {
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{bot})
	if err != nil {
		return nil, nil, err
	}
	as := me.publishing(store.User{PK: bot, ID: people[bot].ID})
	shut, err := w.shutOut(ctx, me, as, definition)
	if err != nil {
		return nil, nil, err
	}
	held, err := w.heldBack(ctx, as, definition)
	return shut, held, err
}

// shutOut are the channels a workflow is to write in and couldn't, published
// by someone (as): it may not post there, and they don't manage it, which would
// let it in (letIn). With each, who manages it, to be asked.
func (w *web) shutOut(ctx context.Context, me, as caller, definition workflowdoc.Definition) ([]workflowShutOutWire, error) {
	posts, answers := definition.Writes()
	if len(posts)+len(answers) == 0 {
		return nil, nil
	}
	var found []workflowShutOutWire
	look := func(id string, thread bool) error {
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
		if errors.Is(err, store.ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		if channel.Kind != "public" && channel.Kind != "private" || slices.ContainsFunc(found, func(one workflowShutOutWire) bool { return one.Channel == channel.ID }) {
			return nil
		}
		refused := &slackapi.Error{}
		if err := w.workflowMayPost(ctx, as, channel, thread, false); err == nil || !errors.As(err, &refused) {
			return err
		}
		if may, err := w.mayAdmitFlow(ctx, me, channel); err != nil || may && !channel.Copy {
			return err
		}
		managers, err := me.data.Managers(ctx, channel.PK)
		if err != nil {
			return err
		}
		managers = slices.DeleteFunc(slices.Clone(managers), func(id string) bool { return id == me.user.ID })
		found = append(found, workflowShutOutWire{Channel: channel.ID, Managers: append([]string{}, managers...)})
		return nil
	}
	for _, id := range posts {
		if err := look(id, false); err != nil {
			return nil, err
		}
	}
	for _, id := range answers {
		if err := look(id, true); err != nil {
			return nil, err
		}
	}
	return found, nil
}

// mayAdmitFlow says whether someone lets a workflow into a channel kept to some:
// who manages it, unless the account types keep its posting permissions from
// them.
func (w *web) mayAdmitFlow(ctx context.Context, me caller, channel store.Channel) (bool, error) {
	if kept, err := keptIn(ctx, me, channel, "edit_posting_permissions"); err != nil || kept {
		return false, err
	}
	return w.mayManage(ctx, me, channel)
}

// admitted is a channel kept to some for posting that takes a workflow's
// messages as it is published: its rules before, and with the workflow's bot.
type admitted struct {
	channel       store.Channel
	before, rules store.ChannelRules
}

// admits are the channels kept to some for posting that a workflow is let into
// as someone who may let it in (mayAdmitFlow) publishes it: it writes there, and
// isn't among those who may. Nobody else changes anything of a channel.
func (w *web) admits(ctx context.Context, me caller, workflow store.Workflow, definition workflowdoc.Definition) ([]admitted, error) {
	posts, answers := definition.Writes()
	if len(posts)+len(answers) == 0 {
		return nil, nil
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{workflow.Bot})
	bot := people[workflow.Bot].ID
	if err != nil || bot == "" {
		return nil, err
	}
	among := func(who *store.Who, wanted bool) *store.Who {
		if who == nil || !wanted || slices.Contains(who.User, bot) {
			return who
		}
		with := *who
		with.User = append(slices.Clone(who.User), bot)
		return &with
	}
	var found []admitted
	var failed error
	for at, id := range slices.Concat(posts, answers) {
		if slices.Contains(slices.Concat(posts, answers)[:at], id) {
			continue
		}
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
		// One they don't see they manage nothing of; a copy goes by its host's rules.
		if errors.Is(err, store.ErrNotFound) || err == nil && (channel.Copy || channel.Archived || channel.Kind != "public" && channel.Kind != "private") {
			continue
		}
		before, unread := me.data.RulesOfChannel(ctx, channel.PK)
		if err = errors.Join(err, unread); err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		rules := before
		rules.Post, rules.Thread = among(before.Post, slices.Contains(posts, id)), among(before.Thread, slices.Contains(answers, id))
		if rules.Post == before.Post && rules.Thread == before.Thread {
			continue
		}
		may, err := w.mayAdmitFlow(ctx, me, channel)
		if failed = errors.Join(failed, err); may {
			found = append(found, admitted{channel, before, rules})
		}
	}
	return found, failed
}

// letIn has those channels take the messages of a workflow as it is published
// (admits): its bot is among those who post there from then on, and a line says
// the permissions were changed. The workflow is published either way.
func (w *web) letIn(ctx context.Context, me caller, workflow store.Workflow, definition workflowdoc.Definition) {
	into, err := w.admits(ctx, me, workflow, definition)
	for _, one := range into {
		err = errors.Join(err, w.goByRules(ctx, me, one.channel, one.before, one.rules))
	}
	if err != nil {
		guard.Failed("workflow let into a channel", err)
	}
}
