package messenger

import (
	"context"
	"crypto/ed25519"
	"errors"
	"maps"
	"slices"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// People of two servers who open the same direct message, or group of them, at
// the same time — or while their servers don't reach each other — have it on
// both, by an ID of each. Every server told of both goes by the one that comes
// first (store/openings.go) and the others give way to the server that keeps it:
//
//   - The one that gives way has its conversation go by the other's ID, with all
//     said in it, and tells the keeper so (group.yielded) after all it told
//     before. What is said there still by the ID it had goes to the keeper.
//   - The keeper goes on as it was, takes what the other tells by the ID that
//     gave way as said in its own, and asks it for whatever it wasn't told.
//     It tells everyone of its opening once more, for one that never heard it,
//     and once it has all of the other's: whoever shares it fills theirs anew.
//   - A server that doesn't settle them (0.10.4 and before) goes over to any
//     opening it is told of: so its own never comes before one of a server that
//     does, which keeps to its own, and both have one. It doesn't tell that it
//     went over, and what its people said just then it tells no one: it is
//     asked for all it has once it heard.
//
// Two servers that both went over to the other's, before either settled them,
// have a conversation that neither keeps: each asks the other whether it does
// (mend), and keeps it itself where it doesn't, telling so as of any opening.

// yielded is the word of a server that gave way, to the one it gave way to.
const yielded = "group.yielded"

// opensAsItsOwn refuses a conversation a server says someone opened who is
// another's, known to it by an ID all the same: what they have with people here
// would go to that server to keep.
func opensAsItsOwn(ctx context.Context, data *store.Store, server, id string) error {
	known, err := data.RemoteUserOf(ctx, server, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	if home, _, err := data.HomeOf(ctx, known.PK); err != nil || home != server {
		return errors.Join(err, slackapi.Refuse("user_not_found"))
	}
	return nil
}

// sharesOpened keeps a conversation another server opened, as it is settled,
// shared with that server: as its copy, or as one kept here.
func (w *web) sharesOpened(writer *store.Writer, settled store.Settled, server, from string, opener int64) error {
	invite := store.ConnectInvite{ID: newSecret("I", 8), Conversation: settled.PK, Server: server, InvitedBy: opener, Status: "approved", CreatedAt: w.now().Unix()}
	switch settled.Now.Server {
	case server:
		invite.Direction, invite.Host = "incoming", from
	case "":
		invite.Direction = "outgoing"
	default:
		return nil
	}
	return writer.SharesAlso(invite)
}

// settle goes on once another server's opening was written down: this one
// gives way, or tells everyone of its own again. again says that server told
// of it before, or may have: what is said there may not have come here, and
// all of it is asked for.
func (w *web) settle(ctx context.Context, data *store.Store, server string, settled store.Settled, again bool) error {
	w.federation.forget()
	switch {
	case settled.Now.Server == server && (again || settled.Moved()):
		if again {
			if err := data.Write(ctx, func(writer *store.Writer) error { return writer.Fill(settled.PK) }); err != nil {
				return err
			}
			w.federation.fill(settled.PK)
		}
		if !settled.Moved() {
			return nil
		}
		shared, err := data.SharedServers(ctx, settled.PK)
		if err != nil {
			return err
		}
		if len(shared) > 0 {
			w.outbox.put(serverTarget+server, map[string]any{"op": yielded, "channel": settled.ID})
			w.federation.send(server)
		}
		return w.tellRenumbered(ctx, data, settled)
	case settled.There && settled.Now.Server == "":
		return w.tellOpenedAgain(ctx, data, settled.PK, "")
	}
	return nil
}

// tellRenumbered has the screens of a conversation's people go by its ID now.
func (w *web) tellRenumbered(ctx context.Context, data *store.Store, settled store.Settled) error {
	if settled.Before.ID == settled.Now.ID {
		return nil
	}
	accounts, err := data.MemberAccounts(ctx, settled.PK)
	if err != nil {
		return err
	}
	w.live.Send(accounts, realtime.Event{"type": "channel_id_changed", "old_channel_id": settled.Before.ID, "new_channel_id": settled.Now.ID,
		"event_ts": store.TS(w.now().UnixMicro())})
	return nil
}

// tellOpenedAgain tells every server a direct message or a group kept here is
// shared with that it is, as its opening did. One that gave way meanwhile isn't
// this one's to tell of: told as its own by the ID of the server that keeps
// it, that server might give way to this one in turn. but is a server that has
// all of it already ("" for none).
func (w *web) tellOpenedAgain(ctx context.Context, data *store.Store, conversation int64, but string) error {
	return w.tellOpening(ctx, data, conversation, but, nil)
}

// tellOpening is tellOpenedAgain, saying more of the opening: that it ended and
// goes on (reopened; connect_again.go), or what one that waited for people to be
// introduced says (connect_late.go).
func (w *web) tellOpening(ctx context.Context, data *store.Store, conversation int64, but string, more map[string]any) error {
	id, keeper, err := data.KeptAs(ctx, conversation)
	if err != nil || keeper != "" {
		return err
	}
	channel, err := data.ChannelByPK(ctx, 0, conversation)
	if err != nil || channel.Archived || channel.Kind != "im" && channel.Kind != "mpim" {
		return err
	}
	servers, err := data.SharedServers(ctx, conversation)
	if err != nil {
		return err
	}
	members, by, err := data.OpenedAmong(ctx, conversation)
	if err != nil {
		return err
	}
	from, workspace, people, err := w.openerNow(ctx, data, channel, members, by)
	if err != nil || from.ID == "" {
		return err
	}
	for _, server := range servers {
		if server.ID == but {
			continue
		}
		job := map[string]any{"op": "group.open", "channel": id, "settles": true, "again": true,
			"from": map[string]any{"id": from.ID, "name": w.namedOutside(ctx, data)(from)}, "team": map[string]any{"id": workspace.ID, "name": workspace.Name}}
		maps.Copy(job, more)
		if channel.Kind == "im" {
			other := members[len(members)-1]
			if other == from.PK {
				other = members[0]
			}
			home, theirs, err := data.HomeOf(ctx, other)
			if err != nil || home != server.ID {
				continue
			}
			job["op"], job["user"] = "dm.open", theirs
		} else if job["members"], err = w.groupAsTold(ctx, data, server.ID, members, people); err != nil {
			return err
		}
		w.outbox.put(serverTarget+server.ID, job)
		w.federation.send(server.ID)
	}
	return nil
}

// openerNow is by whom direct messages or a group kept here are told of: whoever
// opened it, where they are of this server and here still, else another of its
// people in it ("" for none), and all of those it was opened among.
func (w *web) openerNow(ctx context.Context, data *store.Store, channel store.Channel, members []int64, by int64) (store.Person, store.Workspace, map[int64]store.Person, error) {
	people, err := data.PeopleByPK(ctx, store.Workspace{ID: firstWorkspace(channel), Org: channel.Org}, members)
	if err != nil {
		return store.Person{}, store.Workspace{}, nil, err
	}
	for _, pk := range slices.Concat([]int64{by}, members) {
		if person := people[pk]; slices.Contains(members, pk) && person.Kind != "remote" {
			if place, ok := w.personWorkspace(ctx, data, person.ID); ok {
				return person, place, people, nil
			}
		}
	}
	return store.Person{}, store.Workspace{}, people, nil
}

// speaking is a server that speaks of a conversation by an ID it has there:
// the one that keeps it, or one that opened it too, telling still what was said
// there before it gave way to this one — heard as if it kept it. What it tells
// of one kept by a third is that one's to tell: heard is false.
func (w *web) speaking(ctx context.Context, data *store.Store, conversation int64, id, server string) (said hostSays, heard bool, err error) {
	if said, err = w.hostOf(ctx, data, conversation, server); err == nil {
		return said, true, nil
	}
	if opened, failed := data.OpenedBy(ctx, conversation, id, server); failed != nil || !opened {
		return said, false, errors.Join(failed, err)
	}
	if said, heard, err = w.gaveWay(ctx, data, conversation, server); heard {
		said.as = id
	}
	return said, heard, err
}

// gaveWay is a server that gave way to this one in a conversation; false where
// a third keeps it.
func (w *web) gaveWay(ctx context.Context, data *store.Store, conversation int64, server string) (hostSays, bool, error) {
	said := hostSays{web: w, data: data}
	keeper, err := data.HostOf(ctx, conversation)
	if err != nil || keeper != "" {
		return said, false, err
	}
	if said.channel, err = data.ChannelByPK(ctx, 0, conversation); err != nil {
		return said, false, err
	}
	said.server, err = data.RemoteServerByID(ctx, server)
	return said, err == nil, err
}

// takeYielded is the word of a server that it gave way to this one in a
// conversation both opened, and told all it was told there: what this one
// hasn't is asked for. One kept by a third since is told so too, by a server
// that gives way to that one.
func (w *web) takeYielded(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	channel, server, shared, err := w.sharedWith(ctx, data, key, body, &struct{}{})
	if err != nil || !shared || channel.Kind != "im" && channel.Kind != "mpim" {
		return map[string]any{}, err
	}
	if err := data.Write(ctx, func(writer *store.Writer) error { return writer.ComesFrom(channel.PK, server) }); err != nil {
		return nil, err
	}
	w.federation.comes(coming{channel.PK, server})
	return map[string]any{}, nil
}

// wentOver is a server that settles no openings (0.10.4 and before), once it
// heard of one kept here again and goes by it: what is said there that didn't
// come here is asked for.
func (w *web) wentOver(ctx context.Context, data *store.Store, server string, told map[string]any) error {
	id, _ := told["channel"].(string)
	conversation, err := data.ConversationPK(ctx, id)
	if err != nil {
		return found(err, "channel_not_found")
	}
	if err := data.Write(ctx, func(writer *store.Writer) error { return writer.ComesFrom(conversation, server) }); err != nil {
		return err
	}
	w.federation.comes(coming{conversation, server})
	return nil
}

// errNotAsked is a server that can't say now whether it keeps a conversation.
var errNotAsked = errors.New("messenger: the other server can't be asked now")

// noMessage is a time nothing was said at, which a server asked for it knows
// the channel to answer.
const noMessage = "0.000001"

// mend has a conversation that no server may keep kept by one: by the server
// that is to, where it says so — asked for all of it once, as it may never have
// been —, else by this one, which tells the others.
func (w *web) mend(ctx context.Context, data *store.Store, conversation int64) error {
	if may, err := data.MayBeUnkept(ctx, conversation); err != nil || !may {
		return err
	}
	keeper, err := data.HostOf(ctx, conversation)
	if err != nil {
		return err
	}
	server, err := data.RemoteServerByID(ctx, keeper)
	if err != nil {
		return err
	}
	channel, err := data.ChannelByPK(ctx, 0, conversation)
	if err != nil {
		return err
	}
	_, err = w.federate(ctx, data, server.Address, "channel.history", map[string]any{"channel": channel.ID, "ts": noMessage})
	refusal := (*slackapi.Error)(nil)
	if asRefusal(err, &refusal) && refusal.Code == "message_not_found" {
		err = nil
	}
	if err == nil {
		if err := data.Write(ctx, func(writer *store.Writer) error {
			return errors.Join(writer.KeptThere(conversation), writer.Fill(conversation))
		}); err != nil {
			return err
		}
		w.federation.fill(conversation)
		return nil
	}
	if refusal == nil || refusal.Code != "channel_not_found" {
		return errNotAsked
	}
	kept := false
	if err := data.Write(ctx, func(writer *store.Writer) error {
		var err error
		kept, err = writer.KeepHere(conversation, keeper, w.now())
		return err
	}); err != nil || !kept {
		return err
	}
	w.federation.forget()
	return w.tellOpenedAgain(ctx, data, conversation, "")
}

// mendOpened mends a conversation as someone opens it again; what can't be told
// now is asked another time.
func (w *web) mendOpened(ctx context.Context, data *store.Store, id string) {
	conversation, err := data.ConversationPK(ctx, id)
	if err == nil {
		asking, cancel := context.WithTimeout(ctx, lookupWait)
		defer cancel()
		err = w.mend(asking, data, conversation)
	}
	unmended(err)
}

// unmended says in the server's log what kept a conversation from being
// mended, but for a server that can't be asked now: it is asked again.
func unmended(err error) {
	if !errors.Is(err, errNotAsked) {
		guard.Failed("a conversation two servers opened at once", err)
	}
}

// mendAll mends every conversation that no server may keep, once this server
// starts and, those whose server can't be asked, again after a while.
func (f *federation) mendAll() {
	for wait := time.Minute; f.web.unheld(); wait = min(2*wait, time.Hour) {
		ctx := f.web.loops.ctx()
		data := f.web.service.Data()
		if data == nil {
			return
		}
		left, err := data.Unkept(ctx)
		if err == nil && len(left) == 0 {
			return
		}
		for _, conversation := range left {
			unmended(f.web.mend(ctx, data, conversation))
		}
		if left, err = data.Unkept(ctx); err == nil && len(left) == 0 || !f.rests(wait) {
			return
		}
	}
}
