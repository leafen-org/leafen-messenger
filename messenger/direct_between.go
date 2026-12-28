package messenger

import (
	"context"
	"errors"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// directBetween is the direct messages of a caller with someone, made when
// there are none yet, who hears it was.
func (w *web) directBetween(ctx context.Context, from caller, to int64) (store.Channel, error) {
	conversation, err := from.data.DirectMessage(ctx, from.workspace.Org, from.user.PK, to)
	if errors.Is(err, store.ErrNotFound) {
		var made store.Made
		if err = from.data.Write(ctx, func(writer *store.Writer) error {
			made, err = writer.Conversation(store.Conversation{Kind: "im", Org: from.workspace.Org, CreatedBy: from.user.PK, At: w.now(), Members: []int64{from.user.PK, to}})
			return err
		}); err == nil && !made.There {
			w.tellDirectMade(ctx, from.data, from.workspace, made.ID, from.user.PK, to, to)
		}
		conversation = made.ID
	}
	if err != nil {
		return store.Channel{}, err
	}
	return from.data.ConversationByID(ctx, to, from.workspace, conversation)
}

// tellDirectMade tells the two of a direct message just made that it was, as
// the Events API's im_created: each of them as their own (selfKey), so an app
// hears it by the token of the one it is told of — or as its bot, when it is
// the bot's —, the other named in it. The screens of shown alone put it on
// their list; whoever opened it is told so there by its opening (sayOpen), and
// the other's screens wait until something is said in it.
func (w *web) tellDirectMade(ctx context.Context, data *store.Store, workspace store.Workspace, made string, one, other, shown int64) {
	people, err := data.PeopleByPK(ctx, workspace, []int64{one, other})
	if err != nil {
		return
	}
	at := w.now().Unix()
	for _, pair := range [][2]int64{{one, other}, {other, one}} {
		mine, theirs := people[pair[0]], people[pair[1]]
		event := realtime.Event{"type": "im_created", "user": mine.ID, selfKey: mine.ID,
			"channel": map[string]any{"id": made, "is_im": true, "user": theirs.ID, "created": at, "is_org_shared": false}}
		if pair[0] == shown {
			w.live.Send([]string{mine.AccountID}, event)
		} else if mine.ID != "" {
			w.apps.hear(event)
		}
		if one == other {
			return
		}
	}
}
