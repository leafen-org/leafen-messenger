package messenger

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/canvasdoc"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What is written where no one from outside reads may still be told on, by
// itself: to an app that hears of it and runs elsewhere, and to an app's
// workflow it starts (workflows_set_off.go has the others). And a command, a press, a form, or what is done on a card of
// its own is sent to its app at once.
// Which apps hear, and which workflows start, is asked of what tells and starts
// them (apps.hearing, apps.starting), before it does.

// wordsHeard are the events that tell apps the words of a call's own it gives
// anything but a message: a name, a picture, a status.
var wordsHeard = map[string]string{
	"conversations.create": "channel_created", "admin.conversations.create": "channel_created",
	"conversations.rename": "channel_rename", "admin.conversations.rename": "channel_rename",
	agentsSessionsRenameMethod: "channel_rename", agentsSessionsSetTitleMethod: "channel_rename",
	"usergroups.create": subteamCreatedEvent, "usergroups.update": subteamUpdatedEvent, "admin.teams.settings.setName": "team_rename",
	"admin.emoji.add": emojiChangedEvent, "admin.emoji.addAlias": emojiChangedEvent, "admin.emoji.rename": emojiChangedEvent,
	"users.profile.set": userChangeEvent, "users.scheduledStatus.set": userChangeEvent, "users.setPhoto": userChangeEvent, "users.setNameRecording": userChangeEvent,
}

// passedOn collects the places outside a call is told on to, each once.
type passedOn struct {
	*question
	places []account.OutsidePlace
	// begun are the apps' workflows it starts.
	begun []started
}

func (on *passedOn) put(places ...account.OutsidePlace) {
	for _, place := range places {
		if !slices.ContainsFunc(on.places, func(one account.OutsidePlace) bool { return one.ID == place.ID }) {
			on.places = append(on.places, place)
		}
	}
}

// told are the places outside this call is told on to, and the apps' workflows
// it starts.
func (asked *question) told() ([]account.OutsidePlace, []started, error) {
	on, method := &passedOn{question: asked}, asked.call.Method
	// What is asked of the apps below says nothing where they can't be read.
	if _, err := asked.web.apps.installed(asked.ctx); err != nil {
		return nil, nil, err
	}
	if method == reactionsAddMethod {
		err := on.reacted()
		return on.places, on.begun, err
	}
	if err := on.toItsApp(); err != nil {
		return nil, nil, err
	}
	if err := on.namedOnCanvas(); err != nil {
		return nil, nil, err
	}
	if kind := wordsHeard[method]; kind != "" && kind != "channel_rename" {
		on.heard(realtime.Event{"type": kind, wholeOrgKey: asked.me.workspace.Org, "user": asked.me.user.ID, alsoKey: []string{"user_profile_changed", "user_status_changed"}})
	}
	for _, named := range conversationsNamed(asked.call) {
		if err := on.said(named); err != nil {
			return nil, nil, err
		}
	}
	return on.places, on.begun, nil
}

// said is what a call says in a conversation.
func (on *passedOn) said(named string) error {
	channel, err := on.web.conversationCalled(on.ctx, on.me, named)
	refusal := &slackapi.Error{}
	if errors.As(err, &refusal) || errors.Is(err, store.ErrNotFound) {
		// A direct message yet to be opened, with an app's bot.
		return on.saidToBot(named)
	} else if err != nil {
		return err
	}
	words := strings.Join(wordsWritten(on.call), "\n")
	on.heard(realtime.Event{"type": "message", "channel": channel.ID, "channel_type": channelType(channel.Kind), "user": on.me.user.ID, "text": words})
	if event, _, err := metadataArg(on.call); err == nil && event != "" {
		beside := map[string]any{}
		// dropped read: it was just written whole (metadataArg)
		_ = json.Unmarshal([]byte(event), &beside)
		for _, kind := range []string{"message_metadata_posted", "message_metadata_updated"} {
			on.heard(realtime.Event{"type": kind, "channel_id": channel.ID, "user_id": on.me.user.ID, "metadata": beside})
		}
	}
	if err := on.linked(words, func(one heardBy) bool {
		place, err := on.me.data.ChannelByPK(on.ctx, one.bot.PK, channel.PK)
		return err == nil && (place.IsMember || place.Kind == "public")
	}); err != nil {
		return err
	}
	if wordsHeard[on.call.Method] == "channel_rename" {
		kind := "group_rename"
		if channel.Kind == "public" {
			kind = "channel_rename"
		}
		on.heard(realtime.Event{"type": kind, "channel": map[string]any{"id": channel.ID}})
	}
	return nil
}

