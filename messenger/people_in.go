package messenger

import (
	"context"
	"encoding/json"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// joining is people coming into a channel, in two halves (said_set.go).
type joining struct {
	channel store.Channel
	people  []store.Person
	// lines says whether each comes in with a line of joining, where shown says
	// their workspace shows them or the channel does all the same.
	lines, shown bool
	// elsewhere is a channel another server keeps, which let them in.
	elsewhere bool
	// joined are who came in, by their IDs, and their line's time, 0 for none.
	joined map[string]int64
}

// addPeople puts those of the people who aren't in a channel into it, each
// with a join line naming the caller, and answers the channel as it is then.
func (w *web) addPeople(ctx context.Context, me caller, channel store.Channel, people []store.Person) (store.Channel, error) {
	return w.bringIn(ctx, me, channel, people, true)
}

// bringIn is addPeople, with the join lines (lines) or without them: a code
// channel's first members come in with none.
func (w *web) bringIn(ctx context.Context, me caller, channel store.Channel, people []store.Person, lines bool) (store.Channel, error) {
	shown, err := joinLinesShown(ctx, me.data, me.workspace.ID)
	if err != nil {
		return channel, err
	}
	one := joining{channel: channel, people: people, lines: lines, shown: shown}
	// A channel another server keeps lets them in there first, and says so
	// in the channel itself. Those it let in before it refused one, or could be
	// reached no more, are in it here too.
	host, elsewhere := w.hostElsewhere(ctx, me.data, channel)
	var refused error
	if one.elsewhere = elsewhere; elsewhere {
		one.people, refused = w.joinElsewhere(ctx, me, host, channel, people)
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return w.keepJoined(writer, me, &one) }); err != nil {
		return channel, err
	} else if len(one.joined) == 0 {
		return channel, refused
	}
	if channel, err = w.tellJoined(ctx, me, one); err != nil {
		return channel, err
	}
	return channel, refused
}

func (w *web) keepJoined(writer *store.Writer, me caller, one *joining) error {
	inviter, err := json.Marshal(map[string]string{"inviter": me.user.ID})
	if err != nil {
		return err
	}
	now, channel := w.now(), one.channel.PK
	one.joined = map[string]int64{}
	for _, person := range one.people {
		if member, err := writer.IsMember(channel, person.PK); err != nil {
			return err
		} else if member {
			continue
		}
		// Whom its host let in is in it, whatever it said of others since.
		join := writer.Join
		if one.elsewhere {
			join = writer.JoinInvited
		}
		if err := join(channel, person.PK, now); err != nil {
			return restrictedRefusal(err)
		}
		// Whoever comes in by themselves is let in by nobody.
		if person.PK != me.user.PK {
			if err := writer.LetIn(me.workspace.ID, person.PK, channel); err != nil {
				return err
			}
		}
		if err := recordCame(writer, channel, person.PK, me.user.PK, now); err != nil {
			return err
		}
		if said, err := writer.JoinLineSaid(channel, true, one.shown); err != nil {
			return err
		} else if !said || one.elsewhere || !one.lines {
			// In, with no line: 0 for its line's time.
			one.joined[person.ID] = 0
			continue
		}
		line := store.Message{Conversation: channel, User: person.PK, Subtype: "channel_join", At: now}
		if person.PK != me.user.PK && me.user.ID != "" {
			line.Metadata = string(inviter)
		}
		ts, err := writer.Post(line)
		if err != nil {
			return err
		}
		if err := writer.ReadUpTo([]store.ReadPosition{{Conversation: channel, User: person.PK, TS: ts}}); err != nil {
			return err
		}
		one.joined[person.ID] = ts
	}
	return nil
}

func (w *web) tellJoined(ctx context.Context, me caller, one joining) (store.Channel, error) {
	channel, err := me.data.ChannelByPK(ctx, me.user.PK, one.channel.PK)
	if err != nil {
		return channel, err
	}
	for _, person := range one.people {
		w.canvases.recheckPerson(person.PK)
	}
	for id, ts := range one.joined {
		if ts > 0 {
			message := joinMessage(id, ts)
			if id != me.user.ID && me.user.ID != "" {
				message["inviter"] = me.user.ID
			}
			w.sendMessage(ctx, me, channel, message)
		}
		if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
			event := realtime.Event{"type": "member_joined_channel", "user": id, "channel": channel.ID, "channel_type": memberChannelType(channel.Kind), "team": me.workspace.ID}
			if id != me.user.ID && me.user.ID != "" {
				event["inviter"] = me.user.ID
			}
			w.live.Send(accounts, event)
		}
		w.personJoined(ctx, me, id, channel)
	}
	return channel, nil
}
