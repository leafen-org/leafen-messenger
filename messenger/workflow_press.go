package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/meant"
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
	if message.Bot == "" {
		return nil, slackapi.Refuse("message_not_found")
	}
	value := arg(call, "value")
	if !strings.Contains(message.Blocks, value) {
		// Gone as someone else pressed, a moment ago.
		return nil, slackapi.Refuse("already_answered")
	}
	run, gone, err := w.workflows.press(ctx, me, parts[0], parts[1], parts[2])
	if refusal := (&slackapi.Error{}); errors.As(err, &refusal) && (refusal.Code == buttonOff || refusal.Code == "already_answered" && w.offInMessage(message, value)) {
		// It goes now, and whoever reads the message is told whose press found it off.
		if err := w.buttonsGone(ctx, me, channel, message, parts[2], []string{parts[2]}, w.offLine(ctx, me)); err != nil {
			return nil, err
		}
		return nil, slackapi.Refuse(buttonOff)
	}
	if err != nil {
		return nil, err
	}
	answer := slackapi.Answer(workflowPressedAnswer{Channel: channel.ID, RunID: run})
	if len(gone) == 0 {
		return answer, nil
	}
	return answer, w.buttonsGone(ctx, me, channel, message, parts[2], gone, me.pressedLine)
}

// buttonOff is why a button can't be pressed any more: the time it is off from came.
const buttonOff = "button_off"

// offInMessage says whether a button is off by what its message kept of it, whose run is long forgotten.
func (w *web) offInMessage(message store.Stored, value string) bool {
	blocks := []struct {
		Elements []struct {
			Value string `json:"value"`
			Until int64  `json:"until"`
		} `json:"elements"`
	}{}
	_ = json.Unmarshal([]byte(message.Blocks), &blocks)
	for _, block := range blocks {
		for _, one := range block.Elements {
			if one.Value == value && one.Until != 0 {
				return one.Until <= w.now().Unix()
			}
		}
	}
	return false
}