func (on *passedOn) saidToBot(named string) error {
	installed, err := on.web.apps.installed(on.ctx)
	for _, one := range installed {
		if one.bot.ID != "" && one.bot.ID == named {
			if bot, person := one.manifest.Hears("message.im"); bot || person {
				on.put(one.runsAt(one.manifest.Settings.Events.URL)...)
			}
		}
	}
	if err != nil {
		return err
	}
	return on.linked(strings.Join(wordsWritten(on.call), "\n"), func(one heardBy) bool { return one.bot.ID == named })
}

// linked puts the apps that are told of the links in words to addresses they
// said are theirs (linksShared), of those that read what is said there.
func (on *passedOn) linked(words string, reads func(heardBy) bool) error {
	links := addressesWritten("text", words)
	if len(links) == 0 {
		return nil
	}
	installed, err := on.web.apps.installed(on.ctx)
	for _, one := range installed {
		theirs := func(link string) bool { _, ok := appOfLink(one.manifest.Features.Unfurls, link); return ok }
		if hears, _ := one.manifest.Hears("link_shared"); hears && one.installation.Org == on.me.workspace.Org && slices.ContainsFunc(links, theirs) && reads(one) {
			on.put(one.runsAt(one.manifest.Settings.Events.URL)...)
		}
	}
	return err
}

