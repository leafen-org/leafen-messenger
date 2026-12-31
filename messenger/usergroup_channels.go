package messenger

import (
	"context"
	"errors"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// fillGroup brings people into a group's channels, in the write that changes
// it, while it is on: those who came into it into all of them, and everyone
// into those it was given. Whom a channel doesn't let in — one kept to other
// groups, or in none of its workspaces (channel_places.go) — is left out of
// it, as company groups leave them. Those of a channel another server keeps,
// which lets them in there first, are only answered (elsewhere).
func (w *web) fillGroup(ctx context.Context, writer *store.Writer, me caller, was, is store.GroupKept) (came, elsewhere []joining, err error) {
	if !is.On {
		return nil, nil, nil
	}
	shown, err := joinLinesShown(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, nil, err
	}
	for _, id := range is.Channels {
		users := is.Users
		if slices.Contains(was.Channels, id) {
			users = away(is.Users, was.Users)
		}
		if len(users) == 0 {
			continue
		}
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
		if errors.Is(err, store.ErrNotFound) || (err == nil && (channel.Archived || channel.NobodyMore)) {
			continue
		} else if err != nil {
			return nil, nil, err
		}
		people, err := me.data.PeopleByPK(ctx, me.workspace, users)
		if err != nil {
			return nil, nil, err
		}
		one := joining{channel: channel, lines: true, shown: shown}
		for _, user := range users {
			person, known := people[user]
			if !known || person.Deactivated {
				continue
			}
			if err := writer.MayJoin(channel.PK, user); errors.Is(err, store.ErrRestricted) || errors.Is(err, store.ErrNotInPlaces) {
				continue
			} else if err != nil {
				return nil, nil, err
			}
			one.people = append(one.people, person)
		}
		if _, other := w.hostElsewhere(ctx, me.data, channel); other {
			elsewhere = append(elsewhere, one)
			continue
		}
		if err := w.keepJoined(writer, me, &one); err != nil {
			return nil, nil, err
		}
		if len(one.joined) > 0 {
			came = append(came, one)
		}
	}
	return came, elsewhere, nil
}
