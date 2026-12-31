package messenger

import (
	"context"
	"encoding/json"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What takes several steps is kept in one write, so it is done whole or not at
// all, and people are told of it once that write stands. Each step is therefore
// in two halves: what it keeps, in a write it is given (keepSet here; a channel
// made, keepMade; people coming in, keepJoined; one taken out, keepTakenOut), and
// what it tells (tellSet, tellMade, tellJoined, tellTakenOut). A step that goes alone
// does both by itself (saySet, makeConversation, bringIn, takeOut).

// saidSet is a change of a channel with the line in it that says so.
type saidSet struct {
	channel       store.Channel
	change        func(*store.Writer) error
	subtype, text string
	fields        map[string]string
	// ts is its line's time, once kept.
	ts int64
}

// saySet changes a channel and posts the line saying so, with its fields,
// to its people; it answers the channel as it now is.
func (w *web) saySet(ctx context.Context, me caller, channel store.Channel, change func(*store.Writer) error,
	subtype, text string, fields map[string]string) (store.Channel, error) {
	one := saidSet{channel: channel, change: change, subtype: subtype, text: text, fields: fields}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return w.keepSet(writer, me, &one) }); err != nil {
		return channel, err
	}
	return w.tellSet(ctx, me, one)
}

func (w *web) keepSet(writer *store.Writer, me caller, one *saidSet) error {
	if err := one.change(writer); err != nil {
		return err
	}
	metadata, err := json.Marshal(one.fields)
	if err != nil {
		return err
	}
	if one.ts, err = writer.Post(store.Message{Conversation: one.channel.PK, User: me.user.PK, Subtype: one.subtype, Text: one.text,
		Metadata: string(metadata), At: w.now()}); err != nil {
		return err
	}
	return writer.ReadOwn(one.channel.PK, me.user.PK, 0, one.ts)
}

func (w *web) tellSet(ctx context.Context, me caller, one saidSet) (store.Channel, error) {
	now, err := me.data.ChannelByPK(ctx, me.user.PK, one.channel.PK)
	if err != nil {
		return one.channel, err
	}
	message := map[string]any{"type": "message", "subtype": one.subtype, "user": me.user.ID, "text": one.text, "ts": store.TS(one.ts)}
	for key, value := range one.fields {
		message[key] = value
	}
	w.sendMessage(ctx, me, now, message)
	return now, nil
}
