package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A copy's people write through its host: a message, its change or
// deletion, a reaction, sent to the server keeping the channel, signed, as
// the person they are there (the ID they have here). The host takes it as
// its own and sends it back to every copy with the rest; the copy writes it
// at once too, by the host's time, so its writer sees it as they would here.

// hostElsewhere is the server keeping a channel, false for one kept here.
// One whose keeper can't be read now is elsewhere all the same, at no
// address: nothing said in it stands here alone.
func (w *web) hostElsewhere(ctx context.Context, data *store.Store, channel store.Channel) (store.RemoteServer, bool) {
	host, err := data.HostOf(ctx, channel.PK)
	if err == nil && host == "" {
		return store.RemoteServer{}, false
	}
	server, _ := data.RemoteServerByID(ctx, host)
	return server, true
}

// forward asks a channel's host to do something as the caller. Someone who
// came into the copy without its host's knowing is let in there first; a bot
// that writes in it from outside stays outside there too (visits).
func (w *web) forward(ctx context.Context, me caller, host store.RemoteServer, channel store.Channel, op string, job map[string]any) (map[string]any, error) {
	return w.forwardAs(ctx, me, host, channel, speaker{pk: me.user.PK, id: me.user.ID, name: w.callerName(ctx, me), bot: me.bot != ""}, op, job)
}

// speaker is who does something in a channel kept elsewhere, as its host is
// told: a person with what their workspace lets them run of other
// organizations' workflows (connect_workflows.go).
type speaker struct {
	pk       int64
	id, name string
	bot      bool
	runs     string
}

func (who speaker) told() map[string]any {
	told := map[string]any{"id": who.id, "name": who.name, "bot": who.bot}
	if who.runs != "" && !who.bot {
		told["workflows"] = who.runs
	}
	return told
}

// mayHaveMoved are the refusals of a server that keeps a channel no more, or
// never heard of the ID it went by here: it gave way to another server that
// opened it too, or this one did (connect_openings.go).
var mayHaveMoved = map[string]bool{"remote_unreachable": true, "channel_not_found": true}

// forwardAs asks a channel's host to do something as someone: the server that
// keeps it now, by the ID it goes by now, and anew where either changed on the
// way.
func (w *web) forwardAs(ctx context.Context, me caller, host store.RemoteServer, channel store.Channel, who speaker, op string, job map[string]any) (map[string]any, error) {
	for tries := 1; ; tries++ {
		id, keeper, err := me.data.KeptAs(ctx, channel.PK)
		if err == nil && keeper != "" && keeper != host.ID {
			if known, err := me.data.RemoteServerByID(ctx, keeper); err == nil {
				host = known
			}
		}
		if err == nil {
			channel.ID = id
		}
		answer, err := w.forwardTo(ctx, me, host, channel, who, op, job)
		if !channel.Archived && refusedAs(err) == "is_archived" {
			w.foundArchived(ctx, me, channel)
		}
		if refusal := (*slackapi.Error)(nil); tries == 3 || !asRefusal(err, &refusal) || !mayHaveMoved[refusal.Code] {
			return answer, err
		}
		if now, keeps, failed := me.data.KeptAs(ctx, channel.PK); failed != nil || keeps == "" || now == id && keeps == keeper {
			return answer, err
		}
	}
}

func (w *web) forwardTo(ctx context.Context, me caller, host store.RemoteServer, channel store.Channel, who speaker, op string, job map[string]any) (map[string]any, error) {
	if who.runs == "" && !who.bot {
		who.runs = outsiderRuns(ctx, me.data, me.workspace.ID)
	}
	job["channel"], job["user"] = channel.ID, who.told()
	if who.bot {
		in, err := me.data.IsMember(ctx, channel.PK, who.pk)
		if err != nil {
			return nil, err
		}
		job["outside"] = !in
	}
	w.noteSent(channel, who.pk, op, job)
	answer, err := w.askHost(ctx, me.data, host, op, job)
	var refusal *slackapi.Error
	if asRefusal(err, &refusal) && refusal.Code == "not_in_channel" {
		if _, err := w.askHost(ctx, me.data, host, "member.joined", map[string]any{"channel": channel.ID, "user": who.told()}); err != nil {
			return nil, err
		}
		return w.askHost(ctx, me.data, host, op, job)
	}
	return answer, err
}

// askHost asks a server something for someone here, who is told why not as
// that server says it, or that it can't be reached.
func (w *web) askHost(ctx context.Context, data *store.Store, host store.RemoteServer, op string, job map[string]any) (map[string]any, error) {
	answer, err := w.federate(ctx, data, host.Address, op, job)
	var refusal *slackapi.Error
	if err != nil && !asRefusal(err, &refusal) {
		return nil, slackapi.Refuse("remote_unreachable")
	}
	return answer, err
}

