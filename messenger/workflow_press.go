package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/ids"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// workflowsPress takes a button's press in a workflow's message, as anyone
// who reads the message may.
func (w *web) workflowsPress(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(arg(call, "value"), "|")
	if len(parts) != 3 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	channel, message, err := w.message(ctx, me, call, "ts")
	if err != nil {
		return nil, err
	}
	if !strings.Contains(message.Blocks, arg(call, "value")) || message.Bot == "" {
		return nil, slackapi.Refuse("message_not_found")
	}
	run, stays, err := w.workflows.press(ctx, me, parts[0], parts[1], parts[2])
	if err != nil {
		return nil, err
	}
	answer := slackapi.Answer(workflowPressedAnswer{Channel: channel.ID, RunID: run})
	if stays {
		return answer, nil
	}
	return answer, w.pressed(ctx, me, channel, message, parts[2])
}

// staysKey marks, in a workflow's message, a button that is there after a
// press (workflowdoc's Stays).
const staysKey = "stays"

// press takes a button's press in the message a run waits at, and says which
// run goes on and whether the button stays. Pressed, one that stays goes on
// with a run of its presser's own, split off the one that waits on for the
// next press; any other goes on once, and all that don't stay go with it.
func (engine *workflowEngine) press(ctx context.Context, me caller, id, step, button string) (string, bool, error) {
	waiting, err := me.data.RunByID(ctx, id)
	if err != nil {
		return "", false, found(err, "already_answered")
	}
	workflow, err := me.data.WorkflowByID(ctx, waiting.Workflow)
	if err != nil {
		return "", false, found(err, "workflow_not_found")
	}
	if workflow.Deleted {
		return "", false, slackapi.Refuse("workflow_not_found")
	}
	// Unpublished, it waits to be published again.
	if workflow.App == "" && workflow.Published == "" {
		return "", false, slackapi.Refuse("workflow_not_published")
	}
	state := runState{}
	if err := json.Unmarshal([]byte(waiting.State), &state); err != nil {
		return "", false, err
	}
	at := workflowdoc.Step{}
	state.Definition.Walk(func(one workflowdoc.Step, _ []workflowdoc.Step) {
		if one.ID == step {
			at = one
		}
	})
	buttons := at.Buttons()
	which := slices.IndexFunc(buttons, func(one workflowdoc.Button) bool { return one.ID == button })
	if which < 0 {
		return "", false, slackapi.Refuse("already_answered")
	}
	pressed := buttons[which]
	if off, err := pressed.Off(); err != nil || !off.IsZero() && !engine.web.now().Before(off) {
		return "", false, slackapi.Refuse("button_off")
	}
	if len(pressed.Only) > 0 && !slices.ContainsFunc(pressed.Only, func(one string) bool { return slices.Contains(state.Vars.One(one).IDs(), me.user.ID) }) {
		return "", false, slackapi.Refuse("button_not_yours")
	}
	if !at.Stays() {
		return id, false, engine.answer(ctx, me, id, step, func(state *runState, _ workflowdoc.Step, _ *store.Writer, _ store.Run) error {
			state.press(step, pressed, engine.web.now())
			return nil
		})
	}
	fresh, err := ids.Named("Wx", 12)
	if err != nil {
		return "", false, err
	}
	err = engine.taken(ctx, me, id, func(writer *store.Writer) error {
		waiting, err := writer.RunWaiting(id, step)
		if err != nil {
			return err
		}
		state := runState{}
		if err := json.Unmarshal([]byte(waiting.State), &state); err != nil {
			return err
		}
		if !pressed.Stays() {
			if state.Spent {
				return slackapi.Refuse("already_answered")
			}
			state.Spent = true
			if err := engine.keep(writer, &waiting, state); err != nil {
				return err
			}
		}
		now := engine.web.now()
		run := store.Run{ID: fresh, Workflow: waiting.Workflow, StartedBy: me.user.PK, How: waiting.How, Status: "running", StartedAt: now.Unix()}
		// Its presser's alone from here: who filled in a form before hears of the one that waits.
		state.Began, state.Spent, state.Filler = cmp.Or(state.Began, waiting.StartedAt), false, ""
		state.press(step, pressed, now)
		state.heard(me.user.ID, step, now)
		return engine.keep(writer, &run, state)
	})
	if errors.Is(err, store.ErrNotFound) {
		// It was ended while its buttons still stood.
		err = slackapi.Refuse("workflow_not_found")
	}
	if err != nil {
		return "", false, err
	}
	engine.goOn(fresh)
	return fresh, pressed.Stays(), nil
}

