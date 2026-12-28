package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What waits on the administrators before a channel is shared with another
// organization, told where they are, as a request to invite someone here is
// (invite_request_cards.go): a member's invitation not sent yet
// (slack_connect_invite_requests), and one another organization's person took
// (slack_connect_approval_required). The messenger's bot writes to each
// administrator, or in the one channel they chose for it
// (settings.ConnectChannel), with buttons to approve or deny it
// (conversations.requestSharedInvite.approve/deny, and
// conversations.approveSharedInvite/declineSharedInvite). Once one of them
// decides, the lines say who did, and whoever invited hears what became of
// it; one that waits no more for another reason — its link turned off, its
// organization cut off — loses its buttons. On the other side whoever took it
// hears of the decision too (takeApproved, takeDeclined).

// The beginnings of the values of such a line's buttons: a member's
// invitation not sent yet, and one taken.
const (
	connectRequestValue = "connect_request|"
	connectTakenValue   = "connect_taken|"
)

// askToShare tells the administrators of an invitation that waits on them:
// where one workspace's look at it, as they chose; a channel in several has it
// decided by those who look after them all (decidesSharing), told each.
func (w *web) askToShare(ctx context.Context, me caller, invite store.ConnectInvite) {
	channel, err := me.data.ChannelByPK(ctx, 0, invite.Conversation)
	if err != nil {
		return
	}
	places, err := inWorkspaces(ctx, me.data, channel)
	if err != nil {
		return
	}
	line := func(language string, admins bool) (string, []any) {
		return w.connectCard(ctx, me, invite, language, admins)
	}
	cards, told := []store.RequestCard{}, map[int64]bool{}
	for _, place := range places {
		there := me
		if there.workspace, err = workspaceNamed(ctx, me.data, place); err != nil {
			continue
		}
		if len(places) == 1 {
			set, err := settingsOf(ctx, me.data, place)
			if err != nil {
				return
			}
			cards = w.tellAdministrators(ctx, there, set.ConnectChannel, line)
			break
		}
		cards = append(cards, w.tellThose(ctx, there, "", func(one store.Person) bool {
			if told[one.PK] || !isAdmin(one.Role) {
				return false
			}
			decides, err := decidesSharing(ctx, caller{data: me.data, user: store.User{PK: one.PK, ID: one.ID}, workspace: there.workspace}, channel)
			told[one.PK] = err == nil && decides
			return told[one.PK]
		}, line)...)
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.KeepConnectCards(invite.ID, cards) }); errors.Is(err, store.ErrMoved) {
		// Decided, or ended, as they were written.
		w.endCards(ctx, me, cards)
	}
	w.connectChanged(ctx, me, invite)
}

// connectCard is the line that tells of an invitation that waits, with its
// buttons. Where others than administrators read it, a private channel isn't
// named.
func (w *web) connectCard(ctx context.Context, me caller, invite store.ConnectInvite, language string, admins bool) (string, []any) {
	asked, about := w.shareSaid(ctx, me, invite, w.channelSaid(ctx, me, invite, admins), w.inviterHere(ctx, me, invite))
	value := connectRequestValue + invite.ID + "|"
	if invite.Status == "accepted" {
		value = connectTakenValue + invite.ID + "|"
	}
	elements := []any{askedSection(asked, language)}
	if invite.Note != "" && invite.Status != "accepted" {
		elements = append(elements, map[string]any{"type": "rich_text_quote", "elements": []any{textElement(invite.Note)}})
	}
	return asked.In(language), []any{
		map[string]any{"type": "rich_text", "elements": elements},
		askedContext(about, language),
		map[string]any{"type": "actions", "elements": []any{
			askedButton(meant.CardApprove, language, "primary", value+"approve", ""),
			askedButton(meant.CardDeny, language, "", value+"deny", ""),
		}},
	}
}

// shareSaid says who invites whom to a channel — or, once it is taken, who
// took it and by whose invitation —, and what they may do there.
func (w *web) shareSaid(ctx context.Context, me caller, invite store.ConnectInvite, where, by meant.Value) (meant.Line, meant.Line) {
	name, organization := w.whomInvited(ctx, me, invite)
	may := meant.Field(meant.CardMayDo, meant.Said(map[bool]meant.Line{true: meant.CardPostsOnly, false: meant.CardPostsAndInvites}[invite.Limited]))
	if invite.Status == "accepted" {
		return meant.CardTookChannel(where, name, organization), meant.On(meant.Field(meant.CardInvitedBy, by), meant.Said(may))
	}
	return meant.CardSharesChannel(where, name, by), may
}

// inviterHere is who sent an invitation from here, as a line names them.
func (w *web) inviterHere(ctx context.Context, me caller, invite store.ConnectInvite) meant.Value {
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{invite.InvitedBy})
	if by, known := people[invite.InvitedBy]; err == nil && known {
		return meant.User(by.ID)
	}
	return meant.Said(meant.CardSomeone)
}

// channelSaid is an invitation's channel as a line of the bot's names it:
// "#name", a private one's name alone, or only that it is private to those
// it is not theirs to know of.
func (w *web) channelSaid(ctx context.Context, me caller, invite store.ConnectInvite, admins bool) meant.Value {
	channel, err := me.data.ChannelByPK(ctx, 0, invite.Conversation)
	if err != nil || channel.Kind == "private" && !admins {
		return meant.Said(meant.CardPrivateChannel)
	}
	return channelInWords(channel)
}

// channelInWords is a channel's name as a line of the bot's says it.
func channelInWords(channel store.Channel) meant.Value {
	if channel.Kind == "private" {
		return meant.Name(channel.Name)
	}
	return meant.Name("#" + channel.Name)
}

