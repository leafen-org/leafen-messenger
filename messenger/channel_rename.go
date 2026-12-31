package messenger

import (
	"context"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// conversationsRename gives a channel a new name, under the rule a new
// channel's name follows, as who may rename it (mayRename).
func (w *web) conversationsRename(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, name, err := w.renamed(ctx, call)
	if err != nil {
		return nil, err
	}
	if channel.Kind == "mpim" {
		return w.nameGroup(ctx, me, call, channel)
	}
	return w.renameChannel(ctx, me, channel, name)
}

// renamed is which channel a conversations.rename gives which name — a group
// conversation's its own method looks at (nameGroup) —; a refusal where it
// can't.
func (w *web) renamed(ctx context.Context, call *slackapi.Call) (me caller, channel store.Channel, name string, err error) {
	if me, err = w.people.member(ctx, call); err != nil {
		return me, channel, "", err
	}
	if group, err := w.conversation(ctx, me, call); err == nil && group.Kind == "mpim" {
		return me, group, "", nil
	}
	if channel, err = w.keptChannel(ctx, me, call); err != nil {
		return me, channel, "", err
	}
	if may, err := w.mayRename(ctx, me, channel); err != nil {
		return me, channel, "", err
	} else if !may && !channel.IsMember {
		return me, channel, "", slackapi.Refuse("not_in_channel")
	} else if !may {
		return me, channel, "", slackapi.Refuse("not_authorized")
	}
	name, err = channelName(call)
	if _, notCode := me.data.AgentChannelOf(ctx, channel.PK); notCode == nil {
		name, err = arg(call, "name"), codeNameAllowed(arg(call, "name"))
	}
	if err != nil {
		return me, channel, name, err
	}
	return me, channel, name, w.nameFree(ctx, me, channel, name)
}

// mayRename says whether the caller gives a channel another name: an
// administrator any public channel and a private one they are in, a channel
// manager their own — an app one it made —, and in a code channel whoever is
// in it. The workspace's general channel is its administrators' alone to
// rename, and a guest or a frontline member renames none. The screens ask it
// to offer it (rulesObject).
func (w *web) mayRename(ctx context.Context, me caller, channel store.Channel) (bool, error) {
	_, role, err := asIn(ctx, me, channel)
	if err != nil || isGuest(role) {
		return false, err
	}
	if frontline, err := me.data.IsFrontline(ctx, me.workspace.Org, me.user.PK); err != nil || frontline {
		return false, err
	}
	if isAdmin(role) {
		return channel.IsMember || channel.Kind == "public", nil
	}
	if !channel.IsMember || channel.General {
		return false, nil
	}
	if _, notCode := me.data.AgentChannelOf(ctx, channel.PK); notCode == nil {
		return true, nil
	}
	return w.mayManage(ctx, me, channel)
}

// nameFree refuses a channel a name another has where it is; a code channel
// may share its name with others (agent_channel_name.go).
func (w *web) nameFree(ctx context.Context, me caller, channel store.Channel, name string) error {
	if name == channel.Name {
		return nil
	}
	if _, notCode := me.data.AgentChannelOf(ctx, channel.PK); notCode == nil {
		return nil
	}
	taken, err := me.data.NameTakenIn(ctx, me.workspace.Org, name, w.channelPlaces(ctx, me, channel), channel.PK)
	if err == nil && taken {
		err = slackapi.Refuse("name_taken")
	}
	return err
}

// renameChannel gives a channel another name and tells whoever sees it.
func (w *web) renameChannel(ctx context.Context, me caller, channel store.Channel, name string) (slackapi.Result, error) {
	if name == channel.Name {
		return slackapi.Answer(conversationsChannelAnswer{Channel: conversationObject(me, channel, nil)}), nil
	}
	if err := w.nameFree(ctx, me, channel, name); err != nil {
		return nil, err
	}
	if channel.Archived {
		return w.renameArchived(ctx, me, channel, name)
	}
	one := w.renaming(me, channel, name)
	said, err := w.saySet(ctx, me, channel, one.change, one.subtype, one.text, one.fields)
	if err != nil {
		return nil, err
	}
	w.tellRenamed(ctx, me, channel, name)
	return slackapi.Answer(conversationsChannelAnswer{Channel: conversationObject(me, said, nil)}), nil
}

// renaming is a channel given another name, with the line that says so.
func (w *web) renaming(me caller, channel store.Channel, name string) saidSet {
	return saidSet{channel: channel, change: func(writer *store.Writer) error { return w.nameChannel(writer, me, channel, name) },
		subtype: "channel_name", text: "renamed the channel from \"" + channel.Name + "\" to \"" + name + "\"",
		fields: map[string]string{"old_name": channel.Name, "name": name}}
}

// nameChannel keeps a channel's new name, as its people or an administrator
// gave it.
func (w *web) nameChannel(writer *store.Writer, me caller, channel store.Channel, name string) error {
	if err := writer.Rename(channel.PK, name); err != nil {
		return err
	}
	was := channel.Name
	channel.Name = name
	return w.audit(writer, me, "channel_rename", channelEntity(channel), map[string]any{"previous_value": was, "new_value": name})
}

// tellRenamed tells whoever sees a channel its new name.
func (w *web) tellRenamed(ctx context.Context, me caller, channel store.Channel, name string) {
	kind := "group_rename"
	if channel.Kind == "public" {
		kind = "channel_rename"
	}
	w.tellChannel(ctx, me, channel, realtime.Event{"type": kind, "channel": map[string]any{"id": channel.ID, "name": name, "created": channel.CreatedAt}})
}
