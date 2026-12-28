package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A server that keeps a channel hears of whoever goes out of it on another
// (store/leaves_told.go), but not of those who went before the servers told it of
// everyone: it would have them in it for good, and open to them what it keeps. So
// as either server starts, the one that keeps the channel tells the other whom of
// its people it has there, and is told of those who aren't. It tells it in the
// order of everything else, so someone it let in is heard of before. A server from
// before this lets both go by.
//
// It says too whether that server may bring more of its people in
// (copy_nobody_more.go).
//
// And it is asked of those in the copy whom it hasn't (federation_members_missed.go).
//
// It says who else is in the channel with it, and the copy takes that as it is: who
// of the others was taken out of it alone, or never came into it, reads and writes in
// the channel all the same, and those here are to see that.

// membersAsk has the servers that keep channels here say whom they have there of
// this one's people, and tells those with channels kept here whom of theirs is in
// them.
func (f *federation) membersAsk(ctx context.Context, data *store.Store) {
	hosts, err := data.ChannelHosts(ctx)
	if err != nil {
		return
	}
	for _, host := range hosts {
		f.web.outbox.put(serverTarget+host, map[string]any{"op": "members.asked"})
		f.send(host)
	}
	servers := map[string]bool{}
	shared, _ := data.SharedChannels(ctx)
	for _, with := range shared {
		for _, server := range with {
			servers[server] = true
		}
	}
	for server := range servers {
		f.membersSay(ctx, data, server)
	}
}

// membersSay tells a server whom of its people is in each channel kept here and
// shared with it.
func (f *federation) membersSay(ctx context.Context, data *store.Store, server string) {
	shared, err := data.SharedChannels(ctx)
	if err != nil {
		return
	}
	for channel, with := range shared {
		if !slices.Contains(with, server) {
			continue
		}
		if err := f.sayMembers(ctx, data, server, channel); err != nil {
			return
		}
		f.send(server)
	}
}

// sayMembers is membersSay of one channel.
func (f *federation) sayMembers(ctx context.Context, data *store.Store, server, channel string) error {
	pk, err := data.ConversationPK(ctx, channel)
	if err != nil {
		return err
	}
	if about, err := data.ChannelByPK(ctx, 0, pk); err != nil || about.Archived || about.Kind != "public" && about.Kind != "private" {
		return err
	}
	limited, err := data.Limited(ctx, pk, server)
	if err != nil {
		return err
	}
	// Someone who came or went as it was read may be told of before it: it is read
	// again until nobody did.
	for said := []string(nil); ; {
		everyone, err := data.MemberIDs(ctx, pk)
		if err != nil || said != nil && slices.Equal(said, everyone) {
			return err
		}
		theirs, err := data.MembersOf(ctx, server)
		if err != nil {
			return err
		}
		own, err := data.OwnIDs(ctx, server)
		if err != nil {
			return err
		}
		others := slices.DeleteFunc(slices.Clone(everyone), func(id string) bool { return own[id] != "" })
		names, err := f.web.namesOutside(ctx, data, others)
		if err != nil {
			return err
		}
		f.web.outbox.put(serverTarget+server, map[string]any{"op": "members.here", "channel": channel, "users": append([]string{}, theirs[channel]...),
			"event": map[string]any{"users": others}, "names": names, "limited": limited})
		said = everyone
	}
}

// takeMembersAsked tells the server asking whom of its people is in the channels
// it is shared here.
func (w *web) takeMembersAsked(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, _ []byte) (map[string]any, error) {
	server := "S" + strings.ToUpper(fingerprint(key))
	w.federation.isThere(server)
	w.federation.membersSay(ctx, data, server)
	return nil, nil
}

// joinRest is how long someone being let into a channel by its host may take to
// be in its copy here.
const joinRest = 5 * time.Second

// takeMembersHere hears whom of this server's people the one that keeps a channel
// has in it, and tells it of those who aren't in its copy.
func (w *web) takeMembersHere(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var told struct {
		Channel string   `json:"channel"`
		Users   []string `json:"users"`
		// Others is who else is in it, of any server; a server from before it
		// was said says nothing.
		Others *struct {
			Users []string `json:"users"`
		} `json:"event"`
		Names   map[string]string `json:"names"`
		Limited *bool             `json:"limited"`
	}
	if err := json.Unmarshal(body, &told); err != nil {
		return nil, nil
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	w.federation.isThere(server)
	pk, err := data.ConversationPK(ctx, told.Channel)
	if err != nil {
		return nil, nil
	}
	if host, err := data.HostOf(ctx, pk); err != nil || host != server {
		return nil, err
	}
	if err := w.heardNobodyMore(ctx, data, pk, told.Limited); err != nil {
		return nil, err
	}
	if told.Others != nil {
		if err := w.othersAsThere(ctx, data, pk, server, told.Others.Users, told.Names); err != nil {
			return nil, err
		}
	}
	if err := w.askOfMissed(ctx, data, pk, server, told.Channel, told.Users); err != nil {
		return nil, err
	}
	gone := func(ctx context.Context, of []string) []string {
		in, err := data.MemberIDs(ctx, pk)
		if err != nil {
			return nil
		}
		return slices.DeleteFunc(slices.Clone(of), func(user string) bool { return slices.Contains(in, user) })
	}
	left := gone(ctx, told.Users)
	if len(left) == 0 {
		return nil, nil
	}
	guard.Go("shared channel members", func() {
		// One let in there is in the copy here a moment after.
		if !w.federation.rests(joinRest) {
			return
		}
		for _, user := range gone(w.loops.ctx(), left) {
			w.outbox.put(serverTarget+server, map[string]any{"op": store.MemberLeft, "channel": told.Channel, "quiet": true, "user": map[string]any{"id": user}})
		}
		w.federation.send(server)
	})
	return nil, nil
}

// othersAsThere has those of other servers in a copy be those the server that keeps
// the channel says are in it, whatever was done to them here.
func (w *web) othersAsThere(ctx context.Context, data *store.Store, conversation int64, server string, others []string, names map[string]string) error {
	defer w.federation.hold(conversation)()
	host, err := w.hostOf(ctx, data, conversation, server)
	// A copy put away stays as it was.
	if err != nil || host.channel.Archived {
		return err
	}
	host.names = names
	there := []int64{}
	for _, id := range others {
		if user := host.who(ctx, id); user != 0 {
			there = append(there, user)
		}
	}
	came, went := []int64{}, []int64{}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		came, went = came[:0], went[:0]
		here, err := writer.OthersIn(conversation)
		if err != nil {
			return err
		}
		for _, user := range there {
			if slices.Contains(here, user) {
				continue
			}
			if err := writer.Join(conversation, user, w.now()); err != nil {
				return err
			}
			came = append(came, user)
		}
		for _, user := range here {
			if slices.Contains(there, user) {
				continue
			}
			if _, err := writer.Leave(conversation, user); err != nil {
				return err
			}
			went = append(went, user)
		}
		return nil
	}); err != nil {
		return err
	}
	me := caller{data: data, workspace: store.Workspace{ID: firstWorkspace(host.channel), Org: host.channel.Org}}
	for _, user := range came {
		w.tellCopyMembers(ctx, me, host.channel, "member_joined_channel", user)
	}
	for _, user := range went {
		w.canvases.recheckPerson(user)
		w.tellCopyMembers(ctx, me, host.channel, "member_left_channel", user)
	}
	return nil
}