// press takes a button's press in the message a run waits at, and says which
// run goes on and which buttons go with it (workflowdoc's Goes). While others
// are left to press, it goes on with a run of its presser's own, split off the
// one that waits on; the last goes on with that one itself.
func (engine *workflowEngine) press(ctx context.Context, me caller, id, step, button string) (string, []string, error) {
	waiting, err := me.data.RunByID(ctx, id)
	if err != nil {
		return "", nil, found(err, "already_answered")
	}
	workflow, err := me.data.WorkflowByID(ctx, waiting.Workflow)
	if err != nil {
		return "", nil, found(err, "workflow_not_found")
	}
	if workflow.Deleted {
		return "", nil, slackapi.Refuse("workflow_not_found")
	}
	// Unpublished, it waits to be published again.
	if workflow.App == "" && workflow.Published == "" {
		return "", nil, slackapi.Refuse("workflow_not_published")
	}
	state := runState{}
	if err := json.Unmarshal([]byte(waiting.State), &state); err != nil {
		return "", nil, err
	}
	at := state.stepOf(step)
	buttons := at.Buttons()
	which := slices.IndexFunc(buttons, func(one workflowdoc.Button) bool { return one.ID == button })
	if which < 0 {
		return "", nil, slackapi.Refuse("already_answered")
	}
	pressed, now := buttons[which], engine.web.now()
	if len(pressed.Only) > 0 && !slices.ContainsFunc(pressed.Only, func(one string) bool { return slices.Contains(state.Vars.One(one).IDs(), me.user.ID) }) {
		return "", nil, slackapi.Refuse("button_not_yours")
	}
	if off, err := pressed.Off(state.Vars); err == nil && !off.IsZero() && !now.Before(off) {
		return "", nil, slackapi.Refuse(buttonOff)
	}
	fresh, err := ids.Named("Wx", 12)
	if err != nil {
		return "", nil, err
	}
	goes := at.Goes(pressed)
	last := false
	err = engine.taken(ctx, me, id, func(writer *store.Writer) error {
		waiting, err := writer.RunWaiting(id, step)
		if err != nil {
			return err
		}
		state := runState{}
		if err := json.Unmarshal([]byte(waiting.State), &state); err != nil {
			return err
		}
		gone := state.gone(at)
		if slices.Contains(gone, button) {
			return slackapi.Refuse("already_answered")
		}
		gone = append(gone, goes...)
		if last = !at.Left(state.Vars, gone, now); last {
			return nil
		}
		if len(goes) > 0 {
			state.Gone, state.Spent = gone, false
			waiting.DueAt = offAt(at, state.Vars, gone)
			if err := engine.keep(writer, &waiting, state); err != nil {
				return err
			}
		}
		run := store.Run{ID: fresh, Workflow: waiting.Workflow, StartedBy: me.user.PK, How: waiting.How, Status: "running", StartedAt: now.Unix(),
			Source: cmp.Or(waiting.Source, waiting.ID)}
		// Its presser's alone from here: who filled in a form before hears of the one that waits.
		state.Began, state.Gone, state.Stands, state.Filler = cmp.Or(state.Began, waiting.StartedAt), nil, nil, ""
		state.press(step, pressed, me.user.ID, now)
		state.heard(me.user.ID, step, now)
		state.Agent = engine.web.behind(ctx, me, started{does: state.Definition, vars: state.Vars})
		return errors.Join(engine.keep(writer, &run, state), writer.Clicked(run.Source, now))
	})
	if err == nil && last {
		return id, goes, engine.answer(ctx, me, id, step, func(state *runState, _ workflowdoc.Step, writer *store.Writer, run store.Run) error {
			state.Gone, state.Spent = nil, false
			state.press(step, pressed, me.user.ID, now)
			state.Agent = engine.web.behind(ctx, me, started{does: state.Definition, vars: state.Vars})
			return writer.Clicked(cmp.Or(run.Source, run.ID), now)
		})
	}
	if errors.Is(err, store.ErrNotFound) {
		// Someone else's press took the last, or it was ended while its buttons still stood.
		err = slackapi.Refuse("already_answered")
		if now, unread := me.data.RunByID(ctx, id); at.Stays() && unread == nil && now.Status == "canceled" {
			err = slackapi.Refuse("workflow_not_found")
		}
	}
	if err != nil {
		return "", nil, err
	}
	engine.goOn(fresh)
	return fresh, goes, nil
}

// stepOf is a step of a run's by its ID, one of nothing where there is none.
func (state *runState) stepOf(id string) workflowdoc.Step {
	at := workflowdoc.Step{}
	state.Definition.Walk(func(one workflowdoc.Step, _ []workflowdoc.Step) {
		if one.ID == id {
			at = one
		}
	})
	return at
}

// gone are the buttons, by ID, that went of those a run waits at.
func (state *runState) gone(at workflowdoc.Step) []string {
	gone := slices.Clone(state.Gone)
	if state.Spent {
		for _, button := range at.Buttons() {
			if !button.Stays() {
				gone = append(gone, button.ID)
			}
		}
	}
	return gone
}

// offAt is when a run at a step's buttons waits no more, none of those left
// being one to press; 0 where one always is.
func offAt(step workflowdoc.Step, vars workflowdoc.Vars, gone []string) int64 {
	if off := step.AllOff(vars, gone); !off.IsZero() {
		return max(off.Unix(), 1)
	}
	return 0
}

// press puts in a run what a button of the step it waits at gives the steps
// after it, and in its log that it was pressed.
func (state *runState) press(step string, button workflowdoc.Button, person string, now time.Time) {
	state.Vars[step+".button"] = workflowdoc.Value{Type: workflowdoc.Text, Is: button.Label}
	if actions, ok := state.Vars[step+".actions"].Is.(map[string]any); ok {
		state.Vars[step+".action"] = workflowdoc.Value{Type: workflowdoc.Raw, Is: actions[button.ID]}
	}
	if last := len(state.Log) - 1; last >= 0 && state.Log[last].Step == step {
		state.Log[last].Pressed, state.Log[last].PressedBy, state.Log[last].PressedAt = button.Label, person, now.Unix()
	}
}

