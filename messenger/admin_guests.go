package messenger

import (
	"context"
	"errors"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Making a member a guest, or a guest one of other channels: they stay in the
// channels said, and leave every other of the workspace they are made one in.
// What another workspace they are a member of has too, or let them into as its own
// guest, and what the whole organization shares while they are a member of another, is
// theirs by that one: they stay. An administrator says which by those the person is in now by this
// workspace, and those it let them into itself though another has them there too
// (memberChannels). Some may be private ones the administrator isn't in: those are
// only counted, never named, and the person leaves them too unless they are kept
// there (keep_private_channels) — a channel nobody may name is not left without a
// word.

// memberChannels are the channels a member is in by the workspace, as whoever
// may change what they are reads them: each they read by its name, the others
// counted (hidden), and how many more of its channels another workspace alone has
// them in (elsewhere).
// The Web API has no such method; its name is ours.
func (w *web) memberChannels(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, person, err := w.membered(ctx, call, "member")
	if err != nil {
		return nil, err
	}
	in, err := me.data.MemberChannels(ctx, me.workspace.ID, person.PK, me.user.PK)
	if err != nil {
		return nil, err
	}
	named, hidden := []adminUserChannelWire{}, 0
	for _, one := range in {
		if !mayPlace(one) {
			hidden++
			continue
		}
		named = append(named, adminUserChannelWire{ID: one.Channel.ID, Name: one.Channel.Name, IsPrivate: one.Channel.Kind == "private", IsArchived: one.Channel.Archived,
			IsElsewhere: one.Stays})
	}
	elsewhere, err := me.data.ChannelsElsewhere(ctx, me.workspace.ID, person.PK)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(adminUserChannelsAnswer{Channels: named, Hidden: hidden, Elsewhere: elsewhere}), nil
}

// mayPlace says whether an administrator may name a channel to have a guest in
// it: a public one, or a private one they read.
func mayPlace(one store.MemberChannel) bool { return one.Channel.Kind == "public" || one.Reads }

// guestSet makes a member a guest of some channels alone (channel_ids), of
// one of them with is_ultra_restricted, until a time when one is given; and,
// with keep_private_channels, of the private channels they are in that the
// caller isn't.
func (w *web) guestSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, person, err := w.membered(ctx, call, "member")
	if err != nil {
		return nil, err
	}
	role := "multi_channel_guest"
	if flag(call, "is_ultra_restricted") {
		role = "single_channel_guest"
	}
	given, err := names(call, "channel_ids")
	if err != nil {
		return nil, err
	}
	channels := []int64{}
	for _, id := range given {
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
		if err != nil || channel.Kind != "public" && (channel.Kind != "private" || !channel.IsMember) {
			return nil, errors.Join(found(err, "channel_not_found"), slackapi.Refuse("channel_not_found"))
		}
		channels = append(channels, channel.PK)
	}
	kept := []int64{}
	if flag(call, "keep_private_channels") {
		in, err := me.data.MemberChannels(ctx, me.workspace.ID, person.PK, me.user.PK)
		if err != nil {
			return nil, err
		}
		for _, one := range in {
			if !mayPlace(one) {
				kept = append(kept, one.PK)
			}
		}
	}
	if all := len(channels) + len(kept); all == 0 || role == "single_channel_guest" && all > 1 {
		return nil, slackapi.Refuse("channels_required")
	}
	expires, err := number(call, "expiration_ts", 0)
	if err != nil || expires != 0 && int64(expires) <= w.now().Unix() {
		return nil, slackapi.Refuse("invalid_expiration")
	}
	details := map[string]any{}
	return slackapi.Result{}, w.placed(ctx, me, person, "role_change_to_guest", func(writer *store.Writer) (changed bool, err error) {
		was, until, err := writer.Place(me.workspace.ID, person.PK)
		if err != nil {
			return false, err
		}
		if err := writer.SetRole(me.workspace, person.PK, role, int64(expires)); err != nil {
			return false, roleRefusal(err)
		}
		details["previous_role"], changed = was, was != role || until != int64(expires)
		stays := append([]int64{}, channels...)
		for _, channel := range kept {
			// One that lets no guest in is left, as whoever looks after it
			// said.
			if out, err := writer.KeepsGuestsOut(channel); err != nil {
				return false, err
			} else if !out {
				stays = append(stays, channel)
			}
		}
		if len(stays) == 0 {
			return false, slackapi.Refuse("channels_required")
		}
		left, took, err := writer.KeepOnly(person.PK, me.workspace.ID, stays)
		if err := errors.Join(err, writer.InviteAs(me.workspace.ID, person.PK, role, int64(expires), stays)); err != nil {
			return false, err
		}
		changed = changed || took || len(left) > 0
		for _, channel := range left {
			if err := recordLeft(writer, channel, person.PK, me.user.PK, w.now()); err != nil {
				return false, err
			}
		}
		for _, channel := range channels {
			// One there already stays a guest there only where guests may be.
			if kept, err := writer.KeepsGuestsOut(channel); err != nil || kept {
				return false, errors.Join(err, restrictedRefusal(store.ErrRestricted))
			}
			if member, err := writer.IsMember(channel, person.PK); err != nil || member {
				if err != nil {
					return false, err
				}
				continue
			}
			changed = true
			if err := writer.Join(channel, person.PK, w.now()); err != nil {
				return false, restrictedRefusal(err)
			}
			if err := errors.Join(writer.CameInto(channel, person.PK), recordCame(writer, channel, person.PK, me.user.PK, w.now())); err != nil {
				return false, err
			}
		}
		return changed, writer.LetIn(me.workspace.ID, person.PK, stays...)
	}, details)
}

