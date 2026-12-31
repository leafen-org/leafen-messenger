package messenger

import (
	"context"
	"encoding/json"
	"strconv"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A conversation's own message history, in its details' Settings: who may set
// it follows the workspace's retention override (none; members for private
// channels and direct messages, owners for public ones; administrators for
// public and private channels).

// retentionChangedSubtype is the line a conversation keeps when its message
// history changes, saying who changed it and to what.
const retentionChangedSubtype = "retention_changed"

func (w *web) registerConversationRetention(api *slackapi.API) {
	api.Handle(conversationsRetentionInfoMethod, reading(w.conversationRetention))
	api.Handle(conversationsRetentionSetMethod, changing(w.setConversationRetention))
}

// retentionEditor says whether someone with a role may set a kind of
// conversation's own message history, by the workspace's override.
func retentionEditor(override, role, kind string) bool {
	owner := role == "owner" || role == "primary_owner"
	switch override {
	case "member":
		return kind == "public" && owner || kind == "private" || kind == "im" || kind == "mpim"
	case "admin":
		return (kind == "public" || kind == "private") && isAdmin(role)
	}
	return false
}

// retentionOf is a conversation the caller is in and may set the message
// history of, with whether they may.
func (w *web) retentionOf(ctx context.Context, call *slackapi.Call) (caller, store.Channel, bool, error) {
	me, _, err := w.withRole(ctx, call)
	if err != nil {
		return me, store.Channel{}, false, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return me, channel, false, err
	}
	if !channel.IsMember && channel.Kind != "im" && channel.Kind != "mpim" {
		return me, channel, false, slackapi.Refuse("not_in_channel")
	}
	me, role, err := asIn(ctx, me, channel)
	if err != nil {
		return me, channel, false, err
	}
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return me, channel, false, err
	}
	return me, channel, retentionEditor(set.RetentionOverride, role, channel.Kind), nil
}

// conversationRetention says a conversation's message history: its own
// period (0 for good) or the workspace's, and whether the caller may set it.
func (w *web) conversationRetention(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, may, err := w.retentionOf(ctx, call)
	if err != nil {
		return nil, err
	}
	days, own, workspaces, err := messageHistory(ctx, me, channel)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(conversationsRetentionAnswer{CanEdit: may, IsCustom: own, DurationDays: days, WorkspaceDurationDays: workspaces}), nil
}

// messageHistory is for how many days a conversation keeps its messages by
// its own setting, whether it has one, and by its workspace's; 0 for good.
func messageHistory(ctx context.Context, me caller, channel store.Channel) (days int, own bool, workspaces int, err error) {
	if days, own, err = me.data.Retention(ctx, channel.PK); err != nil {
		return 0, false, 0, err
	}
	rules, err := rulesOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return 0, false, 0, err
	}
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	return days, own, keeps{rules: rules, settings: set}.messageDays(channel.Kind), err
}

// setConversationRetention sets a conversation's message history — the
// workspace's (use_default), for good (0 days) or so many days — and says
// so in the conversation.
func (w *web) setConversationRetention(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, may, err := w.retentionOf(ctx, call)
	if err != nil {
		return nil, err
	}
	if !may {
		return nil, slackapi.Refuse("restricted_action")
	}
	if channel.Archived {
		return nil, slackapi.Refuse("is_archived")
	}
	var days *int
	said := "default"
	if arg(call, "use_default") != "true" {
		n, err := number(call, "duration_days", -1)
		if err != nil || n < 0 || n > 36_500 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		days, said = &n, strconv.Itoa(n)
	}
	kept, _ := json.Marshal(map[string]string{"retention_days": said})
	var ts int64
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := w.setRetention(writer, me, channel, days); err != nil {
			return err
		}
		ts, err = writer.Post(store.Message{Conversation: channel.PK, User: me.user.PK, Subtype: retentionChangedSubtype, Metadata: string(kept), At: w.now()})
		return err
	}); err != nil {
		return nil, err
	}
	w.sendMessage(ctx, me, channel, map[string]any{"type": "message", "subtype": retentionChangedSubtype, "user": me.user.ID, "text": "", "ts": store.TS(ts), "retention_days": said})
	return slackapi.Result{}, nil
}
