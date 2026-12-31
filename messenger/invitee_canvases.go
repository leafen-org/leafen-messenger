package messenger

import (
	"context"
	"errors"

	"github.com/reearth/ygo/crdt"

	"leafen.org/leafen/leafen-messenger/messenger/canvasdoc"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// inviteesInCanvases puts whoever came by an invitation in the invited one's
// place in the canvases that called on them: a canvas's words are its shared
// document's, changed there so whoever has it open sees them at once,
// and read again for what it says of itself (its mentions, its words). What
// else named them became theirs as they came (store.ClaimInvitee).
func (w *web) inviteesInCanvases(ctx context.Context, claimed []store.Claimed) {
	for _, one := range claimed {
		for _, canvas := range one.Canvases {
			guard.Failed("an invited one's canvas", w.canvases.rename(ctx, canvas, one.From, one.To))
		}
	}
}

// rename puts one person in another's place where a canvas names them, as
// the server, kept once this answers.
func (rooms *canvasRooms) rename(ctx context.Context, id, from, to string) error {
	// What someone just wrote is theirs before it; a name put in another's
	// place is no edit of the line it is in.
	rooms.settled(ctx, id)
	data := rooms.web.service.Data()
	file, err := data.FileByID(ctx, id)
	renamed := false
	if err == nil {
		renamed, err = rooms.edit(ctx, data, file, 0, func(doc *crdt.Doc) error {
			fragment := doc.GetXmlFragment(canvasdoc.Fragment)
			doc.Transact(func(txn *crdt.Transaction) { canvasdoc.Rename(fragment, txn, from, to) })
			return nil
		})
	}
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if renamed {
		rooms.settleAs(id, false)
	}
	return err
}
