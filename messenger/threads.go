package messenger

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/nameform"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// registerMore adds the methods that change or follow messages: threads,
// reactions, edits and deletions.
func (w *web) registerMore(api *slackapi.API) {
	api.Handle(conversationsRepliesMethod, reading(w.conversationsReplies))
	api.Handle(reactionsAddMethod, changing(w.reactionsAdd))
	api.Handle(chatDeleteAttachmentMethod, changing(w.chatDeleteAttachment))
	api.Handle(chatInfosMethod, reading(w.chatInfos))
	api.Handle(reactionsRemoveMethod, changing(w.reactionsRemove))
	api.Handle(chatUpdateMethod, changing(w.chatUpdate))
	api.Handle(chatDeleteMethod, changing(w.chatDelete))
	api.Handle(chatDeleteFilesMethod, reading(w.chatDeleteFiles))
}

// message is the message a call names by its channel and its "ts" (or, for
// the reactions methods, "timestamp"), as its caller sees it.
func (w *web) message(ctx context.Context, me caller, call *slackapi.Call, field string) (store.Channel, store.Stored, error) {
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return channel, store.Stored{}, err
	}
	ts, ok := store.ParseTS(arg(call, field))
	if !ok {
		return channel, store.Stored{}, slackapi.Refuse("message_not_found")
	}
	message, err := me.data.Message(ctx, channel.PK, ts)
	if errors.Is(err, store.ErrNotFound) || (err == nil && message.Deleted) {
		return channel, message, slackapi.Refuse("message_not_found")
	}
	return channel, message, err
}

func (w *web) conversationsReplies(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if !readable(me, channel) {
		return nil, slackapi.Refuse("not_in_channel")
	}
	thread, ok := store.ParseTS(arg(call, "ts"))
	if !ok {
		return nil, slackapi.Refuse("thread_not_found")
	}
	parent, err := me.data.Message(ctx, channel.PK, thread)
	// The ts of a reply reads its thread, as its parent's does.
	if err == nil && parent.ThreadTS != 0 && parent.ThreadTS != parent.TS {
		parent, err = me.data.Message(ctx, channel.PK, parent.ThreadTS)
	}
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("thread_not_found")
	}
	if err != nil {
		return nil, err
	}
	bounds, err := timeBounds(call)
	if err != nil {
		return nil, err
	}
	limit := 1000
	if text := arg(call, "limit"); text != "" {
		if n, err := strconv.Atoi(text); err == nil && n > 0 {
			limit = min(n, 1000)
		}
	}
	var after int64
	if text := arg(call, "cursor"); text != "" {
		if after, ok = store.ParseTS(text); !ok {
			return nil, slackapi.Refuse("invalid_cursor")
		}
	}
	var page []store.Stored
	more := false
	// The parent first, whatever the times asked; its replies after it, those
	// between oldest and latest.
	if after == 0 {
		page = []store.Stored{parent}
	}
	if parent.ThreadTS != 0 {
		replies, further, err := me.data.RepliesIn(ctx, channel.PK, parent.TS, max(after, parent.TS), bounds, limit-len(page))
		if err != nil {
			return nil, err
		}
		page, more = append(page, replies...), further
	}
	next := ""
	if more && len(page) > 0 {
		next = store.TS(page[len(page)-1].TS)
	}
	if flag(call, "brief") {
		messages, err := w.messageObjects(ctx, me, channel, page, true)
		if err != nil {
			return nil, err
		}
		return slackapi.Result{"messages": messages, "has_more": more, "response_metadata": conversationsCursorWire{NextCursor: next}}, nil
	}
	messages, err := w.messageRecords(ctx, me, channel, page)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(conversationsRepliesAnswer{Messages: messages, HasMore: more, ResponseMetadata: nextPage(next)}), nil
}

// emojiRule is what a reaction's name may be: an emoji's short name without
// its colons, with a skin tone after it or not.
// (100 letters at most before the skin tone, counted apart — bounded_rules.go.)
var emojiRule = boundedRule{rule: regexp.MustCompile(`^` + nameform.Emoji + `(::skin-tone-[2-6])?$`), most: 100, counted: beforeSkinTone}

func (w *web) react(ctx context.Context, call *slackapi.Call, add bool) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, message, err := w.message(ctx, me, call, "timestamp")
	if err != nil {
		return nil, err
	}
	if !readable(me, channel) {
		return nil, slackapi.Refuse("not_in_channel")
	}
	if host, elsewhere := w.hostElsewhere(ctx, me.data, channel); elsewhere {
		if _, err := w.forward(ctx, me, host, channel, "reaction.set", map[string]any{"ts": store.TS(message.TS), "name": strings.Trim(arg(call, "name"), ":"), "add": add}); err != nil {
			return nil, err
		}
		return slackapi.Result{}, nil
	}
	return slackapi.Result{}, w.putReaction(ctx, me, me.user, channel, message, arg(call, "name"), add)
}

