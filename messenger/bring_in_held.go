package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// What of a channel came in shut: its workflows. Each is a draft nothing starts,
// as one someone here has begun is; whoever has it run publishes it, as anyone
// publishes a workflow, and it runs as them. Whose they are to turn off again is
// in bring_in_turner.go.

// channelHeld are the workflows that came with a channel, as they stand now, to
// who may turn them off (turner): nobody else is told of one.
func (service *Service) channelHeld(ctx context.Context, by account.Identity, id string, brought bringin.Brought) ([]bringin.Held, error) {
	w, who, came, err := service.cameTo(ctx, by, id, brought)
	if err != nil {
		return nil, err
	}
	where, at := "", ""
	if channel, err := who.me.data.ConversationByID(ctx, who.me.user.PK, who.me.workspace, came.channel); err == nil && who.here {
		where, at = "#"+channel.Name, brought.Opens
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	held := []bringin.Held{}
	for _, one := range came.workflows {
		theirs, err := who.theirs(ctx, one)
		if err != nil {
			return nil, err
		} else if !theirs {
			continue
		}
		line, err := w.heldLine(ctx, who, one)
		if err != nil {
			return nil, err
		}
		line.Where, line.At = where, at
		held = append(held, line)
	}
	return held, nil
}

// heldLine is one of them as it is told: what it does is what runs, where it
// does, and by its own name where one made of it does so too.
func (w *web) heldLine(ctx context.Context, who turner, one cameWorkflow) (bringin.Held, error) {
	line := bringin.Held{ID: one.id, What: bringin.HeldAutomation, State: bringin.HeldGone, Same: 1}
	about, text := one.itself, ""
	if about != nil {
		text = about.Draft
	}
	if len(one.runs) > 0 {
		if text = one.runs[0].Published; about == nil {
			about = &one.runs[0]
		}
	}
	if about == nil {
		return line, nil
	}
	does := workflowdoc.Definition{}
	if err := json.Unmarshal([]byte(text), &does); err != nil {
		return line, err
	}
	reads, err := who.reads(ctx, *about)
	if err != nil {
		return line, err
	}
	if line.To, err = w.outsideOf(ctx, who.me, does); err != nil {
		return line, err
	}
	line.Unsaid = len(line.To) == 0 && writesValues(does)
	if line.State = heldState(one, does, who.barred); reads {
		line.Name, line.Sends = about.Title, doesInLines(does)
	}
	return line, nil
}

// heldState is where a workflow that came in stands. What runs as it came is
// open, whatever its builder has begun to change, and so is what one made of it
// runs; one someone here changed is theirs to publish, and no longer what came in.
func heldState(one cameWorkflow, does workflowdoc.Definition, barred bool) bringin.HeldState {
	switch {
	case len(one.runs) > 0:
		return bringin.HeldOpen
	case one.itself == nil || !one.asItCame():
		return bringin.HeldGone
	case barred:
		return bringin.HeldBarred
	case does.Check() != nil:
		// It names someone or some place nobody gave it here.
		return bringin.HeldBlank
	}
	return bringin.HeldShut
}

// startLines say what starts a workflow.
var startLines = map[string]meant.Line{
	workflowdoc.Link: meant.MessengerBringInStartsLink, workflowdoc.Schedule: meant.MessengerBringInStartsSchedule, workflowdoc.Webhook: meant.MessengerBringInStartsWebhook,
	workflowdoc.Reaction: meant.MessengerBringInStartsReaction, workflowdoc.Keyword: meant.MessengerBringInStartsKeyword,
	workflowdoc.Joined: meant.MessengerBringInStartsJoined, workflowdoc.ListItem: meant.MessengerBringInStartsList,
}

// doesInLines is what a workflow does, a line each: what starts it, and what it does
// where others see it.
func doesInLines(does workflowdoc.Definition) []meant.Line {
	lines := []meant.Line{}
	if start, known := startLines[does.Trigger.Type]; known {
		lines = append(lines, start)
	}
	steps, posts, writes, changes := 0, false, false, false
	does.Walk(func(step workflowdoc.Step, _ []workflowdoc.Step) {
		steps++
		switch step.Type {
		case "send_channel", "send_ephemeral", "reply":
			posts = true
		case "send_user", "list_notify":
			writes = true
		case "list_add", "list_update", "list_delete", "canvas_update":
			changes = true
		}
	})
	if posts {
		lines = append(lines, meant.MessengerBringInPosts)
	}
	if writes {
		lines = append(lines, meant.MessengerBringInWrites)
	}
	if changes {
		lines = append(lines, meant.MessengerBringInChanges)
	}
	return append(lines, meant.MessengerBringInSteps(steps))
}

// withValue is an address in what a workflow writes that a value of its run is
// put in.
var withValue = regexp.MustCompile(`https?://[^\s<>"|]*\{\{[^\s<>"|]*`)

// outsideOf are the places outside this server that a workflow sends something
// to, as they are written: an address it writes with a value of its run in it —
// the server reads the page of one posted at once, so what is in the address
// goes there with nobody pressing it —, and a channel read on other servers or
// in another messenger too, by its name, or as "#…" to one who can't read it.
// An address it writes as it is takes nothing out, as nobody follows one until
// it is pressed (bring_in_addresses.go).
func (w *web) outsideOf(ctx context.Context, me caller, does workflowdoc.Definition) ([]string, error) {
	places := []string{}
	add := func(place string) {
		if !slices.Contains(places, place) {
			places = append(places, place)
		}
	}
	does.Walk(func(step workflowdoc.Step, _ []workflowdoc.Step) {
		for _, name := range inOrder(step.Inputs) {
			for _, address := range withValue.FindAllString(asRead(step.Inputs[name]), -1) {
				add(address)
			}
		}
	})
	posts, answers := does.Writes()
	for _, id := range append(posts, answers...) {
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
		if errors.Is(err, store.ErrNotFound) {
			channel, err = me.data.AnyChannel(ctx, me.user.PK, me.workspace.Org, id)
			channel.Name = "…"
		}
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		_, err = me.data.BridgeOn(ctx, channel.PK)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		if channel.ExtShared || err == nil {
			add("#" + channel.Name)
		}
	}
	return places, nil
}

// asRead is what a step is told as one text, as it is written out: rich text's
// parts one right after the other, a value where it goes ({{…}}), an address
// apart from the words it goes by.
func asRead(raw json.RawMessage) string {
	var node any
	if json.Unmarshal(raw, &node) != nil {
		return ""
	}
	said := strings.Builder{}
	var read func(node any)
	read = func(node any) {
		switch is := node.(type) {
		case string:
			said.WriteString(is + "\n")
		case []any:
			for _, one := range is {
				read(one)
			}
		case map[string]any:
			text, _ := is["text"].(string)
			switch is["type"] {
			case "text":
				said.WriteString(text)
				return
			case "variable":
				name, _ := is["name"].(string)
				said.WriteString("{{" + name + "}}")
				return
			case "link":
				address, _ := is["url"].(string)
				said.WriteString("\n" + address + "\n" + text)
				return
			}
			for _, name := range inOrder(is) {
				if name != "type" {
					read(is[name])
				}
			}
			said.WriteString("\n")
		}
	}
	read(node)
	return said.String()
}

// openHeld has some of the workflows that came with a channel run for everyone,
// as whoever says so: each is published as by hand, by the same rules. They
// manage all of them, or none is turned on.
func (service *Service) openHeld(ctx context.Context, by account.Identity, id string, brought bringin.Brought, held []string) error {
	w, who, came, err := service.cameTo(ctx, by, id, brought)
	if err != nil {
		return err
	}
	on := []store.Workflow{}
	for _, one := range came.workflows {
		if !slices.Contains(held, one.id) || one.gone() {
			continue
		}
		if manages, err := who.manages(ctx, one); err != nil {
			return err
		} else if !manages {
			return refuse(notTheirsCode, meant.MessengerBringInOnByManager)
		}
		// What is said of it in the window is what came in; one changed since is
		// published where it was changed.
		if one.itself.Published == "" && one.asItCame() {
			on = append(on, *one.itself)
		}
	}
	var failed error
	for _, workflow := range on {
		_, err := w.workflowsPublish(ctx, &slackapi.Call{As: who.me, Args: map[string]any{"workflow_id": workflow.ID}})
		failed = errors.Join(failed, asBringRefusal(err, meant.MessengerBringInCannotRun(meant.Name(workflow.Title))))
	}
	return failed
}

// closeHeld has some of them run no more, and those made of them that do the
// same: what someone here changed is theirs, and goes on. All of them are theirs
// who asks (turner), or none is turned off.
func (service *Service) closeHeld(ctx context.Context, by account.Identity, id string, brought bringin.Brought, held []string) error {
	w, who, came, err := service.cameTo(ctx, by, id, brought)
	if err != nil {
		return err
	}
	off := []store.Workflow{}
	for _, one := range came.workflows {
		if !slices.Contains(held, one.id) || one.gone() {
			continue
		}
		if theirs, err := who.theirs(ctx, one); err != nil {
			return err
		} else if !theirs {
			return notTheirs()
		}
		off = append(off, one.runs...)
	}
	return w.unpublishAll(ctx, who.me, off)
}