func asRefusal(err error, refusal **slackapi.Error) bool {
	found, ok := err.(*slackapi.Error)
	if ok {
		*refusal = found
	}
	return ok
}

// sharedFrom is a request of a server about a channel kept here and shared
// with it, by one of its people who is in the channel, to say something there:
// none is taken in one that is archived.
func (w *web) sharedFrom(ctx context.Context, data *store.Store, key ed25519.PublicKey, body []byte, into any) (caller, store.Channel, store.User, error) {
	me, channel, user, err := w.askedFrom(ctx, data, key, body, into)
	if err == nil && channel.Archived {
		return caller{}, channel, user, slackapi.Refuse("is_archived")
	}
	return me, channel, user, err
}

// askedFrom is one about a channel archived or not.
func (w *web) askedFrom(ctx context.Context, data *store.Store, key ed25519.PublicKey, body []byte, into any) (caller, store.Channel, store.User, error) {
	var asked struct {
		Channel string `json:"channel"`
		User    struct {
			ID, Name  string
			Bot       bool
			Workflows string
		} `json:"user"`
		// Outside is of a bot that isn't in the channel where it is, and
		// writes in it all the same: an app let into public ones, a workflow.
		Outside bool `json:"outside"`
	}
	if json.Unmarshal(body, &asked) != nil || json.Unmarshal(body, into) != nil {
		return caller{}, store.Channel{}, store.User{}, slackapi.Refuse("invalid_arguments")
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	pk, err := data.ConversationPK(ctx, asked.Channel)
	if err != nil {
		return caller{}, store.Channel{}, store.User{}, found(err, "channel_not_found")
	}
	shared, err := data.SharedServers(ctx, pk)
	if err != nil || !slices.ContainsFunc(shared, func(one store.RemoteServer) bool { return one.ID == server }) {
		return caller{}, store.Channel{}, store.User{}, slackapi.Refuse("channel_not_found")
	}
	// One another server keeps now, which this one opened too, is that one's
	// to write in: that server tells the one that asks so.
	if keeper, err := data.HostOf(ctx, pk); err != nil || keeper != "" {
		return caller{}, store.Channel{}, store.User{}, errors.Join(err, slackapi.Refuse("remote_unreachable"))
	}
	// Someone never met here is in no channel of it: nobody is made of
	// whatever IDs a server asks with, but of a bot's that writes from outside.
	user, err := data.RemoteUserOf(ctx, server, asked.User.ID)
	never := errors.Is(err, store.ErrNotFound)
	if err != nil && !never {
		return caller{}, store.Channel{}, user, err
	}
	channel, err := data.ChannelByPK(ctx, user.PK, pk)
	if err != nil {
		return caller{}, channel, user, err
	}
	if !channel.IsMember {
		if may, err := visits(ctx, data, channel, server, asked.User.Bot && asked.Outside); err != nil {
			return caller{}, channel, user, err
		} else if !may {
			return caller{}, channel, user, slackapi.Refuse("not_in_channel")
		}
	}
	if asked.User.Name != "" || never {
		if err := data.Write(ctx, func(writer *store.Writer) (err error) {
			user, err = writer.RemoteUser(channel.Org, server, asked.User.ID, asked.User.Name, "", w.now())
			return err
		}); err != nil {
			return caller{}, channel, user, wordsRefused(err)
		}
	}
	heardRuns(ctx, data, user.PK, asked.User.Workflows)
	within, err := inWorkspaces(ctx, data, channel)
	if err != nil {
		return caller{}, channel, user, err
	}
	me := caller{data: data, user: user, workspace: store.Workspace{ID: firstWorkspace(channel), Org: channel.Org}, remote: server, within: within}
	return me, channel, user, nil
}

// visits says whether a bot another server says is outside a channel of its own
// (outside) writes in one kept here without coming into it, as a bot here does:
// it is on nobody's list of who is in the channel, there or here. A server that
// brings nobody more into it brings none that way either.
func visits(ctx context.Context, data *store.Store, channel store.Channel, server string, outside bool) (bool, error) {
	if !outside || channel.Kind != "public" && channel.Kind != "private" {
		return false, nil
	}
	limited, err := data.Limited(ctx, channel.PK, server)
	return err == nil && !limited, err
}

// takeReaction is another server's person reacting in a channel kept here.
func (w *web) takeReaction(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		TS   string `json:"ts"`
		Name string `json:"name"`
		Add  bool   `json:"add"`
	}
	me, channel, user, err := w.askedFrom(ctx, data, key, body, &asked)
	if err != nil {
		return nil, err
	}
	ts, ok := store.ParseTS(asked.TS)
	if !ok {
		return nil, slackapi.Refuse("message_not_found")
	}
	message, err := data.Message(ctx, channel.PK, ts)
	if err != nil {
		return nil, found(err, "message_not_found")
	}
	return map[string]any{}, w.putReaction(ctx, me, user, channel, message, asked.Name, asked.Add)
}