// whomInvited is whom an invitation made here is for: who took it and their
// organization; before that, the person or the address it is to go to.
func (w *web) whomInvited(ctx context.Context, me caller, invite store.ConnectInvite) (meant.Value, meant.Value) {
	var taken struct {
		Team struct{ Name string } `json:"accepting_team"`
		User struct{ Name string } `json:"accepting_user"`
	}
	if invite.Accepting != "" && json.Unmarshal([]byte(invite.Accepting), &taken) == nil && taken.User.Name != "" {
		return meant.Name(taken.User.Name), meant.Name(taken.Team.Name)
	}
	if invite.Invitee != 0 {
		if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{invite.Invitee}); err == nil {
			if asked, known := people[invite.Invitee]; known {
				return meant.User(asked.ID), meant.Name("")
			}
		}
	}
	return meant.Name(invite.Email), meant.Name("")
}

// settleShare turns the lines that told of an invitation into what was
// decided of it — by me —, and tells whoever invited.
func (w *web) settleShare(ctx context.Context, me caller, invite store.ConnectInvite, approve bool) {
	cards := []store.RequestCard{}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		cards, err = writer.TakeConnectCards(invite.ID)
		return err
	}); err == nil {
		w.pressCards(ctx, me, cards, map[bool]string{true: "approve", false: "deny"}[approve])
	}
	line := meant.CardShareDenied
	if approve {
		line = meant.CardShareApproved
	}
	if name, _ := w.whomInvited(ctx, me, invite); invite.InvitedBy != me.user.PK {
		w.tellAsker(ctx, me, invite.InvitedBy, line(w.channelSaid(ctx, me, invite, true), name, meant.User(me.user.ID)))
	}
	w.connectChanged(ctx, me, invite)
}

// connectChanged tells the screens of the administrators, and of whoever
// invited, that what waits has changed.
func (w *web) connectChanged(ctx context.Context, me caller, invite store.ConnectInvite) {
	event := realtime.Event(slackapi.Fields(connectInvitesChangedEventWire{Type: connectInvitesChangedEvent}))
	w.toDeciders(ctx, me, invite.Conversation, event)
	if accounts, err := me.data.AccountsOf(ctx, []int64{invite.InvitedBy}); err == nil {
		w.live.Send(slices.Collect(maps.Values(accounts)), event)
	}
}

// toDeciders tells the screens of the administrators of every workspace a
// channel is in, the caller's own among them.
func (w *web) toDeciders(ctx context.Context, me caller, conversation int64, event realtime.Event) {
	places := []string{}
	if channel, err := me.data.ChannelByPK(ctx, 0, conversation); err == nil {
		places, _ = inWorkspaces(ctx, me.data, channel)
	}
	if !slices.Contains(places, me.workspace.ID) {
		places = append(places, me.workspace.ID)
	}
	for _, place := range places {
		w.toAdministrators(ctx, caller{data: me.data, workspace: store.Workspace{ID: place, Org: me.workspace.Org}}, event)
	}
}

// endShares takes the buttons off the lines that told of invitations that
// wait no more, decided by nobody.
func (w *web) endShares(ctx context.Context, me caller) {
	cards := []store.RequestCard{}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		cards, err = writer.ConnectCardsLeft()
		return err
	}); err != nil || len(cards) == 0 {
		return
	}
	w.endCards(ctx, me, cards)
	w.toAdministrators(ctx, me, realtime.Event(slackapi.Fields(connectInvitesChangedEventWire{Type: connectInvitesChangedEvent})))
}

// endCards takes the buttons off lines that asked for a decision no longer
// waited for, and says so in their place.
func (w *web) endCards(ctx context.Context, me caller, cards []store.RequestCard) {
	over := askedContext(meant.CardNoLongerWaits, delivery.WrittenLanguage(w.service.workspaceLocale(ctx, me.data, me.workspace)))
	for _, card := range cards {
		channel, err := me.data.ChannelByPK(ctx, me.user.PK, card.Conversation)
		if err != nil {
			continue
		}
		message, err := me.data.Message(ctx, card.Conversation, card.TS)
		if err != nil {
			continue
		}
		blocks := []map[string]any{}
		if err := json.Unmarshal([]byte(message.Blocks), &blocks); err != nil {
			continue
		}
		blocks = append(slices.DeleteFunc(blocks, func(block map[string]any) bool { return block["type"] == "actions" }), over)
		if raw, err := json.Marshal(blocks); err == nil {
			_ = w.redrawn(ctx, me, channel, card.TS, string(raw))
		}
	}
}

// turnAway tells the servers of people whose invitations waited here that
// they are let in no more — their copies are put away —, and takes the
// buttons off the lines that told of them. The invitations are ended
// already.
func (w *web) turnAway(ctx context.Context, me caller, waiting []store.ConnectInvite) {
	for _, one := range waiting {
		w.outbox.put(serverTarget+one.Server, map[string]any{"op": "invite.declined", "invite_id": keptAs(one)})
		w.federation.send(one.Server)
	}
	w.endShares(ctx, me)
}

// putCopiesAway archives, frozen, the copies of a server's channels that
// waited on its approval as the two organizations' connection ended.
// organization is who ended it, "" for someone here.
func (w *web) putCopiesAway(ctx context.Context, me caller, server, organization string) error {
	copies, err := me.data.CopiesLeft(ctx, server)
	if err != nil {
		return err
	}
	for _, pk := range copies {
		channel, err := me.data.ChannelByPK(ctx, me.user.PK, pk)
		if err != nil {
			return err
		}
		by := me
		if by.workspace.ID == "" {
			by.workspace = store.Workspace{ID: firstWorkspace(channel), Org: channel.Org}
		}
		if err := w.freezeCopy(ctx, by, channel, organization); err != nil {
			return err
		}
	}
	return nil
}
