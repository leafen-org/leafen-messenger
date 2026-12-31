package messenger

import (
	"context"
	"maps"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// making is a channel being made by someone, who is in it and manages it, in
// two halves (said_set.go).
type making struct {
	// id is its ID where it is made as it was asked for before (bring_in_last.go), "" for a fresh one.
	id         string
	place      store.Workspace
	kind, name string
	// about is what it is for, "" for nothing said.
	about string
	// code is a code channel, which begins with no line of its maker coming in.
	code bool
	// orgWide makes it the whole organization's.
	orgWide bool
	// inPlace is one that takes another's place, managed by who managed that.
	inPlace bool
	// made is the channel and joined its maker's line, once kept.
	made   store.Made
	joined int64
}

// madeAs is the channel a call asks to make; byKind asks the caller's kind of
// account whether they may make a public one, which an administrator's own
// tool (admin.conversations.create) doesn't. A code channel (code) is named
// as its session is (agent_channel_name.go), beside others of the same
// name, and begins with no line of its maker coming in. That tool's org_wide
// makes it the whole organization's, whose people are told of it once, and its
// description says what it is for.
func (w *web) madeAs(ctx context.Context, call *slackapi.Call, byKind, code bool) (caller, making, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, making{}, err
	}
	// team_id is the workspace to make it in, one the caller is in (the
	// first when none is given, and an app's token makes it where the app is
	// installed).
	place := me.workspace
	if team := arg(call, "team_id"); team != "" && me.app == "" && me.bot == "" {
		found, ok := me.in(team)
		if !ok {
			return me, making{}, slackapi.Refuse("team_access_not_granted")
		}
		place = found
	}
	kind := "public"
	if flag(call, "is_private") {
		kind = "private"
	} else if byKind {
		there := me
		there.workspace = place
		if err := w.accountMay(ctx, there, "create_public_channel"); err != nil {
			return me, making{}, err
		}
	}
	name := arg(call, "name")
	if !code {
		if name, err = channelName(call); err != nil {
			return me, making{}, err
		}
		if taken, err := me.data.NameTakenIn(ctx, me.workspace.Org, name, []string{place.ID}, 0); err != nil {
			return me, making{}, err
		} else if taken {
			return me, making{}, slackapi.Refuse("name_taken")
		}
	}
	one := making{place: place, kind: kind, name: name, code: code}
	if !byKind && !code {
		one.orgWide, one.about = flag(call, "org_wide"), arg(call, "description")
	}
	return me, one, nil
}

func (w *web) keepMade(writer *store.Writer, me caller, one *making) (err error) {
	now := w.now()
	if one.made, err = writer.Conversation(store.Conversation{
		ID: one.id, Kind: one.kind, Org: me.workspace.Org, Workspaces: []string{one.place.ID}, Name: one.name,
		CreatedBy: me.user.PK, At: now, Members: []int64{me.user.PK},
	}); err != nil {
		return err
	}
	channel := one.made.PK
	if err := writer.LetIn(one.place.ID, me.user.PK, channel); err != nil {
		return err
	}
	if one.orgWide {
		if err := writer.PlaceChannel(channel, nil, true); err != nil {
			return err
		}
	}
	if one.about != "" {
		if err := writer.SetPurpose(channel, one.about, me.user.PK, now); err != nil {
			return err
		}
	}
	if err := w.audit(writer, me, "channel_created", namedChannel(store.AuditedChannel{ID: one.made.ID, Kind: one.kind, Name: one.name}), nil); err != nil {
		return err
	}
	// Who makes a channel manages it.
	if !one.inPlace {
		if err := writer.SetManager(channel, me.user.PK, true, now.Unix()); err != nil {
			return err
		}
	}
	if one.code {
		return nil
	}
	if one.joined, err = writer.Post(store.Message{Conversation: channel, User: me.user.PK, Subtype: "channel_join", At: now}); err != nil {
		return err
	}
	return writer.ReadUpTo([]store.ReadPosition{{Conversation: channel, User: me.user.PK, TS: one.joined}})
}

// tellMade tells of a channel made, and answers it.
func (w *web) tellMade(ctx context.Context, me caller, one making) (store.Channel, error) {
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, one.made.ID)
	if err != nil {
		return channel, err
	}
	if one.kind == "public" {
		w.tellChannel(ctx, me, channel, realtime.Event{"type": "channel_created", "channel": map[string]any{
			"id": channel.ID, "name": one.name, "created": channel.CreatedAt, "creator": me.user.ID, "context_team_id": one.place.ID,
		}})
	} else {
		// Of a private one its maker alone hears, in each of their windows, whoever made it for them.
		if accounts, err := me.data.AccountsOf(ctx, []int64{me.user.PK}); err == nil {
			w.live.Send(slices.Collect(maps.Values(accounts)), realtime.Event{"type": "channel_joined", "channel": conversationObject(me, channel, nil)})
		}
	}
	if !one.code {
		w.sendMessage(ctx, me, channel, joinMessage(me.user.ID, one.joined))
	}
	return channel, nil
}
