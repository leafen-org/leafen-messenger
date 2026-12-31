package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Direct messages and groups that ended as two of their organizations were
// disconnected go on once those are connected again and one of their people
// opens them: the very same, all that was said in them there. The connection
// alone opens none. They are opened as they first were — by whoever may, with
// people who may be in them, every server asked (group.check) —, by the
// server that keeps them, which has every other open its copy (dm.open,
// group.open: reopened); a copy's server asks it to (reopen). One whose other
// server is of before this, which would keep its copy closed, stays closed.

// reopen is a server asking the keeper of direct messages or a group they
// both have to open them again, for one of its people.
const reopen = "group.reopen"

// errClosedThere is why one can't go on with a server of before.
func errClosedThere() error { return slackapi.Refuse("conversation_ended_elsewhere") }

// openAgain has direct messages or a group go on for the caller, who opens them
// by whom they are with; those that didn't end go on as they are.
func (w *web) openAgain(ctx context.Context, me caller, id string) error {
	conversation, err := me.data.ConversationPK(ctx, id)
	if err != nil {
		return found(err, "channel_not_found")
	}
	channel, err := me.data.ChannelByPK(ctx, me.user.PK, conversation)
	if err != nil || !channel.Archived {
		return err
	}
	if err := w.mayOpenAgain(ctx, me, channel); err != nil {
		return err
	}
	keeper, err := me.data.HostOf(ctx, conversation)
	if err != nil {
		return err
	}
	if keeper == "" {
		return w.openKeptAgain(ctx, me, channel, "", "")
	}
	host, err := me.data.RemoteServerByID(ctx, keeper)
	if err != nil {
		return err
	}
	_, err = w.askHost(ctx, me.data, host, reopen, map[string]any{"channel": channel.ID, "from": map[string]any{"id": me.user.ID, "name": w.callerName(ctx, me)},
		"team": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}})
	if refusal := (*slackapi.Error)(nil); asRefusal(err, &refusal) && refusal.Code == "unknown_method" {
		return errClosedThere()
	} else if err != nil {
		return err
	}
	return w.openCopyAgain(ctx, me, channel, host)
}

// mayOpenAgain refuses ended direct messages or a group to go on where the
// caller couldn't open them now: the organizations not connected, or the
// caller's own one with none, or the caller kept from others, or the people here
// from each other.
func (w *web) mayOpenAgain(ctx context.Context, me caller, channel store.Channel) error {
	if err := w.outsideRefused(); err != nil {
		return err
	}
	if err := w.refuseAcross(ctx, me, me.workspace.ID, "connect"); err != nil {
		return err
	}
	if err := keptFromConnect(ctx, me.data, me.workspace.Org, me.user.PK); err != nil {
		return err
	}
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return err
	}
	if isGuest(person.Role) {
		if err := guestMeets(ctx, me, channel.Others); err != nil {
			return err
		}
	}
	servers, locals, err := w.homesIn(ctx, me.data, channel.PK)
	if err != nil {
		return err
	}
	// Of a copy only its keeper is this server's to be connected with, as when
	// it was opened there: the keeper is with the rest.
	if keeper, err := me.data.HostOf(ctx, channel.PK); err != nil {
		return err
	} else if keeper != "" {
		servers = map[string][]string{keeper: nil}
	}
	for id := range servers {
		if known, err := me.data.RemoteServerByID(ctx, id); err != nil || !known.Connected() {
			return slackapi.Refuse("not_connected")
		}
	}
	if channel.Kind != "mpim" {
		return nil
	}
	return w.unparted(ctx, me, channel.Kind, locals)
}

// homesIn are those a direct message or a group was opened among: other
// servers' people, by the IDs they have at home, and this one's.
func (w *web) homesIn(ctx context.Context, data *store.Store, conversation int64) (servers map[string][]string, locals []int64, err error) {
	members, _, err := data.OpenedAmong(ctx, conversation)
	if err != nil {
		return nil, nil, err
	}
	servers = map[string][]string{}
	for _, pk := range members {
		home, theirs, err := data.HomeOf(ctx, pk)
		if errors.Is(err, store.ErrNotFound) {
			locals = append(locals, pk)
		} else if err != nil {
			return nil, nil, err
		} else {
			servers[home] = append(servers[home], theirs)
		}
	}
	return servers, locals, nil
}

