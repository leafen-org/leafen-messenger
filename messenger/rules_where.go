package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Whose rules and settings hold where, for someone of several workspaces: those
// of the workspace a thing stands in, not of the one that is their first. What
// stands in several of theirs goes by all of those, and what stands in none — a
// direct message, a file nobody was given yet, their own profile — by all of
// theirs: what one of them keeps from them is kept.

// heldBy are the workspaces of the caller's whose rules hold for what stands in
// some (in, store.EveryWorkspace for all of the organization's). An app's token
// has its one, and one outside goes by the workspace they came into.
func (me caller) heldBy(in []string) []string {
	if there := me.standIn(in); len(there) > 0 {
		return there
	}
	if theirs := me.placeIDs(); len(theirs) > 0 {
		return theirs
	}
	return []string{me.workspace.ID}
}

// standIn are those of the caller's workspaces that are among some, none where
// what stands in those is in none of theirs.
func (me caller) standIn(in []string) []string {
	if slices.Contains(in, store.EveryWorkspace) {
		return me.placeIDs()
	}
	return slices.DeleteFunc(slices.Clone(me.placeIDs()), func(id string) bool { return !slices.Contains(in, id) })
}

// channelHolds are the workspaces whose rules hold for the caller in a
// conversation.
func channelHolds(ctx context.Context, me caller, channel store.Channel) ([]string, error) {
	if len(me.places()) < 2 || channel.Kind != "public" && channel.Kind != "private" {
		return me.heldBy(nil), nil
	}
	in, err := inWorkspaces(ctx, me.data, channel)
	return me.heldBy(in), err
}

// fileHolds are those whose rules hold for the caller with a file, by its ID here
// or at the server that keeps it.
func fileHolds(ctx context.Context, me caller, id string) ([]string, error) {
	if len(me.places()) < 2 {
		return me.heldBy(nil), nil
	}
	in, err := me.data.FileWorkspaces(ctx, id)
	return me.heldBy(in), err
}

// fileIsIn are the workspaces whose rules hold for a file whoever opens it, as by
// a link for anyone: those it stands in, else those of whoever put it up, and
// all there are where they are in none any more.
func fileIsIn(ctx context.Context, data *store.Store, file store.File) ([]string, error) {
	in, err := data.FileWorkspaces(ctx, file.ID)
	if err != nil || len(in) > 0 && !slices.Contains(in, store.EveryWorkspace) {
		return in, err
	}
	all := []store.Workspace{}
	if len(in) == 0 {
		all, err = data.MemberOf(ctx, file.User)
	}
	if err == nil && len(all) == 0 {
		all, err = data.Workspaces(ctx)
	}
	places := []string{}
	for _, place := range all {
		places = append(places, place.ID)
	}
	return places, err
}

// namedHolds are those whose rules hold for the caller where a call says it is
// about: the conversation it names, else the file.
func namedHolds(ctx context.Context, me caller, conversation, file string) ([]string, error) {
	if conversation != "" && len(me.places()) > 1 {
		// One that isn't there for them is the method's to answer.
		if channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, conversation); err == nil {
			return channelHolds(ctx, me, channel)
		}
	}
	return fileHolds(ctx, me, file)
}

// anyRule says whether the rules of any of some workspaces are so.
func anyRule(ctx context.Context, data *store.Store, places []string, so func(rules) bool) (bool, error) {
	for _, place := range places {
		if set, err := rulesOf(ctx, data, place); err != nil || so(set) {
			return err == nil, err
		}
	}
	return false, nil
}

// anySetting says the same of their settings.
func anySetting(ctx context.Context, data *store.Store, places []string, so func(settings) bool) (bool, error) {
	for _, place := range places {
		if set, err := settingsOf(ctx, data, place); err != nil || so(set) {
			return err == nil, err
		}
	}
	return false, nil
}

// fileKept says whether a setting of the workspaces a file stands in is so for
// the caller.
func fileKept(ctx context.Context, me caller, file store.File, so func(settings) bool) (bool, error) {
	places, err := fileHolds(ctx, me, file.ID)
	if err != nil {
		return false, err
	}
	return anySetting(ctx, me.data, places, so)
}

// saysKept says on a canvas what the workspaces it stands in let the caller do
// with it: print it, read its earlier versions, make it a template, and share it
// on — another's only, where they don't leave that to its owner.
func saysKept(ctx context.Context, me caller, id string, canvas *canvasObjectWire) error {
	places, err := fileHolds(ctx, me, id)
	if err != nil {
		return err
	}
	kept, err := kindKeptIn(ctx, me, places, "canvas_templates")
	if err != nil {
		return err
	}
	shares := ownersShare(store.CanvasFiletype)
	canvas.CanPrint, canvas.CanSeeVersions, canvas.CanTemplate = true, true, !kept
	for _, place := range places {
		set, err := settingsOf(ctx, me.data, place)
		if err != nil {
			return err
		}
		canvas.CanPrint, canvas.CanSeeVersions = canvas.CanPrint && set.CanvasPrinting, canvas.CanSeeVersions && set.CanvasVersions
		canvas.KeptToOwner = canvas.KeptToOwner || shares(set)
	}
	return nil
}
