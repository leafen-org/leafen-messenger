package messenger

import (
	"context"
	"strconv"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// joinUntil reads conversations.join's until (unix seconds): joining for a
// while — today only, 48 hours, a week. It must be later than now and within
// eight days; none joins for good.
func joinUntil(call *slackapi.Call, now time.Time) (int64, error) {
	raw := arg(call, "until")
	if raw == "" {
		return 0, nil
	}
	until, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || until <= now.Unix() || until > now.Add(8*24*time.Hour).Unix() {
		return 0, slackapi.Refuse("invalid_until")
	}
	return until, nil
}

// keepMembership makes a temporary member one for good: at once, with no line
// in the channel.
func (w *web) keepMembership(ctx context.Context, me caller, channel store.Channel) (slackapi.Result, error) {
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetLeaveAt(channel.PK, me.user.PK, 0) }); err != nil {
		return nil, err
	}
	kept, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, channel.ID)
	if err != nil {
		return nil, err
	}
	w.live.Send([]string{me.account.UserID}, realtime.Event{"type": "channel_joined", "channel": conversationObject(me, kept, nil)})
	return w.joinedAnswer(ctx, me, kept, false)
}

// leaveDue takes temporary members out of the channels whose time has come,
// as leaving does: no line in the channel, they and its people hear of it.
func (w *web) leaveDue(ctx context.Context) {
	data := w.service.Data()
	if data == nil {
		return
	}
	due, err := data.DueLeaves(ctx, w.now())
	if err != nil {
		return
	}
	for _, one := range due {
		left := false
		if err := data.Write(ctx, func(writer *store.Writer) error {
			var err error
			if left, err = writer.LeaveIfDue(one.Conversation, one.User, w.now()); err != nil || !left {
				return err
			}
			return recordLeft(writer, one.Conversation, one.User, 0, w.now())
		}); err != nil || !left {
			continue
		}
		w.tellWent(ctx, data, one.Conversation, one.User)
	}
}

// tellWent tells someone who went out of a channel by nobody's doing here, and those in
// it, that they did.
func (w *web) tellWent(ctx context.Context, data *store.Store, conversation, user int64) {
	w.canvases.recheckPerson(user)
	channel, err := data.ChannelByPK(ctx, user, conversation)
	if err != nil {
		return
	}
	people, err := data.PeopleByPK(ctx, store.Workspace{Org: channel.Org}, []int64{user})
	if err != nil || people[user].ID == "" {
		return
	}
	if account := people[user].AccountID; account != "" {
		w.live.Send([]string{account}, leftEvent(channel, people[user].ID, ""))
	}
	if accounts, err := data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, realtime.Event{"type": "member_left_channel", "user": people[user].ID, "channel": channel.ID,
			"channel_type": memberChannelType(channel.Kind)})
	}
}