// openKeptAgain has direct messages or a group kept here go on, for every
// server its people are of. asks is the one that asks for it, which let its
// own people in itself, and takes one that takes an invitation to it by the
// asking ("" for none): connected again and open there once this answers, it is
// told of it by the answer alone, and would refuse any word before.
func (w *web) openKeptAgain(ctx context.Context, me caller, channel store.Channel, asks, takes string) error {
	servers, _, err := w.homesIn(ctx, me.data, channel.PK)
	if err != nil {
		return err
	}
	for id, theirs := range servers {
		if id == asks {
			continue
		}
		known, err := me.data.RemoteServerByID(ctx, id)
		if err != nil || !known.Connected() {
			return slackapi.Refuse("not_connected")
		}
		// Asked now, not told later as a first opening is: what is said here
		// while its copy stays closed would reach nobody there.
		said, err := w.askHost(ctx, me.data, known, "group.check", map[string]any{"users": theirs})
		if err != nil {
			return err
		}
		if said["reopens"] != true {
			return errClosedThere()
		}
	}
	goesOn := false
	// Its line comes to the others with the rest of it, once they opened
	// theirs (tellOpening): it is shared with them from the same write on.
	if _, err := w.saySet(ctx, me, channel, func(writer *store.Writer) error {
		var err error
		if goesOn, err = writer.OpenAgain(channel.PK); err != nil {
			return err
		} else if !goesOn {
			return store.ErrMoved
		}
		for id := range servers {
			if err := writer.SharesAlso(store.ConnectInvite{ID: newSecret("I", 8), Conversation: channel.PK, Server: id, InvitedBy: me.user.PK, Status: "approved",
				CreatedAt: w.now().Unix(), Direction: "outgoing"}); err != nil {
				return err
			}
		}
		return nil
	}, "channel_unarchive", "un-archived the channel", map[string]string{"frozen": "1"}); errors.Is(err, store.ErrMoved) {
		// Another of its people opened it meanwhile.
		return nil
	} else if err != nil {
		return err
	}
	w.federation.forget()
	w.tellGoesOn(ctx, me.data, channel)
	return w.tellOpening(ctx, me.data, channel.PK, takes, map[string]any{"reopened": true})
}

// openCopyAgain has the copy here of direct messages or a group go on, which
// its keeper opened again.
func (w *web) openCopyAgain(ctx context.Context, me caller, channel store.Channel, keeper store.RemoteServer) error {
	goesOn := false
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		if goesOn, err = writer.OpenAgain(channel.PK); err != nil {
			return err
		}
		return errors.Join(writer.SharesAlso(store.ConnectInvite{ID: newSecret("I", 8), Conversation: channel.PK, Server: keeper.ID, InvitedBy: me.user.PK, Status: "approved",
			CreatedAt: w.now().Unix(), Direction: "incoming", Host: keeper.Address}), writer.Fill(channel.PK))
	}); err != nil {
		return err
	}
	w.federation.forget()
	w.federation.fill(channel.PK)
	if goesOn {
		w.tellGoesOn(ctx, me.data, channel)
	}
	return nil
}

// openInvited has direct messages kept here that ended go on as an
// invitation to them is taken on another server: as its inviter opens them.
func (w *web) openInvited(ctx context.Context, data *store.Store, invite store.DMInvite, id, server string) error {
	pk, err := data.ConversationPK(ctx, id)
	if err != nil {
		return err
	}
	channel, err := data.ChannelByPK(ctx, 0, pk)
	if err != nil || !channel.Archived {
		return err
	}
	if keeper, err := data.HostOf(ctx, pk); err != nil || keeper != "" {
		return err
	}
	me, err := w.callerOf(ctx, data, invite.Workspace, invite.InvitedBy)
	if err != nil {
		return err
	}
	return w.openKeptAgain(ctx, me, channel, server, server)
}

