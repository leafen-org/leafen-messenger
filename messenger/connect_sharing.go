package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What a channel's workspaces let it share with other organizations. A
// channel may be in several workspaces, or in all of its organization, each
// with settings of its own (settings.Connect…): the strictest of them hold,
// whoever invites and from whichever of them. It is shared with nobody where
// one of them shares nothing, and waits on approval where one of them asks
// it. Who gives that approval looks after every one of them: an administrator
// of the workspace a channel is in, of each where they are several, and of
// the organization for one all of it shares. So no setting of one workspace is
// passed by way of another.

// inWorkspaces are the workspaces a channel is in, the oldest first: every one
// of its organization's for one it shares, or an old one placed nowhere; none
// for direct messages.
func inWorkspaces(ctx context.Context, data *store.Store, channel store.Channel) ([]string, error) {
	if !channel.OrgWide && len(channel.Workspaces) > 0 || channel.Kind != "public" && channel.Kind != "private" {
		return channel.Workspaces, nil
	}
	all, err := data.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	places := []string{}
	for _, workspace := range all {
		if workspace.Org == channel.Org {
			places = append(places, workspace.ID)
		}
	}
	return places, nil
}

// sharingOf is what the workspaces a channel is in let of it go to other
// organizations.
func sharingOf(ctx context.Context, data *store.Store, channel store.Channel) (settings, error) {
	places, err := inWorkspaces(ctx, data, channel)
	if err != nil {
		return settings{}, err
	}
	return strictestOf(ctx, data, places)
}

// strictestOf are the settings of some workspaces about other organizations
// taken together: what each of them lets, and the approval any of them asks.
// Its others are the first one's.
func strictestOf(ctx context.Context, data *store.Store, places []string) (settings, error) {
	if len(places) == 0 {
		return settingsOf(ctx, data, "")
	}
	together := settings{}
	for at, place := range places {
		set, err := settingsOf(ctx, data, place)
		if err != nil {
			return settings{}, err
		}
		if at == 0 {
			together = set
			continue
		}
		together.ConnectOn = together.ConnectOn && set.ConnectOn
		together.ConnectCanvases = together.ConnectCanvases && set.ConnectCanvases
		together.ConnectLists = together.ConnectLists && set.ConnectLists
		together.ConnectFiles = together.ConnectFiles && set.ConnectFiles
		together.TheirsRun = together.TheirsRun && set.TheirsRun
		together.TheirsConnectors = together.TheirsConnectors && set.TheirsConnectors
		together.ConnectRequests = together.ConnectRequests || set.ConnectRequests
		together.ConnectApproval = together.ConnectApproval || set.ConnectApproval
	}
	return together, nil
}

// refuseClosed refuses sharing a channel one of whose workspaces shares
// nothing with other organizations.
func refuseClosed(ctx context.Context, data *store.Store, channel store.Channel) error {
	set, err := sharingOf(ctx, data, channel)
	if err == nil && !set.ConnectOn {
		err = slackapi.Refuse("closed_in_a_workspace")
	}
	return err
}

// decidesSharing says whether someone looks after every workspace a channel
// is in, and so decides whether it is shared with another organization: whoever
// looks after all of the organization, those they never came into too.
func decidesSharing(ctx context.Context, me caller, channel store.Channel) (bool, error) {
	places, err := inWorkspaces(ctx, me.data, channel)
	if err != nil || len(places) == 0 || channel.Org != me.workspace.Org {
		return false, err
	}
	role, err := me.data.OrgRole(ctx, channel.Org, me.user.PK)
	if err != nil || isAdmin(role) || channel.OrgWide && len(places) > 1 {
		return isAdmin(role), err
	}
	for _, place := range places {
		person, err := me.data.PersonByID(ctx, store.Workspace{ID: place, Org: channel.Org}, me.user.ID)
		if err != nil || person.Deactivated || !isAdmin(person.Role) {
			return false, err
		}
	}
	return true, nil
}

// refuseDeciding refuses who doesn't decide on a channel's sharing.
func refuseDeciding(ctx context.Context, me caller, channel store.Channel) error {
	decides, err := decidesSharing(ctx, me, channel)
	if err == nil && !decides {
		err = slackapi.Refuse("every_workspace_admin_only")
	}
	return err
}

// refuseSpreading refuses putting a channel shared with another organization
// already into more workspaces (added) that would not have let it be shared:
// into one that shares nothing, or, by one who doesn't decide there, into one
// that asks its administrators first. One nobody took yet but an invitation of
// is out waits on what is asked as it is taken; what is asked before it goes
// out would be asked by nobody any more.
func (w *web) refuseSpreading(ctx context.Context, me caller, channel store.Channel, added []string, orgWide bool) error {
	if channel.Frozen || len(added) == 0 {
		return nil
	}
	if !channel.ExtShared {
		if out, err := w.invitedOutside(ctx, me.data, channel); err != nil || !out {
			return err
		}
	}
	there := channel
	there.Workspaces, there.OrgWide = added, orgWide
	set, err := strictestOf(ctx, me.data, added)
	switch {
	case err != nil:
		return err
	case !set.ConnectOn && channel.ExtShared:
		return slackapi.Refuse("closed_in_a_workspace")
	case set.ConnectRequests || set.ConnectApproval && channel.ExtShared:
		return refuseDeciding(ctx, me, there)
	}
	return nil
}

// invitedOutside says whether an invitation to a channel went out that somebody
// of another organization may take.
func (w *web) invitedOutside(ctx context.Context, data *store.Store, channel store.Channel) (bool, error) {
	invites, err := data.InvitesNotTaken(ctx, channel.PK)
	return slices.ContainsFunc(invites, func(one store.ConnectInvite) bool {
		return one.Requested != 1 && one.Requested != 3 && !inviteOver(one, w.now())
	}), err
}
