package messenger

import (
	"context"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What the Permissions tab's lines and the canvas and list settings keep
// from whom, as each place that does it asks (settings.go keeps them).

// analyticsReader is who reads a workspace's analytics: its administrators; its
// members but guests while the workspace lets them. Each member's own figures
// (perPerson) are its administrators' alone, while member analytics is on.
func (w *web) analyticsReader(ctx context.Context, call *slackapi.Call, perPerson bool) (caller, error) {
	me, err := w.adminIn(ctx, call)
	if err == nil || perPerson {
		if err == nil && perPerson {
			set, err := settingsOf(ctx, me.data, me.workspace.ID)
			if err == nil && !set.MemberAnalytics {
				err = slackapi.Refuse("feature_not_enabled")
			}
			return me, err
		}
		return me, err
	}
	if me, err = w.people.member(ctx, call); err != nil {
		return me, err
	}
	if team := arg(call, "team_id"); team != "" && team != me.workspace.ID {
		return me, slackapi.Refuse("not_an_admin")
	}
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return me, err
	}
	sees, err := seesAnalytics(ctx, me.data, me.workspace.ID, person.Role)
	if err == nil && !sees {
		err = slackapi.Refuse("not_an_admin")
	}
	return me, err
}

// seesAnalytics says whether someone of a role in a workspace sees its
// analytics (analyticsReader).
func seesAnalytics(ctx context.Context, data *store.Store, workspace, role string) (bool, error) {
	if isAdmin(role) || isGuest(role) {
		return isAdmin(role), nil
	}
	set, err := settingsOf(ctx, data, workspace)
	return !set.StatsAdminsOnly, err
}

// mayPublish refuses whoever may not publish a workflow here: a guest; one
// not an administrator while they alone may; one neither chosen nor in a
// chosen user group while some are.
func (w *web) mayPublish(ctx context.Context, me caller) error {
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return err
	}
	if strings.HasSuffix(person.Role, "_guest") {
		return slackapi.Refuse("restricted_action")
	}
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil || set.Publish == "all" || isAdmin(person.Role) {
		return err
	}
	if set.Publish == "chosen" {
		if slices.Contains(set.Publishers, me.user.ID) {
			return nil
		}
		if in, err := me.data.InAnyUsergroup(ctx, me.workspace.Org, me.user.PK, set.Publishers); err != nil || in {
			return err
		}
	}
	return slackapi.Refuse("restricted_action")
}

// workflowMessageRight says whether a person may edit (or delete) what a
// workflow posted, by the rule of where it stands: its managers, or nobody.
func (w *web) workflowMessageRight(ctx context.Context, me caller, channel store.Channel, message store.Stored, deleting bool) (bool, error) {
	places, err := channelHolds(ctx, me, channel)
	if err != nil {
		return false, err
	}
	if kept, err := anySetting(ctx, me.data, places, func(set settings) bool {
		return map[bool]string{false: set.WorkflowEdits, true: set.WorkflowDeletes}[deleting] != "managers"
	}); err != nil || kept {
		return false, err
	}
	workflow, err := me.data.WorkflowByID(ctx, message.Bot)
	if err != nil {
		return false, nil
	}
	role, err := me.data.WorkflowRole(ctx, workflow, me.user.PK)
	return role == "manager", err
}

// postedByWorkflow says whether a message is one a workflow posted.
func postedByWorkflow(message store.Stored) bool {
	return message.Subtype == "bot_message" && strings.HasPrefix(message.Bot, "Wf")
}

// fieldsAddedBy refuses an administrator who may not add profile fields: one
// not an owner while the workspace keeps them to its owners.
func (w *web) fieldsAddedBy(ctx context.Context, me caller) error {
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil || set.ProfileFields != "owners" {
		return err
	}
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err == nil && person.Role != "owner" && person.Role != "primary_owner" {
		err = slackapi.Refuse("restricted_action")
	}
	return err
}

// refuseKept refuses what a setting of the workspaces a file stands in keeps
// from the caller.
func refuseKept(ctx context.Context, me caller, file store.File, so func(settings) bool) error {
	kept, err := fileKept(ctx, me, file, so)
	if err == nil && kept {
		err = slackapi.Refuse("restricted_action")
	}
	return err
}

func noVersions(set settings) bool { return !set.CanvasVersions }

// versionsAllowed refuses a canvas's earlier versions where its workspace
// keeps them from its editors.
func (w *web) versionsAllowed(ctx context.Context, me caller, file store.File) error {
	return refuseKept(ctx, me, file, noVersions)
}

// ownersShare says whether a workspace leaves sharing a file of a kind — a
// canvas or a list — to its owner alone.
func ownersShare(filetype string) func(settings) bool {
	return func(set settings) bool {
		return filetype == store.CanvasFiletype && set.CanvasOwnerShares || filetype == store.ListFiletype && set.ListOwnerShares
	}
}

// shareAllowed refuses sharing a canvas or a list by one not its owner,
// where its workspace keeps that to owners.
func (w *web) shareAllowed(ctx context.Context, me caller, file store.File) error {
	if file.User == me.user.PK {
		return nil
	}
	// Another organization's people open what is shared with them, and
	// share it on to no one.
	if me.remote != "" || file.OwnerShares {
		return slackapi.Refuse("restricted_action")
	}
	return refuseKept(ctx, me, file, ownersShare(file.Filetype))
}

func listsRead(set settings) bool { return !set.ListsMade }

// listsAllowed refuses making a list where a workspace's members may only read
// them: the workspace of the channel a call makes it for (channel_id), else the
// one it names, else any of the caller's.
func (w *web) listsAllowed(ctx context.Context, me caller, call *slackapi.Call) error {
	places := me.heldBy(nil)
	if me.named {
		places = []string{me.workspace.ID}
	}
	if arg(call, "channel_id") != "" {
		// One that isn't there for them is the method's to answer.
		if channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, arg(call, "channel_id")); err == nil {
			if places, err = channelHolds(ctx, me, channel); err != nil {
				return err
			}
		}
	}
	kept, err := anySetting(ctx, me.data, places, listsRead)
	if err == nil && kept {
		err = slackapi.Refuse("restricted_action")
	}
	return err
}

// listChanged refuses changing a list where its workspace's may only be read.
// One given to no channel yet was made where one of theirs lets them, and is
// theirs to fill until it stands in one that doesn't.
func (w *web) listChanged(ctx context.Context, me caller, file store.File) error {
	in, err := me.data.FileWorkspaces(ctx, file.ID)
	if err != nil {
		return err
	}
	if theirs := me.placeIDs(); len(theirs) > 1 && len(me.standIn(in)) == 0 {
		for _, place := range theirs {
			if set, err := settingsOf(ctx, me.data, place); err != nil || !listsRead(set) {
				return err
			}
		}
	}
	return refuseKept(ctx, me, file, listsRead)
}
