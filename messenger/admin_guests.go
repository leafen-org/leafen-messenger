package messenger

import (
	"context"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Making a member a guest, or a guest one of other channels: they stay in the
// channels said, and leave every other. An administrator says which by those
// the person is in now (memberChannels), which may be private ones the
// administrator isn't in: those are only counted, never named, and the person
// leaves them too unless they are kept there (keep_private_channels) — a
// channel nobody may name is not left without a word.

// memberChannels are the channels a member is in, as whoever may change what
// they are reads them: each they read by its name, the others counted (hidden).
// The Web API has no such method; its name is ours.
func (w *web) memberChannels(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, person, err := w.membered(ctx, call, "member")
	if err != nil {
		return nil, err
	}
	in, err := me.data.MemberChannels(ctx, me.workspace.Org, person.PK, me.user.PK)
	if err != nil {
		return nil, err
	}
	named, hidden := []map[string]any{}, 0
	for _, one := range in {
		if !mayPlace(one) {
			hidden++
			continue
		}
		named = append(named, map[string]any{"id": one.Channel.ID, "name": one.Channel.Name, "is_private": one.Channel.Kind == "private", "is_archived": one.Channel.Archived})
	}
	return slackapi.Result{"channels": named, "hidden": hidden}, nil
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
		in, err := me.data.MemberChannels(ctx, me.workspace.Org, person.PK, me.user.PK)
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
	return slackapi.Result{}, w.placed(ctx, me, person, "role_change_to_guest", func(writer *store.Writer) error {
		if err := writer.SetRole(me.workspace, person.PK, role, int64(expires)); err != nil {
			return roleRefusal(err)
		}
		stays := append([]int64{}, channels...)
		for _, channel := range kept {
			// One that lets no guest in is left, as whoever looks after it
			// said.
			if out, err := writer.KeepsGuestsOut(channel); err != nil {
				return err
			} else if !out {
				stays = append(stays, channel)
			}
		}
		if len(stays) == 0 {
			return slackapi.Refuse("channels_required")
		}
		left, err := writer.KeepOnly(person.PK, me.workspace.Org, stays)
		if err := errors.Join(err, writer.InviteAs(person.PK, role, int64(expires), stays)); err != nil {
			return err
		}
		for _, channel := range left {
			if err := recordLeft(writer, channel, person.PK, me.user.PK, w.now()); err != nil {
				return err
			}
		}
		for _, channel := range channels {
			// One there already stays a guest there only where guests may be.
			if kept, err := writer.KeepsGuestsOut(channel); err != nil || kept {
				return errors.Join(err, restrictedRefusal(store.ErrRestricted))
			}
			if member, err := writer.IsMember(channel, person.PK); err != nil || member {
				if err != nil {
					return err
				}
				continue
			}
			if err := writer.Join(channel, person.PK, w.now()); err != nil {
				return restrictedRefusal(err)
			}
			if err := errors.Join(writer.CameInto(channel, person.PK), recordCame(writer, channel, person.PK, me.user.PK, w.now())); err != nil {
				return err
			}
		}
		return nil
	}, map[string]any{"previous_role": person.Role})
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
	return slackapi.Result{}, w.placed(ctx, me, person, "guest_expiration_set", func(writer *store.Writer) error {
		return errors.Join(writer.GuestUntil(me.workspace.ID, person.PK, int64(expires)), writer.InviteAs(person.PK, person.Role, int64(expires), nil))
	}, map[string]any{"expiration_ts": expires})
}

// channelsLeft says which channels making someone a guest takes them out of:
// those the caller reads by name, the private ones they aren't in by how many.
func (asked *question) channelsLeft(person store.Person) error {
	in, err := asked.me.data.MemberChannels(asked.ctx, asked.me.workspace.Org, person.PK, asked.me.user.PK)
	if err != nil {
		return err
	}
	stays, _ := names(asked.call, "channel_ids")
	left, hidden := []string{}, 0
	for _, one := range in {
		switch {
		case !mayPlace(one):
			hidden++
		case !slices.Contains(stays, one.Channel.ID):
			left = append(left, "#"+one.Channel.Name)
		}
	}
	if len(left) > 0 {
		asked.add("이 채널에서 빠집니다: %s", "They leave these channels: %s", short(strings.Join(left, ", "), 400))
	}
	if hidden > 0 && !flag(asked.call, "keep_private_channels") {
		asked.add("내가 멤버가 아닌 비공개 채널 %d곳에서도 빠집니다.", "They leave %d private channels you aren’t in too.", hidden)
	}
	return nil
}
