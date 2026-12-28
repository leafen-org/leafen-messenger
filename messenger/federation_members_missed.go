package messenger

import (
	"context"
	"crypto/ed25519"
	"errors"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Someone who came into a copy with nobody asking the server that keeps the channel
// first is asked of it as they come (CameInto, JoinedCopy). Servers up to 0.10.4 didn't
// ask, and kept in the copy whom that server had refused: they read a private channel
// it never let them into. So as that server says whom of this one's people it has in
// the channel (members.here), it is asked of those here it hasn't, all of them at once:
// whom it lets in is in it there and in every copy, and who isn't is in the copy no
// more. Nor is one it knows to have gone out of the channel — taken out there, or gone by
// themselves —, whom a copy put back from a backup of before has in it again. A server of
// before says nothing of whom it has, so its copies stay as they are.

// membersMissed is what a server that keeps a channel is asked of people in a copy
// whom it hasn't in it.
const membersMissed = "members.missed"

// mostMissed is how many it is asked of at once.
const mostMissed = 200

// broughtIn is someone of another server as it tells of them.
type broughtIn struct{ ID, Name, Workflows string }

// askOfMissed asks the server that keeps a channel of the people here in its copy who
// aren't among those it has.
func (w *web) askOfMissed(ctx context.Context, data *store.Store, conversation int64, server, id string, has []string) error {
	ours, err := data.OursIn(ctx, conversation)
	if err != nil {
		return err
	}
	missed := []int64{}
	for id, user := range ours {
		if !slices.Contains(has, id) {
			missed = append(missed, user)
		}
	}
	if len(missed) == 0 {
		return nil
	}
	channel, err := data.ChannelByPK(ctx, 0, conversation)
	if err != nil {
		return err
	}
	place := store.Workspace{ID: firstWorkspace(channel), Org: channel.Org}
	people, err := data.PeopleByPK(ctx, place, missed)
	if err != nil {
		return err
	}
	slices.Sort(missed)
	called, runs := w.namedOutside(ctx, data), outsiderRuns(ctx, data, place.ID)
	for some := range slices.Chunk(missed, mostMissed) {
		told := []map[string]any{}
		for _, user := range some {
			if person := people[user]; person.ID != "" {
				told = append(told, speaker{id: person.ID, name: called(person), bot: person.Kind == "bot", runs: runs}.told())
			}
		}
		w.outbox.put(serverTarget+server, map[string]any{"op": membersMissed, "channel": id, "users": told})
	}
	w.federation.send(server)
	return nil
}

// takeMembersMissed lets people of a server a channel is shared with into it, in whose
// copy they are already, and says whom it doesn't (out).
func (w *web) takeMembersMissed(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		Users []broughtIn `json:"users"`
	}
	channel, server, shared, err := w.sharedWith(ctx, data, key, body, &asked)
	if err == nil {
		err = takesPeople(channel, shared)
	}
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, one := range asked.Users {
		if went, err := wentOut(ctx, data, channel, server, one.ID); err != nil {
			return nil, err
		} else if went {
			out = append(out, one.ID)
			continue
		}
		refusal := (*slackapi.Error)(nil)
		if err := w.letBroughtIn(ctx, data, channel, server, "", one, true); asRefusal(err, &refusal) {
			if refusal.Code == "restricted_action" {
				out = append(out, one.ID)
			}
		} else if err != nil {
			return nil, err
		}
	}
	return map[string]any{"out": out}, nil
}

// wentOut says whether someone of another server was in a channel kept here and went out
// of it since.
func wentOut(ctx context.Context, data *store.Store, channel store.Channel, server, id string) (bool, error) {
	user, err := data.RemoteUserOf(ctx, server, id)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if in, err := data.IsMember(ctx, channel.PK, user.PK); err != nil || in {
		return false, err
	}
	return data.WentOut(ctx, channel.Org, channel.ID, user.ID)
}

// missedOut takes those of the people a server was asked of whom it doesn't let in (out)
// out of the copy.
func (w *web) missedOut(ctx context.Context, data *store.Store, server, id string, out any) error {
	told, _ := out.([]any)
	people := []string{}
	for _, one := range told {
		if user, ok := one.(string); ok {
			people = append(people, user)
		}
	}
	return w.notLetIn(ctx, data, server, id, people...)
}

// notLetIn takes people out of the copy of a channel they came into here with nobody
// asking its host first — a guest given it, a newcomer to a workspace it is a default
// of — whom that host, told so, doesn't let in: it lets this organization bring nobody
// more.
func (w *web) notLetIn(ctx context.Context, data *store.Store, server, id string, people ...string) error {
	channel, err := data.ConversationPK(ctx, id)
	if err != nil {
		return nil
	}
	if host, err := data.HostOf(ctx, channel); err != nil || host != server {
		return err
	}
	out := []int64{}
	for _, id := range people {
		if user, _, err := data.UserPK(ctx, id); err == nil {
			out = append(out, user)
		} else if !errors.Is(err, store.ErrNotFound) {
			return err
		}
	}
	went := []int64{}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		went = went[:0]
		for _, user := range out {
			if left, err := writer.Leave(channel, user); err != nil {
				return err
			} else if !left {
				continue
			}
			if err := recordNotLetIn(writer, channel, user, w.now()); err != nil {
				return err
			}
			went = append(went, user)
		}
		return nil
	}); err != nil {
		return err
	}
	for _, user := range went {
		w.tellWent(ctx, data, channel, user)
	}
	return nil
}
