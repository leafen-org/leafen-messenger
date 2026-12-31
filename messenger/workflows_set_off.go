package messenger

import (
	"cmp"
	"encoding/json"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// A workflow that is on sends in an agent's place: a message with its word in
// it, a reaction, someone brought into a channel or an item of a list sets it
// off, and its steps say what they were given on where people from outside
// read, or hand it to an app. An agent that read what came from outside is
// therefore asked, before what it does is done, about every place the
// workflows it sets off send to, each with their names; and about those of one
// it starts or goes on with itself. Where a value of the run says where a step
// sends, that is known only as it runs, and held there
// (workflows_held_outside.go).

// started is a workflow a call sets off: what it does, what of the run's
// values is known before it, and what the call gives it, or answers it.
type started struct {
	title string
	does  workflowdoc.Definition
	vars  workflowdoc.Vars
	given []any
}

// startsBy is what a method does that workflows wait for, by the kind of what
// they watch (store.Watch); "" for none.
func startsBy(method string) string {
	switch {
	case method == "reactions.add":
		return workflowdoc.Reaction
	case method == "conversations.join" || method == conversationsInviteMethod:
		return workflowdoc.Joined
	case method == slackListsItemsCreateMethod || method == slackListsItemsUpdateMethod:
		return workflowdoc.ListItem
	case (strings.HasPrefix(method, "chat.") && method != "chat.update" || strings.HasPrefix(method, "files.")) && !wordless[method]:
		return workflowdoc.Keyword
	}
	return ""
}

// workflowsSetOff adds to places those the workflows send to that a call
// starts, or goes on with, and begun, the apps' it starts (told).
func (asked *question) workflowsSetOff(places []account.OutsidePlace, begun ...started) ([]account.OutsidePlace, error) {
	those, err := asked.workflowsStarted()
	if err != nil {
		return nil, err
	}
	those = append(those, begun...)
	sent, by := []account.OutsidePlace{}, map[string][]string{}
	for _, one := range those {
		goes, err := asked.workflowGoes(one)
		if err != nil {
			return nil, err
		}
		for _, place := range goes {
			if len(by[place.ID]) == 0 {
				sent = append(sent, place)
			}
			if name := quoted(one.title); !slices.Contains(by[place.ID], name) {
				by[place.ID] = append(by[place.ID], name)
			}
		}
	}
	for at := range sent {
		sent[at].By = strings.Join(slices.Sorted(slices.Values(by[sent[at].ID])), ", ")
	}
	return append(places, sent...), nil
}

// workflowsStarted are the workflows a call starts or publishes, or whose run
// it goes on with: none where what it names isn't there, which its method refuses.
func (asked *question) workflowsStarted() ([]started, error) {
	call := asked.call
	var one started
	var err error
	switch call.Method {
	case workflowsTriggersTripMethod:
		workflow := store.Workflow{}
		if link := arg(call, "link"); link != "" {
			workflow, err = asked.me.data.WorkflowByLink(asked.ctx, link)
		} else {
			workflow, err = asked.me.data.WorkflowByID(asked.ctx, arg(call, "workflow_id"))
		}
		one = started{title: workflow.Title, vars: asked.happens(arg(call, "channel"))}
		if err == nil && json.Unmarshal([]byte(workflow.Published), &one.does) != nil {
			return nil, nil
		}
	case workflowsTriggersCreateMethod, workflowsTriggersUpdateMethod:
		// An app's: it goes by itself from then on.
		me, by, wrong := asked.web.triggering(asked.ctx, call)
		if wrong != nil {
			return nil, unlessRefused(wrong)
		}
		trigger, wrong := asked.web.triggerGiven(asked.ctx, me, by, call)
		if wrong != nil {
			return nil, unlessRefused(wrong)
		}
		workflow := store.Workflow{}
		if _, wrong = asked.web.triggered(by, trigger, &workflow); wrong != nil || json.Unmarshal([]byte(workflow.Published), &one.does) != nil {
			return nil, unlessRefused(wrong)
		}
		one.title, one.vars = workflow.Title, asked.happens("")
	case workflowsPublishMethod, workflowsUpdateMethod:
		// Published, it goes by itself: at a time, or as anyone sets it off.
		if call.Method == workflowsUpdateMethod && !flag(call, "publish_trigger") {
			return nil, nil
		}
		var workflow store.Workflow
		if workflow, err = asked.me.data.WorkflowByID(asked.ctx, arg(call, "workflow_id")); err != nil {
			break
		}
		one.title, one.vars = workflow.Title, asked.happens("")
		if call.Method == workflowsPublishMethod {
			err = json.Unmarshal([]byte(workflow.Draft), &one.does)
		} else if one.does, err = startedAs(workflow, call); errors.As(err, new(*slackapi.Error)) {
			return nil, nil // Its method refuses it in the same words.
		}
	case workflowsStepsSubmitMethod:
		one, err = asked.running(arg(call, "run_id"))
	case workflowsStepsPressMethod:
		run, _, _ := strings.Cut(arg(call, "value"), "|")
		one, err = asked.running(run)
	default:
		return asked.watching()
	}
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	for _, name := range []string{"inputs", "answers"} {
		var given any
		if found, wrong := structured(call, name, &given); found && wrong == nil {
			one.given = append(one.given, given)
		}
	}
	return []started{one}, err
}

// unlessRefused is what went wrong, but where the call's method refuses it itself.
func unlessRefused(err error) error {
	if errors.As(err, new(*slackapi.Error)) {
		return nil
	}
	return ignoring(err, store.ErrNotFound)
}

// running is a run a call goes on with, with the values it has by now.
func (asked *question) running(id string) (started, error) {
	run, err := asked.me.data.RunByID(asked.ctx, id)
	if err != nil {
		return started{}, err
	}
	workflow, err := asked.me.data.WorkflowByID(asked.ctx, run.Workflow)
	if err != nil {
		return started{}, err
	}
	state := runState{}
	if json.Unmarshal([]byte(run.State), &state) != nil {
		return started{}, store.ErrNotFound
	}
	return started{title: workflow.Title, does: state.Definition, vars: state.Vars}, nil
}

// happens are the values a run starts with that say where something is.
func (asked *question) happens(channel string) workflowdoc.Vars {
	vars := workflowdoc.Vars{"trigger.user": {Type: workflowdoc.User, Is: asked.me.user.ID}}
	if channel != "" {
		vars["trigger.channel"] = workflowdoc.Value{Type: workflowdoc.Channel, Is: channel}
		vars["trigger.message"] = workflowdoc.Value{Type: workflowdoc.Message, Is: map[string]any{"channel": channel}}
		vars["trigger.parent"] = vars["trigger.message"]
	}
	return vars
}

// watching are the workflows that are on and wait for what a call does, where
// it does it.
func (asked *question) watching() ([]started, error) {
	kind := startsBy(asked.call.Method)
	if kind == "" {
		return nil, nil
	}
	found := []started{}
	look := func(target int64, vars workflowdoc.Vars, fits func(workflowdoc.Trigger) bool) error {
		workflows, err := asked.me.data.Watching(asked.ctx, store.Watch{Kind: kind, Target: target})
		if err != nil {
			return err
		}
		for _, workflow := range workflows {
			one := started{title: workflow.Title, vars: vars}
			if json.Unmarshal([]byte(workflow.Published), &one.does) == nil && fits(one.does.Trigger) {
				found = append(found, one)
			}
		}
		return nil
	}
	if kind == workflowdoc.ListItem {
		id := arg(asked.call, "list_id")
		file, err := asked.me.data.FileByID(asked.ctx, id)
		if err != nil {
			return nil, ignoring(err, store.ErrNotFound)
		}
		vars := asked.happens("")
		vars["trigger.list"] = workflowdoc.Value{Type: workflowdoc.List, Is: map[string]any{"id": id}}
		made := asked.call.Method == slackListsItemsCreateMethod
		return found, look(file.PK, vars, func(trigger workflowdoc.Trigger) bool {
			return trigger.On != "created" && !made || trigger.On != "updated" && made
		})
	}
	words := strings.ToLower(strings.Join(wordsWritten(asked.call), "\n"))
	for _, named := range conversationsNamed(asked.call) {
		channel, err := asked.me.data.ConversationByID(asked.ctx, asked.me.user.PK, asked.me.workspace, named)
		if err != nil && strings.HasPrefix(named, "#") {
			channel, err = asked.web.placeNamed(asked.ctx, asked.me, named, err)
		}
		if refusal := (&slackapi.Error{}); errors.As(err, &refusal) || errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		of := joinHappened("", channel)
		switch kind {
		case workflowdoc.Keyword:
			of = asked.web.messageHappened("", channel, 0, 0, words)
		case workflowdoc.Reaction:
			of = asked.web.reactionHappened(asked.me, "", channel, store.Stored{}, strings.Trim(arg(asked.call, "name"), ":"))
		}
		if err := look(channel.PK, asked.happens(channel.ID), of.fits); err != nil {
			return nil, err
		}
	}
	return found, nil
}

func ignoring(err, not error) error {
	if errors.Is(err, not) {
		return nil
	}
	return err
}

// writtenIn are the words anywhere in what a call gives.
func writtenIn(value any) []string {
	switch held := value.(type) {
	case string:
		return []string{held}
	case []any:
		words := []string{}
		for _, one := range held {
			words = append(words, writtenIn(one)...)
		}
		return words
	case map[string]any:
		words := []string{}
		for name, one := range held {
			if name != "token" {
				words = append(words, writtenIn(one)...)
			}
		}
		return words
	}
	return nil
}

var (
	// sentTo are the inputs of a step that say where it sends or whom it lets
	// read, a person's or a conversation's; changedBy those of the steps that
	// write in a canvas or a list, by the step.
	sentTo = []string{"channel", "users", "to", "channel_id", "channel_ids", "user_id", "user_ids", "message_context", "owner_id"}

	changedBy = map[string]string{"canvas_update": "canvas", "list_add": "list", "list_update": "list", slackStep + "canvas_update_content": "canvas_id"}

	// silentSteps say nothing anywhere: they read, wait, choose, or change
	// what isn't words.
	silentSteps = map[string]bool{"add_reaction": true, "remove_reaction": true, "pin": true, "unpin": true, "form": true, "branch": true, "repeat": true, "delay": true,
		"collect": true, "convert": true, "channel_archive": true, "channel_restore": true, "channel_info": true, "group_create": true, "group_add": true, "group_remove": true,
		"list_item": true, "list_find": true, "list_delete": true, "list_copy": true, "canvas_copy": true, slackStep + "delay": true, slackStep + "add_reaction": true,
		slackStep + "remove_reaction": true, slackStep + "add_pin": true, slackStep + "archive_channel": true, slackStep + "create_usergroup": true,
		slackStep + "add_user_to_usergroup": true, slackStep + "remove_user_from_usergroup": true}

	valueNamed = regexp.MustCompile(`\{\{([^{}]+)\}\}`)
)

// goesTo are the IDs a step's input says, as written or by a value known.
func goesTo(step workflowdoc.Step, input string, vars workflowdoc.Vars) []string {
	var written any
	if json.Unmarshal(step.Inputs[input], &written) != nil {
		return nil
	}
	found := []string{}
	for _, words := range writtenIn(written) {
		for _, id := range (workflowdoc.Value{Is: words}).IDs() {
			if store.RemoteIDOK(id) {
				found = append(found, id)
			}
		}
		for _, name := range valueNamed.FindAllStringSubmatch(words, -1) {
			value := vars[strings.TrimSpace(name[1])]
			if message, ok := value.Is.(map[string]any); ok && value.Type == workflowdoc.Message {
				id, _ := message["channel"].(string)
				found = append(found, id)
				continue
			}
			found = append(found, value.IDs()...)
		}
	}
	return found
}

// workflowGoes are the places outside a workflow's steps send to, as far as
// they are written down or known before it runs.
func (asked *question) workflowGoes(one started) ([]account.OutsidePlace, error) {
	places, wrong := []account.OutsidePlace{}, error(nil)
	add := func(place account.OutsidePlace) {
		if !slices.ContainsFunc(places, func(other account.OutsidePlace) bool { return other.ID == place.ID }) {
			places = append(places, place)
		}
	}
	named := func(ids []string) {
		for _, id := range ids {
			outside, err := asked.web.readOutside(asked.ctx, asked.me, id)
			if err != nil {
				wrong = err
				return
			}
			if outside {
				add(asked.placeOutside(id))
			}
		}
	}
	one.does.Walk(func(step workflowdoc.Step, _ []workflowdoc.Step) {
		if wrong != nil || silentSteps[step.Type] {
			return
		}
		if app, _, ok := step.App(); ok {
			if name, sends := asked.web.appSends(asked.ctx, asked.me, app); sends {
				add(account.OutsidePlace{ID: app, Name: quoted(name), App: true})
			}
			return
		}
		if step.Type == "sheet_add_row" {
			file := strings.TrimSpace(one.vars.Fill(step.Word("file")))
			name, outside, err := asked.web.sheetOutside(asked.ctx, asked.me, file)
			if wrong = err; outside {
				add(account.OutsidePlace{ID: file, Name: quoted(cmp.Or(name, file)), Kept: true})
			}
			return
		}
		ids := []string{}
		for _, input := range append(slices.Clone(sentTo), changedBy[step.Type]) {
			ids = append(ids, goesTo(step, input, one.vars)...)
		}
		named(ids)
	})
	// Whom and where it is told of as it starts, its steps say on to.
	for _, given := range append(slices.Clone(one.given), inputsOf(one.does)...) {
		for _, words := range writtenIn(given) {
			named(slices.DeleteFunc((workflowdoc.Value{Is: words}).IDs(), func(id string) bool { return !store.RemoteIDOK(id) }))
		}
	}
	return places, wrong
}

// inputsOf is what an app's trigger tells its workflow.
func inputsOf(does workflowdoc.Definition) []any {
	told := []any{}
	for _, name := range slices.Sorted(maps.Keys(does.Inputs)) {
		var one any
		if json.Unmarshal(does.Inputs[name], &one) == nil {
			told = append(told, one)
		}
	}
	return told
}

// placeOutside is one place as its person reads it: by its ID, where they
// can't open it themselves.
func (asked *question) placeOutside(id string) account.OutsidePlace {
	place := account.OutsidePlace{ID: id, Name: id}
	if strings.HasPrefix(id, "F") {
		place.Kept = true
		if file, err := fileFor(asked.ctx, asked.me, asked.me.user.PK, id); err == nil {
			place.Name = quoted(cmpOr(file.Title, file.Name, id))
		}
		return place
	}
	if strings.ContainsRune("CDG", rune(id[0])) {
		place.Name = asked.say("내가 들어 있지 않은 대화", "a conversation you aren’t in")
	}
	if called, err := asked.place(id); err == nil {
		place.Name = called.In(asked.language())
	}
	return place
}
