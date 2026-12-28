package messenger

import (
	"context"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// An archived channel: its people still give it another name and leave it,
// nothing said in it about either — it takes no more messages —, while its
// topic and description stay as they were. A copy of another server's channel,
// frozen as its sharing ended, keeps its name.

// keptChannel is a channel the caller sees, archived or not, for what may
// still be changed of an archived one.
func (w *web) keptChannel(ctx context.Context, me caller, call *slackapi.Call) (store.Channel, error) {
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return channel, err
	}
	switch {
	case channel.Kind != "public" && channel.Kind != "private":
		return channel, slackapi.Refuse("method_not_supported_for_channel_type")
	case channel.Frozen:
		return channel, slackapi.Refuse("channel_frozen")
	}
	return channel, nil
}

// renameArchived gives an archived channel another name with no line in
// it; whoever sees it hears of the name.
func (w *web) renameArchived(ctx context.Context, me caller, channel store.Channel, name string) (slackapi.Result, error) {
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return w.nameChannel(writer, me, channel, name) }); err != nil {
		return nil, err
	}
	w.tellRenamed(ctx, me, channel, name)
	now, err := me.data.ChannelByPK(ctx, me.user.PK, channel.PK)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(conversationsChannelAnswer{Channel: conversationObject(me, now, nil)}), nil
}
