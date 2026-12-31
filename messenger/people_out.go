package messenger

import (
	"context"
	"encoding/json"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// leaving is someone taken out of a channel, in two halves (said_set.go).
type leaving struct {
	channel store.Channel
	target  store.Person
	// aside keeps their place, with no line, for someone another server took out
	// of its workspace.
	aside bool
	// shown says whether their workspace shows lines of leaving, and elsewhere
	// that another server keeps the channel.
	shown, elsewhere bool
	// left says whether they were in it, and line is their line's time, 0 for none.
	left bool
	line int64
}

// takeOut takes someone out of a channel; they and its people hear of it,
// and a line says so where leaving says one — Slack's channel_leave, as when
// they leave by themselves, with who took them out for the screens (remover); a
// channel another server keeps says it there.
func (w *web) takeOut(ctx context.Context, me caller, channel store.Channel, target store.Person) error {
	return w.takeOutBy(ctx, me, channel, target, false)
}

// takeOutBy is takeOut, with no line and the place kept for someone another server
// took out of its workspace (aside).
func (w *web) takeOutBy(ctx context.Context, me caller, channel store.Channel, target store.Person, aside bool) error {
	one, err := w.leavingOf(ctx, me, channel)
	if err != nil {
		return err
	}
	one.target, one.aside = target, aside
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := w.keepTakenOut(writer, me, &one); err != nil || one.left {
			return err
		}
		// Refused in the write, so an agent's person is not asked for nothing.
		return slackapi.Refuse("not_in_channel")
	}); err != nil {
		return err
	}
	w.tellTakenOut(ctx, me, one)
	return nil
}

// leavingOf is what taking anyone out of a channel goes by.
func (w *web) leavingOf(ctx context.Context, me caller, channel store.Channel) (leaving, error) {
	shown, err := joinLinesShown(ctx, me.data, me.workspace.ID)
	_, elsewhere := w.hostElsewhere(ctx, me.data, channel)
	return leaving{channel: channel, shown: shown, elsewhere: elsewhere}, err
}

// removed says whether another took them out: nobody did where a rule or
// another server did (no user), or they did themselves.
func (one leaving) removed(me caller) bool { return me.user.ID != "" && me.user.PK != one.target.PK }

// keepTakenOut takes one person out of one channel, in the write it is given; every
// way of it comes here.
func (w *web) keepTakenOut(writer *store.Writer, me caller, one *leaving) (err error) {
	channel, target := one.channel.PK, one.target
	// Who of another organization is in a channel is said by the server that
	// keeps it alone: taken out of the copy here, they would read on there.
	if one.elsewhere && target.Kind == "remote" {
		return slackapi.Refuse("channel_kept_elsewhere")
	}
	if one.aside {
		one.left, err = writer.SetAside(channel, target.PK, me.workspace.ID)
		return err
	}
	if one.left, err = writer.GoesOut(channel, target.PK); err != nil || !one.left {
		return err
	}
	if err := recordLeft(writer, channel, target.PK, me.user.PK, w.now()); err != nil || one.elsewhere {
		return err
	}
	if said, err := writer.JoinLineSaid(channel, false, one.shown); err != nil || !said {
		return err
	}
	gone := store.Message{Conversation: channel, User: target.PK, Subtype: "channel_leave", At: w.now()}
	if one.removed(me) {
		by, err := json.Marshal(map[string]string{"remover": me.user.ID})
		if err != nil {
			return err
		}
		gone.Metadata = string(by)
	}
	one.line, err = writer.Post(gone)
	return err
}

func (w *web) tellTakenOut(ctx context.Context, me caller, one leaving) {
	channel, target := one.channel, one.target
	if one.line > 0 {
		message := map[string]any{"type": "message", "subtype": "channel_leave", "user": target.ID, "text": "", "ts": store.TS(one.line)}
		if one.removed(me) {
			message["remover"] = me.user.ID
		}
		w.sendMessage(ctx, me, channel, message)
	}
	w.canvases.recheckPerson(target.PK)
	gone := leftEvent(channel, target.ID, me.user.ID)
	if target.AccountID != "" {
		w.live.Send([]string{target.AccountID}, gone)
	} else {
		// A bot has no screens: its app hears it all the same.
		w.live.Send(nil, gone)
	}
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		event := realtime.Event{"type": "member_left_channel", "user": target.ID, "channel": channel.ID,
			"channel_type": memberChannelType(channel.Kind), "team": me.workspace.ID}
		if me.remote != "" {
			event[toldByKey] = me.remote
		}
		w.live.Send(accounts, event)
	}
}

// keepToGroups takes out of a private channel kept to some groups its people in
// none of them, in the write that changes who they are — a group linked or let
// go, people out of one —, so nobody reads on between the two; of those named
// alone, where any are. Whom it took out is told once that write stands.
func (w *web) keepToGroups(ctx context.Context, writer *store.Writer, me caller, channel store.Channel, named []int64) ([]leaving, error) {
	outside, err := writer.MembersOutsideGroups(channel.PK)
	if err != nil {
		return nil, err
	}
	if named != nil {
		outside = slices.DeleteFunc(outside, func(user int64) bool { return !slices.Contains(named, user) })
	}
	if len(outside) == 0 {
		return nil, nil
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, outside)
	if err != nil {
		return nil, err
	}
	each, err := w.leavingOf(ctx, me, channel)
	if err != nil {
		return nil, err
	}
	gone := []leaving{}
	for _, user := range outside {
		one, known := each, false
		if one.target, known = people[user]; !known {
			continue
		}
		if err := w.keepTakenOut(writer, me, &one); err != nil {
			return nil, err
		}
		if one.left {
			gone = append(gone, one)
		}
	}
	return gone, nil
}

// leaveKept is keepToGroups of the channels kept to a user group, as some
// people are out of it.
func (w *web) leaveKept(ctx context.Context, writer *store.Writer, me caller, group string, left []int64) ([]leaving, error) {
	if len(left) == 0 {
		return nil, nil
	}
	channels, err := writer.RestrictedTo(group)
	if err != nil {
		return nil, err
	}
	all := []leaving{}
	for _, pk := range channels {
		channel, err := me.data.ChannelByPK(ctx, me.user.PK, pk)
		if err != nil {
			return nil, err
		}
		gone, err := w.keepToGroups(ctx, writer, me, channel, left)
		if err != nil {
			return nil, err
		}
		all = append(all, gone...)
	}
	return all, nil
}
