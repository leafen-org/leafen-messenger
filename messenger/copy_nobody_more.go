package messenger

import (
	"context"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A channel may be shared with an organization whose people only post in it, and
// bring nobody more of theirs in. The server keeping it refuses whoever it is
// told came; it also says so to the copy — as the invitation is taken and
// approved, as that is changed, and as either server starts
// (federation_members_check.go) —, which refuses them itself then
// (store/copy_nobody_more.go), whether or not that server is there, and has the
// screens say so where people are picked.

// refuseNobodyMore is the refusal of whoever would come into such a copy.
func refuseNobodyMore() error { return slackapi.Refuse("nobody_more_by_its_keeper") }

// bringsNobody says whether the organization a caller is of brings nobody more into
// a channel: this one into a copy, another into one kept here.
func bringsNobody(ctx context.Context, me caller, channel store.Channel) (bool, error) {
	if me.remote == "" || channel.Copy {
		return channel.NobodyMore, nil
	}
	return me.data.Limited(ctx, channel.PK, me.remote)
}

// refusedAdding is why whoever may not add people to a channel doesn't.
func refusedAdding(channel store.Channel) error {
	if channel.NobodyMore {
		return refuseNobodyMore()
	}
	return slackapi.Refuse("restricted_action")
}

// heardNobodyMore keeps the word of a copy's keeper on whether it lets more of
// this organization's people in, and has the screens know. A server of before
// says nothing of it (nil), and the copy stays as it is.
func (w *web) heardNobodyMore(ctx context.Context, data *store.Store, conversation int64, nobody *bool) error {
	if nobody == nil {
		return nil
	}
	changed := false
	if err := data.Write(ctx, func(writer *store.Writer) (err error) {
		changed, err = writer.LetNobodyMore(conversation, *nobody)
		return err
	}); err != nil || !changed {
		return err
	}
	channel, err := data.ChannelByPK(ctx, 0, conversation)
	if err != nil {
		return err
	}
	if accounts, err := data.MemberAccounts(ctx, conversation); err == nil {
		w.live.Send(accounts, realtime.Event(slackapi.Fields(channelRulesChangedEventWire{Type: channelRulesChangedEvent, Channel: channel.ID, NobodyMoreByHost: nobody})))
	}
	return nil
}

// tellNobodyMore tells a server whether it brings more of its people into a
// channel kept here, as that is changed: with who is in it, as when it starts.
func (f *federation) tellNobodyMore(ctx context.Context, data *store.Store, server, channel string) {
	if err := f.sayMembers(ctx, data, server, channel); err == nil {
		f.send(server)
	}
}
