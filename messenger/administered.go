package messenger

import (
	"context"
	"errors"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Which of an organization's channels a caller looks after as an administrator:
// an administrator of the organization any of them; one of a workspace alone
// those in it, one the whole organization shares and one placed nowhere among
// them, as those are in each workspace.

// administered are the workspaces of their organization a caller looks after, and
// whether that is all of it.
func administered(ctx context.Context, me caller) (places []string, whole bool, err error) {
	role, err := me.data.OrgRole(ctx, me.workspace.Org, me.user.PK)
	if err != nil || isAdmin(role) {
		return nil, err == nil, err
	}
	all, err := me.data.Workspaces(ctx)
	if err != nil {
		return nil, false, err
	}
	for _, one := range all {
		if one.Org != me.workspace.Org {
			continue
		}
		self, err := me.data.PersonByID(ctx, one, me.user.ID)
		if err != nil {
			return nil, false, err
		}
		if isAdmin(self.Role) {
			places = append(places, one.ID)
		}
	}
	return places, false, nil
}

// administersChannel says whether a caller looks after a channel as an administrator.
func administersChannel(ctx context.Context, me caller, channel store.Channel) (bool, error) {
	places, whole, err := administered(ctx, me)
	return whole || slices.ContainsFunc(places, func(one string) bool { return placedIn(channel, one) }), err
}

// anyChannel is a channel an administrator looks after, whether they are in it or
// not; another isn't there for them.
func (w *web) anyChannel(ctx context.Context, me caller, id string) (store.Channel, error) {
	channel, err := me.data.AnyChannel(ctx, me.user.PK, me.workspace.Org, id)
	if err != nil {
		return channel, found(err, "channel_not_found")
	}
	if theirs, err := administersChannel(ctx, me, channel); err != nil || !theirs {
		return store.Channel{}, errors.Join(err, slackapi.Refuse("channel_not_found"))
	}
	return channel, nil
}

// searchedIn are the workspaces whose channels a caller is shown of those they
// ask for, none for all of the organization's.
func searchedIn(ctx context.Context, me caller, asked []string) ([]string, error) {
	places, whole, err := administered(ctx, me)
	if err != nil || whole {
		return asked, err
	}
	if len(asked) > 0 {
		places = slices.DeleteFunc(places, func(one string) bool { return !slices.Contains(asked, one) })
	}
	if len(places) == 0 {
		return []string{""}, nil // Of no workspace, not of all: what is in each is left.
	}
	return places, nil
}