// guestUntil says until when a guest stays, 0 for good.
func (w *web) guestUntil(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, person, err := w.membered(ctx, call, "member")
	if err != nil {
		return nil, err
	}
	expires, err := number(call, "expiration_ts", 0)
	if err != nil || expires != 0 && int64(expires) <= w.now().Unix() {
		return nil, slackapi.Refuse("invalid_expiration")
	}
	if !isGuest(person.Role) {
		return nil, slackapi.Refuse("user_must_be_guest")
	}
	return slackapi.Result{}, w.placed(ctx, me, person, "guest_expiration_set", func(writer *store.Writer) (bool, error) {
		_, until, err := writer.Place(me.workspace.ID, person.PK)
		return until != int64(expires), errors.Join(err, writer.GuestUntil(me.workspace.ID, person.PK, int64(expires)), writer.InviteAs(me.workspace.ID, person.PK, person.Role, int64(expires), nil))
	}, map[string]any{"expiration_ts": expires})
}

// channelsLeft says which channels making someone a guest takes them out of:
// those the caller reads by name, the private ones they aren't in by how many.
func (asked *question) channelsLeft(person store.Person) error {
	in, err := asked.me.data.MemberChannels(asked.ctx, asked.me.workspace.ID, person.PK, asked.me.user.PK)
	if err != nil {
		return err
	}
	stays, _ := names(asked.call, "channel_ids")
	left, hidden := []string{}, 0
	for _, one := range in {
		switch {
		case one.Stays:
			// Another workspace of theirs has them in it still.
		case !mayPlace(one):
			hidden++
		case !slices.Contains(stays, one.Channel.ID):
			left = append(left, "#"+one.Channel.Name)
		}
	}
	if len(left) > 0 {
		asked.add("이 채널에서 빠집니다: %s", "They leave these channels: %s", every(left))
	}
	if hidden > 0 && !flag(asked.call, "keep_private_channels") {
		asked.add("내가 멤버가 아닌 비공개 채널 %d곳에서도 빠집니다.", "They leave %d private channels you aren’t in too.", hidden)
	}
	return nil
}
