package messenger

import (
	"context"
	"slices"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Where a workspace's administrators approve each invitation first
// (rules.Invites), a member lets nobody in on their own say; a frontline
// member never does, whatever the rule (frontline_limits.go). What they send is
// asked of the administrators (invites.go, invite_requests.go), and what would
// let someone in with nobody asked isn't theirs to use: a link, whether they
// made it before the rule or ask for one now, and an invitation of theirs sent
// again or given more time. A link is looked at as it is opened and as it is
// used, by who its maker is then: an administrator's works, and one of someone
// who is an administrator no more doesn't. Those members made before are turned
// off for good as the rule is turned on, so that none lets anyone in again once
// it is turned off.

// invitesAsk says whether what someone invites into a workspace waits for
// its administrators.
func invitesAsk(ctx context.Context, data *store.Store, place store.Workspace, by int64) (bool, error) {
	set, err := rulesOf(ctx, data, place.ID)
	waits := set.Invites == "admins"
	if err == nil && !waits {
		waits, err = data.IsFrontline(ctx, place.Org, by)
	}
	if err != nil || !waits {
		return false, err
	}
	runs, err := invitesAsOwner(ctx, data, place, by)
	return !runs, err
}

// stillInvites says whether the maker of a link may invite there now: someone
// who left the workspace or was taken out of it lets nobody in by the link they
// had, nor does one who is a guest now, or whose account the server has turned
// off (acts: account.Checks.MayAct). One from before links said whose they are
// goes on.
func stillInvites(ctx context.Context, data *store.Store, acts mayAct, place store.Workspace, by int64) (bool, error) {
	if by == 0 {
		return true, nil
	}
	people, err := data.PeopleByPK(ctx, place, []int64{by})
	if err != nil {
		return false, err
	}
	one := people[by]
	if acts != nil {
		if may, err := acts(ctx, one.AccountID); err != nil || !may {
			return false, err
		}
	}
	if one.Role != "" && !one.Deactivated && !isGuest(one.Role) {
		return true, nil
	}
	return invitesAsOwner(ctx, data, place, by)
}

// mayAct is the server's account.Checks.MayAct.
type mayAct func(ctx context.Context, accountID string) (bool, error)

// letsIn says whether an invitation lets someone in now: a link, while its
// maker may invite there and nobody has to approve it. One to an address
// went out approved, or before anyone had to approve it.
func letsIn(ctx context.Context, data *store.Store, acts mayAct, invite store.Invite, now time.Time) (bool, error) {
	if !invite.Waits(now) || invite.Email != "" {
		return invite.Waits(now), nil
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return false, err
	}
	at := slices.IndexFunc(workspaces, func(one store.Workspace) bool { return one.ID == invite.Workspace })
	if at < 0 {
		return false, nil
	}
	if invites, err := stillInvites(ctx, data, acts, workspaces[at], invite.InvitedBy); err != nil || !invites {
		return false, err
	}
	waits, err := invitesAsk(ctx, data, workspaces[at], invite.InvitedBy)
	return err == nil && !waits, err
}

// membersLinks are a workspace's links that let someone in now and that asking
// the administrators first turns off: those of whoever isn't one.
func membersLinks(ctx context.Context, data *store.Store, place store.Workspace, now time.Time) ([]store.Invite, error) {
	links, err := data.InviteLinks(ctx, place.ID)
	if err != nil {
		return nil, err
	}
	theirs := []store.Invite{}
	for _, link := range links {
		if !link.Waits(now) {
			continue
		}
		runs, err := invitesAsOwner(ctx, data, place, link.InvitedBy)
		if err != nil {
			return nil, err
		}
		if !runs {
			theirs = append(theirs, link)
		}
	}
	return theirs, nil
}

// endMembersLinks turns those off, a record of each in the audit log, and says
// whose they were. It goes in the write that turns the rule on, so neither is without
// the other, and a link is made in a write of its own that looks at the rule
// (invitesLink): none is made in between.
func endMembersLinks(ctx context.Context, writer *store.Writer, me caller, now time.Time) ([]int64, error) {
	links, err := membersLinks(ctx, me.data, me.workspace, now)
	if err != nil {
		return nil, err
	}
	makers := []int64{}
	for _, link := range links {
		if err := writer.EndInvite(link.ID, now); err != nil {
			return nil, err
		}
		if err := auditInvite(writer, me, link, "invite_link_revoked", now); err != nil {
			return nil, err
		}
		makers = append(makers, link.InvitedBy)
	}
	return makers, nil
}

// invitesUnasked refuses what lets someone in with nobody asked to a caller
// whose invitations wait for the administrators.
func invitesUnasked(ctx context.Context, me caller) error {
	waits, err := invitesAsk(ctx, me.data, me.workspace, me.user.PK)
	if err == nil && waits {
		err = slackapi.Refuse("restricted_action")
	}
	return err
}

// linker is a call's caller as someone whose own link it may be about: turning
// it off is anyone's who made one.
func (w *web) linker(ctx context.Context, call *slackapi.Call) (caller, error) {
	me, _, err := w.inviter(ctx, call)
	if err == nil && !flag(call, "off") {
		err = invitesUnasked(ctx, me)
	}
	return me, err
}

// invitedAgain is the invitation to an address a call sends again or gives
// more time.
func (w *web) invitedAgain(ctx context.Context, call *slackapi.Call) (caller, store.Invite, error) {
	me, invite, err := w.ownInvite(ctx, call)
	if err == nil && (invite.Email == "" || invite.AcceptedAt != 0 || invite.RevokedAt != 0) {
		err = slackapi.Refuse("invite_not_found")
	}
	if err == nil {
		err = invitesUnasked(ctx, me)
	}
	return me, invite, err
}