// namedOnCanvas puts the apps whose bots a call names on a canvas, which are
// told the line that does (tellDocumentMentions). A copy names whom its canvas
// does, and a version put back whom it did.
func (on *passedOn) namedOnCanvas() error {
	w, ctx, me, method := on.web, on.ctx, on.me, on.call.Method
	if !strings.Contains(strings.ToLower(method), "canvas") {
		return nil
	}
	words := strings.Join(wordsWritten(on.call), "\n")
	if method == canvasesCopyMethod || method == canvasesVersionsRestoreMethod {
		canvas := canvasdoc.Canvas{}
		file, _, err := w.canvasByID(ctx, me, arg(on.call, "canvas_id"))
		if err == nil && method == canvasesCopyMethod {
			canvas, err = w.canvasToCopy(ctx, me, file)
		} else if err == nil {
			canvas, err = w.version(ctx, me, file, on.call)
		}
		refusal := &slackapi.Error{}
		if errors.As(err, &refusal) || errors.Is(err, store.ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		for _, one := range canvasdoc.Mentions(canvas.Blocks) {
			words += "\n" + one.User
		}
	}
	installed, err := w.apps.installed(ctx)
	for _, one := range installed {
		if one.hearsItsName() && strings.Contains(words, one.bot.ID) {
			on.put(one.runsAt(one.manifest.Settings.Events.URL)...)
		}
	}
	return err
}

// reacted is an emoji put on a message, which an app's workflow it starts reads.
func (on *passedOn) reacted() error {
	channel, err := on.web.conversationCalled(on.ctx, on.me, arg(on.call, "channel"))
	refusal := &slackapi.Error{}
	if errors.As(err, &refusal) || errors.Is(err, store.ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	emoji, _, _ := strings.Cut(strings.Trim(arg(on.call, "name"), ":"), "::")
	on.starts(realtime.Event{"type": reactionAddedEvent, "user": on.me.user.ID, "reaction": emoji, "item": map[string]any{"type": "message", "channel": channel.ID}})
	return nil
}

// heard puts the apps that would be told of an event, and what it starts.
func (on *passedOn) heard(event realtime.Event) {
	on.web.apps.hearing(on.ctx, event, func(one heardBy, _ realtime.Event, _ store.User, _ bool) bool {
		on.put(one.runsAt(one.manifest.Settings.Events.URL)...)
		return true
	})
	on.starts(event)
}

// starts keeps the apps' workflows an event starts.
func (on *passedOn) starts(event realtime.Event) {
	on.web.apps.starting(on.ctx, event, false, func(_ heardBy, workflow store.Workflow, _ string, _ map[string]any) {
		one := started{title: workflow.Title, vars: on.happens(channelOfEvent(event))}
		if json.Unmarshal([]byte(workflow.Published), &one.does) == nil {
			on.begun = append(on.begun, one)
		}
	})
}

// toItsApp puts the app a command, a press, a form or a menu's words are sent
// to. One that names none is the method's to refuse.
func (on *passedOn) toItsApp() error {
	w, ctx, me, call := on.web, on.ctx, on.me, on.call
	one, address, err := heardBy{}, "", error(nil)
	switch call.Method {
	case appsCommandsRunMethod:
		return on.toItsCommand()
	case appsShortcutsRunMethod, appsUserConnectionPressMethod:
		one, err = w.used(ctx, me, arg(call, "app_id"))
	case appsHomeOpenMethod, appsThreadsStartMethod, appsContextSetMethod, appsUserConnectionConnectMethod, agentsConversationsStartMethod:
		one, err = w.used(ctx, me, arg(call, "app_id"))
		address = one.manifest.Settings.Events.URL
	case agentsConversationsActMethod:
		coded := store.AgentChannel{}
		if _, coded, err = w.agentChannel(ctx, me, arg(call, "channel_id")); err == nil {
			one, err = w.used(ctx, me, coded.App)
		}
		address = one.manifest.Settings.Events.URL
	case entitiesCommentMethod, entitiesEditMethod, entitiesActMethod:
		_, _, _, one, err = w.entityCard(ctx, me, call)
	case entitiesOpenMethod, entitiesCommentsMethod:
		_, _, _, one, err = w.entityCard(ctx, me, call)
		address = one.manifest.Settings.Events.URL
	case appsDialogsSubmitMethod, appsDialogsCancelMethod:
		_, _, one, err = w.dialogOf(ctx, call)
	case appsActionsRunMethod, appsOptionsLoadMethod, appsViewsSubmitMethod, appsViewsCloseMethod:
		what := drawn{}
		if hidden := arg(call, "ephemeral"); hidden != "" {
			what, err = w.drawnForOne(ctx, me, hidden)
		} else {
			what, err = w.drawnBy(ctx, me, call)
		}
		if one = what.one; call.Method == appsOptionsLoadMethod {
			address = one.manifest.Settings.Interactivity.Options
		}
	default:
		return nil
	}
	refusal := &slackapi.Error{}
	if errors.As(err, &refusal) || errors.Is(err, store.ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	on.put(one.runsAt(cmpOr(address, one.manifest.Settings.Interactivity.URL))...)
	return nil
}

// toItsCommand puts the apps a command may be of: two may have one of a name.
func (on *passedOn) toItsCommand() error {
	w, ctx, me, call := on.web, on.ctx, on.me, on.call
	commands, _, _, err := w.appCommands(ctx, me)
	if err != nil {
		return err
	}
	if channel, err := w.conversation(ctx, me, call); err == nil {
		commands = append(w.agentCommandsIn(ctx, me, channel), commands...)
	}
	for _, command := range commands {
		if command.Command != arg(call, "command") || arg(call, "app_id") != "" && command.App != arg(call, "app_id") {
			continue
		}
		if one, err := w.used(ctx, me, command.App); err == nil {
			on.put(one.runsAt(command.URL)...)
		}
	}
	return nil
}

// runsAt is where an app runs, outside the server: the address it is told at,
// itself where it comes for what it is told over a connection of its own, or
// the addresses its code reaches where the server runs it. An app that stays on
// the server, as one that is told nothing, has none.
func (one heardBy) runsAt(address string) []account.OutsidePlace {
	place := func(id, at string) account.OutsidePlace {
		name := quoted(one.app.Name)
		if at != "" {
			name += " (" + at + ")"
		}
		return account.OutsidePlace{ID: id, Name: name, Passed: true}
	}
	switch {
	case one.manifest.Hosted():
		places := []account.OutsidePlace{}
		for _, domain := range one.manifest.Outgoing {
			places = append(places, place(domain, domain))
		}
		return places
	case one.app.Socket:
		return []account.OutsidePlace{place(one.app.ID, "")}
	case address != "":
		return []account.OutsidePlace{place(address, address)}
	}
	return nil
}

// wordsWritten are the words a call writes, as a message's text has them:
// someone a block names by their ID is named as text names them.
func wordsWritten(call *slackapi.Call) []string {
	words := []string{}
	var walk func(name string, value any)
	walk = func(name string, value any) {
		switch held := value.(type) {
		case string:
			var inner any
			if text := strings.TrimSpace(held); (strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[")) && json.Unmarshal([]byte(text), &inner) == nil {
				walk(name, inner)
			}
			if name == "user_id" {
				held = "<@" + held + ">"
			}
			words = append(words, held)
		case []any:
			for _, one := range held {
				walk(name, one)
			}
		case map[string]any:
			for _, key := range slices.Sorted(maps.Keys(held)) {
				walk(key, held[key])
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(call.Args)) {
		if name != "token" {
			walk(name, call.Args[name])
		}
	}
	return words
}
