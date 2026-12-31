package messenger

import (
	"context"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Whether anything more is written in a conversation: one rule for whoever
// writes there and however — a person, an app, a workflow, words whose time
// comes. A direct message between people an information barrier parts only
// stays to be read (unpartedIn): no message or reply is added to it, none in it
// is changed, reacted to or pinned, no tab, topic, reminder or huddle begins in
// it, and nobody is shown to be typing there. So with a canvas, a list or a file
// that is between them alone (store.PartedOver). What someone wrote there they
// may still delete, and what they gave there take back.
//
// conversation, which finds the conversation a call names, asks it for every
// method that changes something, so one added later is kept from it too; ownThere
// names those that change what is the caller's own. What writes in a
// conversation without it asks for itself — mayPost for all that is said,
// editMessage, putReaction, tabChannel, the reminders and huddles.

// ownThere are the methods that change something of the caller's own in a
// conversation, or take away what they put in it, and so go on in one that only
// stays to be read; and those that ask for themselves.
var ownThere = map[string]bool{
	chatDeleteMethod: true, chatDeleteScheduledMessageMethod: true,
	conversationsCloseMethod: true, conversationsLeaveMethod: true, conversationsMarkMethod: true, conversationsOpenMethod: true,
	starsAddMethod: true, starsRemoveMethod: true, todosCreateMethod: true, remindersAddMethod: true,
	"subscriptions.thread.add": true, "subscriptions.thread.mark": true, "subscriptions.thread.remove": true, "users.prefs.setNotifications": true,
	reactionsRemoveMethod: true, entitiesOpenMethod: true, entitiesCommentsMethod: true, appsShortcutsRunMethod: true, "huddles.join": true,
}

// writtenIn refuses what a call would write in a conversation that only stays
// to be read.
func (w *web) writtenIn(ctx context.Context, me caller, channel store.Channel, call *slackapi.Call) error {
	if !call.Changes || ownThere[call.Method] {
		return nil
	}
	return w.unpartedIn(ctx, me, channel, "")
}

// writtenOn is the same for a canvas, a list or a file the caller has.
func writtenOn(ctx context.Context, me caller, file store.File) error {
	parted, err := me.data.PartedOver(ctx, me.user.PK, file.PK)
	if err == nil && parted {
		err = slackapi.Refuse(partedRefusal)
	}
	return err
}

// readOnlyFor is why someone may only read a canvas or a list: a barrier, else
// as its method says it (code).
func readOnlyFor(ctx context.Context, me caller, file store.File, code string) error {
	if err := writtenOn(ctx, me, file); err != nil {
		return err
	}
	return slackapi.Refuse(code)
}

// heldOf is what the caller holds of a canvas or a list a barrier has only read
// (store.FileRight), for its screen to offer what they may still do; "" for one
// none has.
func heldOf(ctx context.Context, me caller, file store.File) (string, error) {
	if parted, err := me.data.PartedOver(ctx, me.user.PK, file.PK); err != nil || !parted {
		return "", err
	}
	return me.data.FileRight(ctx, me.user.PK, file.PK)
}
