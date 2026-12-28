package messenger

import (
	"context"
	"errors"
	"slices"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A canvas or a list at a conversation's top — a tab, a line of a folder — is
// given to its people as it is put there, when they couldn't open it before and
// whoever puts it there may share it (givesAtTop, store.GiveAtTop). What it gave
// is taken back with it: a tab's as its window asks whoever takes it off, a
// folder's line's at once (takenDown), and neither while the file is shared
// there any other way.

// givesAtTop says whether one who puts a canvas or a list at the top of a
// conversation — a tab, a line of a folder — gives it to the conversation's
// people who can't open it yet (store.GiveAtTop), as sharing it with the
// conversation does: one who edits it and may share it does. One who only reads
// it, or whom its owner or the workspace keeps from sharing it (shareAllowed),
// puts it there for whoever may open it already; others ask its owner for access
// then.
func (w *web) givesAtTop(ctx context.Context, me caller, file store.File, access string) (bool, error) {
	if access != "write" && access != "owner" {
		return false, nil
	}
	err := w.shareAllowed(ctx, me, file)
	if refusal := (&slackapi.Error{}); errors.As(err, &refusal) {
		return false, nil
	}
	return err == nil, err
}

// tabGrant is what a call putting a file at a conversation's top asks its
// people to be given of it, by its access_level; none said without one
// (store.GiveAtTop).
func tabGrant(call *slackapi.Call, conversation int64) store.FileGrant {
	grant := store.FileGrant{Conversation: conversation}
	switch level := arg(call, "access_level"); level {
	case "read", "write":
		grant.Access = level
	case store.AccessComment:
		grant.Access, grant.Comments = "read", true
	}
	return grant
}

// giveAtTop gives a conversation what stands at its top from now on, recorded
// where it gives them anything.
func giveAtTop(writer *store.Writer, me caller, file store.File, grant store.FileGrant, at time.Time) error {
	return changeReach(writer, me, file, at, func() error { return writer.GiveAtTop(file.PK, grant) })
}

// takenDown takes back what lines gone from a conversation's folders gave its
// people, by the files they were (IDs): of a canvas or a list they have by its
// standing there alone (store.FileGrant's AtTop), that stands there no more,
// tab or folder, and that no message there shares — where the caller may share
// it, and so stop sharing it.
func (w *web) takenDown(ctx context.Context, me caller, channel store.Channel, files []string) error {
	for _, id := range files {
		file, access, err := w.givenByID(ctx, me, id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return err
		}
		if gives, err := w.givesAtTop(ctx, me, file, access); err != nil {
			return err
		} else if !gives {
			continue
		}
		grants, err := me.data.FileGrants(ctx, file.PK)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(grants, func(one store.FileGrant) bool { return one.Conversation == channel.PK && one.AtTop }) {
			continue
		}
		if elsewhere, err := w.sharedThere(ctx, me, channel, file); err != nil {
			return err
		} else if elsewhere {
			continue
		}
		if _, err := w.givenAccess(ctx, me, file, func(writer *store.Writer) error {
			return writer.GrantFile(file.PK, store.FileGrant{Conversation: channel.PK})
		}); err != nil {
			return err
		}
	}
	return nil
}

// sharedThere says whether a canvas or a list stands at a conversation's top, or
// is in a message there: on it, or by its link.
func (w *web) sharedThere(ctx context.Context, me caller, channel store.Channel, file store.File) (bool, error) {
	if stands, err := me.data.StandsIn(ctx, file.ID, channel.PK); err != nil || stands {
		return stands, err
	}
	if on, err := me.data.SharedIn(ctx, file.PK, channel.PK); err != nil || on {
		return on, err
	}
	found, err := me.data.SearchPage(ctx, me.user.PK, linkedFile(file, channel))
	return len(found.Messages) > 0, err
}

// linkedFile asks for the messages of a conversation that have a link to a
// canvas or a list, by its ID, whichever of the server's addresses it was
// written with.
func linkedFile(file store.File, channel store.Channel) store.Query {
	return store.Query{Phrases: []string{file.ID}, Said: true, Has: store.MarkLink, In: []int64{channel.PK}, Limit: 1}
}
