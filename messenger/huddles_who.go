package messenger

import (
	"context"
	"errors"
	"slices"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Who may be in a huddle: whoever may be in its conversation, for as long as
// they may. It is asked of everyone in one after any write that may have left
// someone out of a conversation (store/parting.go), as a sign-in of theirs
// ends, and every half minute besides (huddle.Relay.MayStay) — so however
// someone goes, they are neither heard there nor hear it from then on, by the
// server's doing and not their screen's.

// mayBeInHuddle is that rule: they are signed in, in a workspace of the
// conversation's organization that lets them in, in the conversation, which is
// not archived — it is only read then —, and parted from nobody in it by a
// barrier.
func (w *web) mayBeInHuddle(id, person string, who account.Identity) (bool, error) {
	if may, err := w.live.Stays(who); err != nil || !may {
		return false, err
	}
	data := w.service.Data()
	if data == nil {
		return false, slackapi.Refuse("service_unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	one, err := data.HuddleByID(ctx, id)
	if err != nil {
		return false, unlessGone(err)
	}
	user, _, err := data.UserPK(ctx, person)
	if err != nil {
		return false, unlessGone(err)
	}
	channel, err := data.ChannelByPK(ctx, user, one.Conversation)
	if err != nil || !channel.IsMember || channel.Archived {
		return false, unlessGone(err)
	}
	places, err := data.MemberOf(ctx, user)
	if err != nil {
		return false, err
	}
	places = slices.DeleteFunc(places, func(place store.Workspace) bool { return place.Org != channel.Org })
	if len(places) == 0 {
		return false, nil
	}
	me := caller{data: data, account: who, user: store.User{PK: user, ID: person}, workspace: places[0], workspaces: places}
	if me.paused, err = data.AccessPaused(ctx, channel.Org, user); err != nil {
		return false, err
	}
	return allowed(errors.Join(w.people.letIn(ctx, me), w.unpartedIn(ctx, me, channel, "call")))
}

// unlessGone is an error but for one that says something isn't there.
func unlessGone(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	return err
}

// allowed says whether nothing refused, and what kept it from being known.
func allowed(err error) (bool, error) {
	if isRefusal(err) {
		return false, nil
	}
	return err == nil, err
}

// huddlesWait says that a kept write may have left someone out of a
// conversation.
func (service *Service) huddlesWait() {
	select {
	case service.parted <- struct{}{}:
	default:
	}
}

// goOverHuddles goes over who is in the huddles going on each time one did.
func (w *web) goOverHuddles() {
	for {
		select {
		case <-w.loops.over():
			return
		case <-w.service.parted:
			w.huddles.GoOver()
		}
	}
}