// takenAgain has direct messages of before that ended go on here as an
// invitation to them is taken, its server connected again by it: those it
// opened again, or, kept here, for it too.
func (w *web) takenAgain(ctx context.Context, me caller, channel store.Channel, server store.RemoteServer, team string, sent int64) error {
	aside := ""
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		if aside, err = writer.KnowServerInPlace(server, w.now()); err != nil {
			return err
		}
		if err := writer.KnowTeam(team, server.ID, server.Name, w.now()); err != nil {
			return err
		}
		return writer.MadeBeforeCut(server.ID, sent)
	}); err != nil {
		return wordsRefused(err)
	}
	w.letGoSetAside(ctx, me.data, aside)
	w.tellMayGoOn(ctx, me.data, server.ID)
	keeper, err := me.data.HostOf(ctx, channel.PK)
	switch {
	case err != nil:
		return err
	case keeper == "":
		return w.openKeptAgain(ctx, me, channel, server.ID, "")
	case keeper == server.ID:
		return w.openCopyAgain(ctx, me, channel, server)
	}
	return nil
}

// tellMayGoOn has the screens of who is in what ended with a server, connected
// now, read again whether they may open it again.
func (w *web) tellMayGoOn(ctx context.Context, data *store.Store, server string) {
	ended, err := data.EndedWith(ctx, server)
	if err != nil {
		guard.Failed("ended conversations of "+server, err)
		return
	}
	for pk, id := range ended {
		if accounts, err := data.MemberAccounts(ctx, pk); err == nil {
			w.live.Send(accounts, realtime.Event(slackapi.Fields(channelRulesChangedEventWire{Type: channelRulesChangedEvent, Channel: id})))
		}
	}
}

// tellGoesOn has the screens of a conversation's people let them write in it
// again.
func (w *web) tellGoesOn(ctx context.Context, data *store.Store, channel store.Channel) {
	if accounts, err := data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, realtime.Event{"type": "channel_unarchive", "channel": channel.ID})
	}
}

// takeReopen has direct messages or a group kept here go on, for one of its
// people on another server.
func (w *web) takeReopen(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		Channel string `json:"channel"`
		From    struct{ ID, Name string }
		Team    struct{ ID, Name string }
	}
	if err := json.Unmarshal(body, &asked); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	if known, err := data.RemoteServerByID(ctx, server); err != nil || !known.Connected() {
		return nil, slackapi.Refuse("not_connected")
	}
	if theirs, err := data.TeamOf(ctx, asked.Team.ID, server); err != nil || !theirs {
		return nil, errors.Join(err, slackapi.Refuse("not_connected"))
	}
	pk, err := data.ConversationPK(ctx, asked.Channel)
	if err != nil {
		return nil, found(err, "channel_not_found")
	}
	channel, err := data.ChannelByPK(ctx, 0, pk)
	if err != nil {
		return nil, err
	}
	// Whose it was: another's is said to be none.
	by, err := data.RemoteUserOf(ctx, server, asked.From.ID)
	if err != nil {
		return nil, found(err, "channel_not_found")
	}
	members, _, err := data.OpenedAmong(ctx, pk)
	if err != nil {
		return nil, err
	}
	if keeper, err := data.HostOf(ctx, pk); err != nil || keeper != "" || !slices.Contains(members, by.PK) {
		return nil, errors.Join(err, slackapi.Refuse("channel_not_found"))
	}
	if !channel.Archived {
		return map[string]any{}, nil
	}
	if err := w.outsideRefused(); err != nil {
		return nil, err
	}
	_, locals, err := w.homesIn(ctx, data, pk)
	if err != nil {
		return nil, err
	}
	own := []string{}
	people, err := data.PeopleByPK(ctx, store.Workspace{Org: channel.Org}, locals)
	if err != nil {
		return nil, err
	}
	for _, one := range locals {
		own = append(own, people[one].ID)
	}
	workspace, _, err := w.ownPeople(ctx, data, own)
	if err != nil {
		return nil, err
	}
	me := caller{data: data, user: by, workspace: workspace, remote: server}
	if channel.Kind == "mpim" {
		if err := w.unparted(ctx, me, channel.Kind, locals); err != nil {
			return nil, err
		}
	}
	return map[string]any{}, w.openKeptAgain(ctx, me, channel, server, "")
}
