package messenger

import (
	"context"
	"encoding/json"
	"errors"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// clear takes away what a bringing in made and nobody has seen: one that went no
// further.
func (w *web) clear(ctx context.Context, bringing string, part int) error {
	data := w.service.Data()
	if data == nil {
		return errNotOpen
	}
	ids := make([]string, 0, mostPartNames)
	for at := 1; at <= mostPartNames; at++ {
		ids = append(ids, idComing(bringing, part, filed(at)))
	}
	hidden, err := data.HiddenAmong(ctx, ids)
	if err != nil {
		return err
	}
	for _, file := range hidden {
		if err := data.Write(ctx, func(writer *store.Writer) error {
			_, err := writer.DeleteFile(file.PK, w.now())
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

// undoneAtOnce is how many files, canvases and lists a turn puts away.
const undoneAtOnce = 20

// undoState is how far the undoing of a channel went, and what of it stays.
type undoState struct {
	At   int               `json:"at"`
	Left []bringin.LeftOut `json:"left,omitempty"`
}

// undoChannel puts a channel that came in away: it is archived, its workflows
// go and no longer run, and the canvases, lists and files that came with it are
// deleted as by hand, a canvas or a list to be put back for a day. Whoever
// brought it in does all of it by what is theirs now: where the channel isn't
// theirs to archive any more nothing of it goes, as others go on in it. One
// whose bringing in never ended leaves nothing.
func (service *Service) undoChannel(ctx context.Context, by, id string, brought bringin.Brought, state json.RawMessage) (bringin.Turn, error) {
	w, data, err := service.opened()
	if err != nil {
		return bringin.Turn{}, err
	}
	if len(brought.Ref) == 0 {
		return bringin.Turn{Done: 1, Total: 1, End: &brought}, w.clear(ctx, id, brought.N)
	}
	ref, at := broughtRef{}, undoState{}
	if err := json.Unmarshal(brought.Ref, &ref); err != nil {
		return bringin.Turn{}, err
	}
	if len(state) > 0 {
		if err := json.Unmarshal(state, &at); err != nil {
			return bringin.Turn{}, err
		}
	}
	me, err := w.standingAs(ctx, account.Identity{UserID: by})
	if err != nil {
		return bringin.Turn{}, asBringRefusal(err, meant.MessengerBringInCannotUndo)
	}
	for _, place := range me.places() {
		if place.ID == ref.Workspace {
			me = me.metIn(place)
		}
	}
	if me.workspace.ID != ref.Workspace {
		return bringin.Turn{}, refuse("team_not_found", meant.MessengerBringInCannotUndo)
	}
	if at.At == 0 {
		if at.Left, err = w.undoSeen(ctx, me, ref); err != nil {
			return bringin.Turn{}, err
		}
	}
	me.itself = true
	for done := 0; at.At < len(ref.Files) && done < undoneAtOnce; done++ {
		file, err := data.FileByID(ctx, ref.Files[at.At])
		at.At++
		if errors.Is(err, store.ErrNotFound) || err == nil && file.Deleted {
			continue
		} else if err != nil {
			return bringin.Turn{}, err
		}
		if err := w.deleteForNow(ctx, me, file); err != nil && !isRefusal(err) && !errors.Is(err, store.ErrNotFound) {
			return bringin.Turn{}, err
		}
	}
	if at.At >= len(ref.Files) {
		brought.LeftOut = at.Left
		return bringin.Turn{Done: 1, Total: 1, End: &brought}, nil
	}
	kept, err := json.Marshal(at)
	return bringin.Turn{State: kept, Done: at.At, Total: len(ref.Files)}, err
}

// undoSeen ends those of its workflows they manage and archives the channel, or
// refuses to, and says which workflows stay.
func (w *web) undoSeen(ctx context.Context, me caller, ref broughtRef) ([]bringin.LeftOut, error) {
	channel, archives, err := w.archivesBrought(ctx, me, ref.Channel)
	if err != nil {
		return nil, err
	}
	me.itself = true
	left := []bringin.LeftOut{}
	for _, id := range ref.Workflows {
		workflow, err := me.data.WorkflowByID(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		role, err := me.data.WorkflowRole(ctx, workflow, me.user.PK)
		if err != nil {
			return nil, err
		}
		if role != "manager" {
			left = append(left, bringin.LeftOut{What: "workflow", Count: 1, Why: meant.MessengerBringInWorkflowStays})
			continue
		}
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return w.deleteWorkflow(writer, me, workflow) }); err != nil {
			return nil, err
		}
		w.outOfHand(ctx, me, workflow)
	}
	w.announceWorkflows(ctx, me)
	if !archives {
		return left, nil
	}
	return left, w.archiveChannel(ctx, me, channel, true)
}

// archivesBrought is a channel that came in, for whoever brought it in to
// archive; false where it is archived or gone already. A no where archiving it
// is no longer theirs, by the rules it is archived by hand by: one of the
// workspace's they left is as one they come into again.
func (w *web) archivesBrought(ctx context.Context, me caller, id string) (store.Channel, bool, error) {
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
	if errors.Is(err, store.ErrNotFound) {
		// One closed to them since, or one deleted.
		if channel, err = me.data.AnyChannel(ctx, me.user.PK, me.workspace.Org, id); errors.Is(err, store.ErrNotFound) {
			return channel, false, nil
		} else if err == nil && !channel.Archived {
			err = refuse("not_in_channel", meant.MessengerBringInStays)
		}
		return channel, false, err
	}
	if err != nil || channel.Archived {
		return channel, false, err
	}
	if channel.General {
		return channel, false, refuse("cant_archive_general", meant.MessengerBringInStays)
	}
	return channel, true, asBringRefusal(w.refuseAct(ctx, me, channel, "can_archive"), meant.MessengerBringInStays)
}
