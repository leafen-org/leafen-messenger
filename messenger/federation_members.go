package messenger

import (
	"context"
	"crypto/ed25519"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A server its channel is shared with brings its own people into it, where
// the invitation lets it (not one limited to posting): each is let in by the
// host, which tells every copy, and then into the copy.

// joinElsewhere asks a channel's host to let people of this server in, and says
// whom it did: not those after one it refused.
func (w *web) joinElsewhere(ctx context.Context, me caller, host store.RemoteServer, channel store.Channel, people []store.Person) ([]store.Person, error) {
	pks := []int64{}
	for _, person := range people {
		pks = append(pks, person.PK)
	}
	if err := mayJoinCopy(ctx, me.data, channel.PK, (*store.Writer).MayJoin, pks...); err != nil {
		return nil, err
	}
	called := w.namedOutside(ctx, me.data)
	for at, person := range people {
		who := speaker{id: person.ID, name: called(person), bot: person.Kind == "bot", runs: outsiderRuns(ctx, me.data, me.workspace.ID)}
		job := map[string]any{"channel": channel.ID, "user": who.told(), "by": me.user.ID}
		if _, err := w.askHost(ctx, me.data, host, "member.joined", job); err != nil {
			return people[:at], err
		}
	}
	return people, nil
}

// mayJoinCopy refuses people this server doesn't let into its copy of a channel —
// kept to groups they aren't in, or from guests, or one its host lets nobody more
// into, as may says — before the channel's host hears of
// any: whom it is told of is in the channel there, and in every other copy.
func mayJoinCopy(ctx context.Context, data *store.Store, conversation int64, may func(*store.Writer, int64, int64) error, people ...int64) error {
	return restrictedRefusal(data.Write(ctx, func(writer *store.Writer) error {
		for _, person := range people {
			if err := may(writer, conversation, person); err != nil {
				return err
			}
		}
		return nil
	}))
}

// takesPeople refuses a server's people a channel that isn't one it is shared, or that
// is archived.
func takesPeople(channel store.Channel, shared bool) error {
	switch {
	case !shared || channel.Kind != "public" && channel.Kind != "private":
		return slackapi.Refuse("channel_not_found")
	case channel.Archived:
		return slackapi.Refuse("is_archived")
	}
	return nil
}

// takeMemberJoined lets someone of a server a channel is shared with into it.
func (w *web) takeMemberJoined(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		User broughtIn `json:"user"`
		By   string    `json:"by"`
		// Quiet is one back in their workspace there, whom no line says joined.
		Quiet bool `json:"quiet"`
	}
	channel, server, shared, err := w.sharedWith(ctx, data, key, body, &asked)
	if err == nil {
		err = takesPeople(channel, shared)
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{}, w.letBroughtIn(ctx, data, channel, server, asked.By, asked.User, asked.Quiet)
}

// letBroughtIn lets someone of a server a channel is shared with into it, brought by another
// there (by, "" for nobody), and nothing where they are in it: restricted_action where
// that server brings nobody more.
func (w *web) letBroughtIn(ctx context.Context, data *store.Store, channel store.Channel, server, by string, one broughtIn, quiet bool) error {
	if !store.RemoteIDOK(one.ID) {
		return slackapi.Refuse("invalid_arguments")
	}
	member := func(id string) (store.User, bool) {
		user, err := data.RemoteUserOf(ctx, server, id)
		if err != nil {
			return user, false
		}
		in, err := data.ChannelByPK(ctx, user.PK, channel.PK)
		return user, err == nil && in.IsMember
	}
	if user, in := member(one.ID); in {
		heardRuns(ctx, data, user.PK, one.Workflows)
		return nil
	}
	// One who was in it is back in it, whoever may be brought in anew.
	back := false
	if user, err := data.RemoteUserOf(ctx, server, one.ID); err == nil && quiet {
		if back, err = data.WasIn(ctx, channel.PK, user.PK); err != nil {
			return err
		}
	}
	if limited, err := data.Limited(ctx, channel.PK, server); err != nil {
		return err
	} else if limited && !back {
		return slackapi.Refuse("restricted_action")
	}
	var user store.User
	if err := data.Write(ctx, func(writer *store.Writer) (err error) {
		user, err = writer.RemoteUser(channel.Org, server, one.ID, one.Name, "", w.now())
		return err
	}); err != nil {
		return wordsRefused(err)
	}
	heardRuns(ctx, data, user.PK, one.Workflows)
	me := caller{data: data, user: user, workspace: store.Workspace{ID: firstWorkspace(channel), Org: channel.Org}, remote: server}
	if by, in := member(by); in {
		me.user = by
	}
	if _, err := w.bringIn(ctx, me, channel, []store.Person{{PK: user.PK, ID: user.ID}}, !quiet); err != nil {
		return err
	}
	return data.Write(ctx, func(writer *store.Writer) error { return writer.ForgetPlace(channel.PK, user.PK) })
}