// pressed marks a card as answered: its buttons give way to who pressed which.
func (w *web) pressed(ctx context.Context, me caller, channel store.Channel, message store.Stored, button string) error {
	return w.buttonsGone(ctx, me, channel, message, button, nil, me.pressedLine)
}

// pressedLine is who pressed which button, by its words.
func (me caller) pressedLine(label string, asked any) map[string]any {
	return pressedLine(me.user.ID, label, asked)
}

// offLine is what a message says, to everyone who reads it, of a button
// someone pressed that was off by then.
func (w *web) offLine(ctx context.Context, me caller) func(string, any) map[string]any {
	return func(label string, _ any) map[string]any {
		line := meant.MessengerButtonOff(meant.Name(label), meant.User(me.user.ID))
		return map[string]any{"type": "context", "elements": []any{map[string]any{"type": "mrkdwn", "text": writtenLine(line, w.callerLanguage(ctx, me)), askedKey: line}}}
	}
}

// buttonsGone takes buttons out of a message, a line about the one pressed in
// their place: those gone, by ID, or (nil) every one of a card's.
func (w *web) buttonsGone(ctx context.Context, me caller, channel store.Channel, message store.Stored, button string, gone []string, line func(label string, asked any) map[string]any) error {
	without := func(blocks string) (string, error) { return withoutButtons(blocks, button, gone, line) }
	// A channel another server keeps is changed there too, as the
	// workflow's bot.
	if host, elsewhere := w.hostElsewhere(ctx, me.data, channel); elsewhere {
		raw, err := without(message.Blocks)
		if err != nil {
			return err
		}
		bot := speaker{pk: message.User, bot: true}
		if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{message.User}); err == nil {
			bot.id, bot.name = people[message.User].ID, people[message.User].Name()
		}
		job := map[string]any{"ts": store.TS(message.TS), "text": message.Text, "blocks": json.RawMessage(raw)}
		if _, err := w.forwardAs(ctx, me, host, channel, bot, "message.update", job); err != nil {
			return err
		}
	}
	return w.redrawnBy(ctx, me, channel, message.TS, without)
}

// withoutButtons are a message's blocks without some of its buttons, and with
// a line about the one pressed after them.
func withoutButtons(raw, button string, gone []string, line func(label string, asked any) map[string]any) (string, error) {
	blocks := []map[string]any{}
	if err := json.Unmarshal([]byte(raw), &blocks); err != nil {
		return "", err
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
			id := value[strings.LastIndex(value, "|")+1:]
			if value != "" && id == button {
				words, _ := element["text"].(map[string]any)
				label, _ = words["text"].(string)
				asked = element[askedKey]
			}
			if gone != nil && !slices.Contains(gone, id) {
				left = append(left, one)
			}
		}
		if len(left) > 0 {
			block["elements"] = left
			kept = append(kept, block)
		}
	}
	changed, err := json.Marshal(append(kept, line(label, asked)))
	return string(changed), err
}

// redrawn puts a workflow's message's blocks anew — an edit of nobody's —
// and tells its people.
func (w *web) redrawn(ctx context.Context, me caller, channel store.Channel, ts int64, blocks string) error {
	return w.redrawnBy(ctx, me, channel, ts, func(string) (string, error) { return blocks, nil })
}

// redrawnBy is redrawn by a change of the blocks it has by then: another
// button may have been pressed since they were read.
func (w *web) redrawnBy(ctx context.Context, me caller, channel store.Channel, ts int64, change func(blocks string) (string, error)) error {
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.ChangeBlocks(channel.PK, ts, change)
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
