package messenger

import (
	"context"
	"errors"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What a workspace's owners alone do: the record of what was done, bringing
// another workspace's messages in under its people's names, exports made by
// themselves, how long what is said is kept, and asking everyone for a second
// sign-in step. What reaches into every conversation of the organization,
// private channels and direct messages too — gathering them for a case, keeping
// them on a legal hold, the data loss prevention rules that read them and what
// they found, barriers between people, whether who downloads what is kept — is
// the organization's owners' (orgOwnerOf). Its administrators look after its people, channels and
// settings, and export its public channels.

// isOwner says whether a role owns the workspace.
func isOwner(role string) bool {
	return role == "owner" || role == "primary_owner"
}

// ownerOf is a call's caller as an owner of the workspace it is about.
func (w *web) ownerOf(ctx context.Context, call *slackapi.Call) (caller, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return me, err
	}
	return me, w.ownerOnly(ctx, me)
}

// orgOwnerOf is a call's caller as an owner of all their organization holds, as
// what gathers, keeps and reads the conversations of every workspace of it asks,
// or parts its people: the organization's owners, and of one that never had
// another workspace that one's. Whoever it isn't is told whose it is: owning
// their workspace, or looking after it, wouldn't do in an organization of
// several.
func (w *web) orgOwnerOf(ctx context.Context, call *slackapi.Call) (caller, error) {
	me, err := w.ownerOf(ctx, call)
	if refusal := (*slackapi.Error)(nil); err != nil && !(errors.As(err, &refusal) && (refusal.Code == "not_an_admin" || refusal.Code == "not_an_owner")) {
		return me, err
	}
	if whole := ownsAll(ctx, me); whole != nil {
		return me, whole
	}
	return me, err
}

// ownsAll refuses who owns a workspace of an organization of several, and not
// the organization.
func ownsAll(ctx context.Context, me caller) error {
	place, err := auditReach(ctx, me, isOwner)
	if err == nil && place != "" {
		err = slackapi.Refuse("not_an_org_owner")
	}
	return err
}

// ownerOnly refuses one who looks after the workspace without owning it.
func (w *web) ownerOnly(ctx context.Context, me caller) error {
	self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err == nil && !isOwner(self.Role) {
		err = slackapi.Refuse("not_an_owner")
	}
	return err
}

// keepsChannel lets a channel's own message history be set by the
// workspace's owners, or by its administrators where the owners let them
// (data retention's override for administrators).
func (w *web) keepsChannel(do func(context.Context, caller, store.Channel, *slackapi.Call) error) func(context.Context, caller, store.Channel, *slackapi.Call) error {
	return func(ctx context.Context, me caller, channel store.Channel, call *slackapi.Call) error {
		at, role, err := asIn(ctx, me, channel)
		if err != nil {
			return err
		}
		if org, err := me.data.OrgRole(ctx, me.workspace.Org, me.user.PK); err != nil {
			return err
		} else if !isOwner(role) && !isOwner(org) {
			set, err := settingsOf(ctx, me.data, at.workspace.ID)
			if err != nil {
				return err
			}
			if set.RetentionOverride != "admin" {
				return slackapi.Refuse("not_an_owner")
			}
		}
		return do(ctx, me, channel, call)
	}
}
