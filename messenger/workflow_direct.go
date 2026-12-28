package messenger

import (
	"context"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// atHand puts a workflow's messages with who published it among their apps,
// made when there are none yet; published all the same where that fails.
func (w *web) atHand(ctx context.Context, me caller, bot int64) {
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{bot})
	if err != nil {
		return
	}
	channel, err := w.directBetween(ctx, caller{data: me.data, user: store.User{PK: bot, ID: people[bot].ID}, workspace: me.workspace}, me.user.PK)
	if err == nil {
		_ = w.putAway(ctx, me, channel, false)
	}
}

// outOfHand takes a workflow taken back or deleted from the apps of whoever
// has its messages, till it says something again: what it said stays there. An
// app's own bot stays while the app does.
func (w *web) outOfHand(ctx context.Context, me caller, workflow store.Workflow) {
	if workflow.Bot == 0 || workflow.App != "" {
		return
	}
	var left []store.LeftDM
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		left, err = writer.CloseDMsWith(workflow.Bot)
		return err
	}); err != nil {
		return
	}
	for _, one := range left {
		w.sayOpen(caller{account: account.Identity{UserID: one.Account}, user: store.User{ID: one.User}}, "im", one.Conversation, false)
	}
}