// putReaction puts a reaction on a message the caller may react to, or takes
// it off, as who reacts — the caller, or a workflow's bot.
func (w *web) putReaction(ctx context.Context, me caller, who store.User, channel store.Channel, message store.Stored, name string, add bool) error {
	if add {
		if err := w.unpartedIn(ctx, me, channel, ""); err != nil {
			return err
		}
	}
	name = strings.Trim(name, ":")
	if !emojiRule.MatchString(name) {
		return slackapi.Refuse("invalid_name")
	}
	err := me.data.Write(ctx, func(writer *store.Writer) error {
		reacted, err := writer.Reacted(channel.PK, message.TS, name, who.PK)
		if err != nil {
			return err
		}
		if add {
			if reacted {
				return slackapi.Refuse("already_reacted")
			}
			if err := writer.RoomToReact(channel.PK, message.TS, name, who.PK); err != nil {
				return noRoomToReact(err)
			}
			return writer.React(channel.PK, message.TS, name, who.PK, w.now())
		}
		if !reacted {
			return slackapi.Refuse("no_reaction")
		}
		_, err = writer.Unreact(channel.PK, message.TS, name, who.PK)
		return err
	})
	if err != nil {
		return err
	}
	kind := reactionAddedEvent
	if !add {
		kind = reactionRemovedEvent
	}
	author := ""
	if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{message.User}); err == nil {
		if person, ok := people[message.User]; ok {
			author = person.ID
		}
	}
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, me.telling(realtime.Event(slackapi.Fields(reactionEventWire{Type: kind, User: who.ID, Reaction: name, ItemUser: author,
			Item: reactionEventItemWire{Type: "message", Channel: channel.ID, TS: store.TS(message.TS)}, EventTS: store.TS(w.now().UnixMicro())}))))
	}
	if add && who.PK == me.user.PK {
		w.happened(ctx, me, store.Watch{Kind: workflowdoc.Reaction, Target: channel.PK}, w.reactionHappened(me, author, channel, message, name))
	}
	return nil
}

func (w *web) reactionsAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.react(ctx, call, true)
}

func (w *web) reactionsRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.react(ctx, call, false)
}

func (w *web) chatUpdate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, message, err := w.message(ctx, me, call, "ts")
	if err != nil {
		return nil, err
	}
	// What an archived channel says stays as it is.
	if channel.Archived {
		return nil, slackapi.Refuse("is_inactive")
	}
	if alone, on := broadcastAsked(call); alone {
		return w.broadcastReply(ctx, me, channel, message, call, on)
	}
	if host, elsewhere := w.hostElsewhere(ctx, me.data, channel); elsewhere {
		if message.User != me.user.PK {
			return nil, slackapi.Refuse("cant_update_message")
		}
		if me.app == "" {
			if err := w.editable(ctx, me, channel, message); err != nil {
				return nil, err
			}
		}
		return w.editElsewhere(ctx, me, host, channel, message, call)
	}
	// What a workflow posted, its managers change while the workspace lets
	// them (admin › permissions).
	if postedByWorkflow(message) && me.app == "" {
		if may, err := w.workflowMessageRight(ctx, me, channel, message, false); err != nil || !may {
			return nil, errors.Join(err, slackapi.Refuse("cant_update_message"))
		}
		return w.editMessage(ctx, me, channel, message, call, false)
	}
	if me.app == "" {
		if err := w.editable(ctx, me, channel, message); err != nil {
			return nil, err
		}
	}
	// An app changes what its bot or it for someone wrote, nobody else's.
	if message.User != me.user.PK || message.Bot != me.bot || (message.Subtype != "" && message.Subtype != "thread_broadcast") {
		return nil, slackapi.Refuse("cant_update_message")
	}
	return w.editMessage(ctx, me, channel, message, call, false)
}

// editable refuses a message its writer may change no more, by the rules of
// where it stands.
func (w *web) editable(ctx context.Context, me caller, channel store.Channel, message store.Stored) error {
	places, err := channelHolds(ctx, me, channel)
	if err != nil {
		return err
	}
	closed, err := anyRule(ctx, me.data, places, func(set rules) bool {
		return set.Edits == 0 || set.Edits > 0 && w.now().Sub(time.UnixMicro(message.TS)) > time.Duration(set.Edits)*time.Minute
	})
	if err == nil && closed {
		err = slackapi.Refuse("edit_window_closed")
	}
	return err
}

// deletable refuses whoever may not delete a message: its writer may, where
// the workspace has them, and its administrators any in a channel they are
// in — an app's bot's among them —, by the account types; a workflow's as the
// workspace says. A guest deletes none (guests.go), and nobody one of another
// organization's people, in a channel shared with it (taken_away.go).
func (w *web) deletable(ctx context.Context, me caller, channel store.Channel, message store.Stored) error {
	own := message.User == me.user.PK && message.Bot == me.bot
	if me.app != "" {
		if own {
			return nil
		}
		return slackapi.Refuse("cant_delete_message")
	}
	if ours, err := fromHere(ctx, me.data, message.User); err != nil {
		return err
	} else if !ours {
		return slackapi.Refuse("cant_delete_message")
	}
	me, role, err := asIn(ctx, me, channel)
	if err != nil {
		return err
	}
	if isAdmin(role) && (own || channel.IsMember && (channel.Kind == "public" || channel.Kind == "private")) {
		return nil
	}
	if postedByWorkflow(message) {
		if may, err := w.workflowMessageRight(ctx, me, channel, message, true); err != nil || may {
			return err
		}
	}
	if !own {
		return slackapi.Refuse("cant_delete_message")
	}
	places, err := channelHolds(ctx, me, channel)
	if err != nil {
		return err
	}
	kept, err := anyRule(ctx, me.data, places, func(set rules) bool { return set.Deletes == "admins" })
	if err == nil && kept {
		err = slackapi.Refuse("restricted_action")
	}
	return err
}