// press puts in a run what a button of the step it waits at gives the steps
// after it, and in its log that it was pressed.
func (state *runState) press(step string, button workflowdoc.Button, now time.Time) {
	state.Vars[step+".button"] = workflowdoc.Value{Type: workflowdoc.Text, Is: button.Label}
	if actions, ok := state.Vars[step+".actions"].Is.(map[string]any); ok {
		state.Vars[step+".action"] = workflowdoc.Value{Type: workflowdoc.Raw, Is: actions[button.ID]}
	}
	if last := len(state.Log) - 1; last >= 0 && state.Log[last].Step == step {
		state.Log[last].Pressed, state.Log[last].PressedAt = button.Label, now.Unix()
	}
}

// pressed marks a workflow's message as answered: the buttons that go give way
// to who pressed which, those that stay standing before it.
func (w *web) pressed(ctx context.Context, me caller, channel store.Channel, message store.Stored, button string) error {
	blocks := []map[string]any{}
	if err := json.Unmarshal([]byte(message.Blocks), &blocks); err != nil {
		return err
	}
	label, asked := "", any(nil)
	kept := []map[string]any{}
	for _, block := range blocks {
		elements, _ := block["elements"].([]any)
		if block["type"] != "actions" {
			kept = append(kept, block)
			continue
		}
		left := []any{}
		for _, one := range elements {
			element, _ := one.(map[string]any)
			value, _ := element["value"].(string)
			if strings.HasSuffix(value, "|"+button) {
				words, _ := element["text"].(map[string]any)
				label, _ = words["text"].(string)
				asked = element[askedKey]
			}
			if element[staysKey] == true {
				left = append(left, one)
			}
		}
		if len(left) > 0 {
			block["elements"] = left
			kept = append(kept, block)
		}
	}
	kept = append(kept, pressedLine(me.user.ID, label, asked))
	raw, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	// A channel another server keeps is changed there too, as the
	// workflow's bot.
	if host, elsewhere := w.hostElsewhere(ctx, me.data, channel); elsewhere {
		bot := speaker{pk: message.User, bot: true}
		if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{message.User}); err == nil {
			bot.id, bot.name = people[message.User].ID, people[message.User].Name()
		}
		job := map[string]any{"ts": store.TS(message.TS), "text": message.Text, "blocks": json.RawMessage(raw)}
		if _, err := w.forwardAs(ctx, me, host, channel, bot, "message.update", job); err != nil {
			return err
		}
	}
	return w.redrawn(ctx, me, channel, message.TS, string(raw))
}

// redrawn puts a workflow's message's blocks anew — an edit of nobody's —
// and tells its people.
func (w *web) redrawn(ctx context.Context, me caller, channel store.Channel, ts int64, blocks string) error {
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.SetBlocks(channel.PK, ts, blocks)
	}); err != nil {
		return err
	}
	changed, err := me.data.Message(ctx, channel.PK, ts)
	if err != nil {
		return err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, usersOf([]store.Stored{changed}))
	if err != nil {
		return err
	}
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, messageChanged(channel, messageRecord(changed, people, me.workspace.ID), nil, store.TS(w.now().UnixMicro())))
	}
	return nil
}
