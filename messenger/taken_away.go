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

// What is said in a conversation organizations share is its sender's
// organization's, whichever server keeps it: nobody of another changes it or
// takes it away, an administrator there neither, and each organization's
// rules on how long things are kept let go of what its own people sent
// alone. What an organization takes away goes on every server: its own asks
// the one that keeps the conversation (channel.forget, files.forget), which
// tells the copies.

// fromHere says whether someone is of this server's organizations.
func fromHere(ctx context.Context, data *store.Store, user int64) (bool, error) {
	_, _, err := data.HomeOf(ctx, user)
	if errors.Is(err, store.ErrNotFound) {
		return true, nil
	}
	return false, err
}

// takeAway deletes a message someone here may delete, wherever its channel
// is kept: there first, then here.
func (w *web) takeAway(ctx context.Context, me caller, channel store.Channel, message store.Stored) error {
	host, elsewhere := w.hostElsewhere(ctx, me.data, channel)
	if elsewhere {
		// In a copy put away, what stands there is asked for no more; what is
		// gone there already goes here alone.
		if err := w.takenThere(ctx, me, host, channel, message); err != nil && !channel.Archived && !w.goneThere(ctx, me, channel, message.TS, err) {
			return err
		}
	}
	err := w.deleteMessage(ctx, me, channel, message)
	if elsewhere && errors.Is(err, store.ErrNotFound) {
		return nil
	}
	return err
}

// goneThere says whether a channel's host, which refused to delete a
// message, has it no more: an older one says no more of it than that it
// failed, and is asked for it.
func (w *web) goneThere(ctx context.Context, me caller, channel store.Channel, ts int64, why error) bool {
	if code := refusedAs(why); code != "internal_error" {
		return code == "message_not_found"
	}
	server, err := me.data.HostOf(ctx, channel.PK)
	if err != nil {
		return false
	}
	host, err := w.hostOf(ctx, me.data, channel.PK, server)
	if err != nil {
		return false
	}
	page, err := w.askHistory(ctx, &host, map[string]any{"ts": store.TS(ts)})
	if err != nil {
		return refusedAs(err) == "message_not_found"
	}
	return len(page.Messages) == 1 && mcpArg(page.Messages[0], "subtype") == "tombstone"
}

// takenThere has a channel's host delete a message of someone here: as they
// ask it themselves, or as their organization does.
func (w *web) takenThere(ctx context.Context, me caller, host store.RemoteServer, channel store.Channel, message store.Stored) error {
	ts := store.TS(message.TS)
	if message.User == me.user.PK && me.user.ID != "" {
		_, err := w.forward(ctx, me, host, channel, "message.delete", map[string]any{"ts": ts})
		return err
	}
	if did, err := w.forgetThere(ctx, me.data, host, "channel.forget", map[string]any{"channel": channel.ID, "times": []string{ts}}); did || err != nil {
		return err
	}
	// An older host takes it from its writer alone.
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{message.User})
	if err != nil {
		return err
	}
	writer := people[message.User]
	_, err = w.askHost(ctx, me.data, host, "message.delete", map[string]any{"channel": channel.ID, "ts": ts,
		"user": speaker{id: writer.ID, name: w.namedOutside(ctx, me.data)(writer), bot: writer.Kind == "bot"}.told()})
	return err
}

// forgetThere asks a server that keeps what people here sent to let go of
// some of it. False where it doesn't take that: an older one, or one that
// hears nothing of this one any more. One that doesn't answer now is an
// error.
func (w *web) forgetThere(ctx context.Context, data *store.Store, host store.RemoteServer, op string, job map[string]any) (bool, error) {
	_, err := w.askHost(ctx, data, host, op, job)
	var refusal *slackapi.Error
	if asRefusal(err, &refusal) && !anotherTime[refusal.Code] && refusal.Code != "remote_unreachable" && refusal.Code != "internal_error" {
		return false, nil
	}
	return err == nil, err
}

// forgetFileThere has the server that keeps a file someone here put there
// delete it too; false where nothing is deleted there. rule says the rule on
// how long files are kept let go of it, not a person.
func (w *web) forgetFileThere(ctx context.Context, data *store.Store, file store.File, rule bool) (bool, error) {
	kept, elsewhere := strings.CutPrefix(file.URL, hostFilePrefix)
	if own, err := fromHere(ctx, data, file.User); !elsewhere || !own || file.Given() || err != nil {
		return false, err
	}
	server, id, _ := strings.Cut(kept, "/")
	host, err := data.RemoteServerByID(ctx, server)
	if err != nil {
		return false, err
	}
	did, err := w.forgetThere(ctx, data, host, "files.forget", map[string]any{"files": []string{id}, "rule": rule})
	// Shared with that server no more, it goes here whether or not it answers.
	if file.Apart {
		return did, nil
	}
	return did, err
}

// deleteEverywhere deletes a file someone here put up, on the server that
// keeps it too: forNow as removeFile has it.
func (w *web) deleteEverywhere(ctx context.Context, me caller, file store.File, forNow bool) error {
	there, err := w.forgetFileThere(ctx, me.data, file, me.user.PK == 0)
	if err != nil {
		return err
	}
	return w.removeFile(ctx, me, file, forNow, there)
}

// askedServer is the ID of the server a signed request comes from.
func askedServer(key ed25519.PublicKey) string {
	return "S" + strings.ToUpper(fingerprint(key))
}

// takeForget lets go of what people of the server that asks said in a
// conversation kept here and shared with it, as their organization says:
// messages by their times, or all from before a time, and canvases so.
func (w *web) takeForget(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		Channel string   `json:"channel"`
		Times   []string `json:"times"`
		Before  string   `json:"before"`
		// Canvases and lists last changed before then, in Unix seconds.
		Canvases int64 `json:"canvases"`
	}
	if json.Unmarshal(body, &asked) != nil || len(asked.Times) > forgottenAtOnce {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	server := askedServer(key)
	pk, err := data.ConversationPK(ctx, asked.Channel)
	if err != nil {
		return nil, found(err, "channel_not_found")
	}
	shared, err := data.SharedServers(ctx, pk)
	if err != nil || !slices.ContainsFunc(shared, func(one store.RemoteServer) bool { return one.ID == server }) {
		return nil, errors.Join(err, slackapi.Refuse("channel_not_found"))
	}
	if keeper, err := data.HostOf(ctx, pk); err != nil || keeper != "" {
		return nil, errors.Join(err, slackapi.Refuse("remote_unreachable"))
	}
	channel, err := data.ChannelByPK(ctx, 0, pk)
	if err != nil {
		return nil, err
	}
	for _, one := range asked.Times {
		ts, ok := store.ParseTS(one)
		if !ok {
			continue
		}
		message, err := data.Message(ctx, pk, ts)
		if errors.Is(err, store.ErrNotFound) || err == nil && message.Deleted {
			continue
		} else if err != nil {
			return nil, err
		}
		if home, _, err := data.HomeOf(ctx, message.User); err != nil || home != server {
			return nil, slackapi.Refuse("cant_delete_message")
		}
		me := caller{data: data, user: store.User{PK: message.User}, workspace: store.Workspace{ID: firstWorkspace(channel), Org: channel.Org}, remote: server}
		if err := w.deleteMessage(ctx, me, channel, message); err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
	}
	if before, ok := store.ParseTS(asked.Before); ok {
		w.forgetIn(ctx, data, pk, before, server)
	}
	if asked.Canvases > 0 {
		me := caller{data: data, workspace: store.Workspace{ID: firstWorkspace(channel), Org: channel.Org}}
		if err := w.letGoCanvases(ctx, me, func(after store.FileDue) ([]store.FileDue, error) {
			return data.CanvasesDueOf(ctx, pk, server, asked.Canvases, after, forgottenAtOnce)
		}); err != nil {
			return nil, err
		}
	}
	return map[string]any{}, nil
}

// takeFilesForgotten deletes files people of the server that asks put here,
// as they or their organization's rule deleted them there.
func (w *web) takeFilesForgotten(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		Files []string `json:"files"`
		Rule  bool     `json:"rule"`
	}
	if json.Unmarshal(body, &asked) != nil || len(asked.Files) > forgottenAtOnce {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	for _, id := range asked.Files {
		file, err := data.FileByID(ctx, id)
		if errors.Is(err, store.ErrNotFound) || err == nil && file.Deleted {
			continue
		} else if err != nil {
			return nil, err
		}
		if theirs, err := data.PutUpFrom(ctx, file.PK, askedServer(key)); err != nil || !theirs || file.Given() {
			return nil, errors.Join(err, slackapi.Refuse("cant_delete_file"))
		}
		me := caller{data: data}
		if at := slices.IndexFunc(workspaces, func(one store.Workspace) bool { return one.Org == file.Org }); at >= 0 {
			me.workspace = workspaces[at]
		}
		if !asked.Rule {
			me.user = store.User{PK: file.User}
		} else if held, err := data.FileHeld(ctx, file.PK); err != nil {
			return nil, err
		} else if held {
			// A hold here keeps it from any rule.
			continue
		}
		if err := w.deleteFile(ctx, me, file); err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
	}
	return map[string]any{}, nil
}

// tellCopies sends an event of a conversation kept here to the servers it is
// shared with alone: people here hear of it another way.
func (w *web) tellCopies(event map[string]any) {
	if w.federation != nil {
		w.federation.hear(event)
	}
}

// fileLeftMessages has the copies of a shared conversation take a file off
// the messages it was on, those deleted before it too: it stands among the
// conversation's files by them.
func (w *web) fileLeftMessages(ctx context.Context, me caller, file store.File, shares []store.FileShare) {
	for _, share := range shares {
		channel, err := me.data.ChannelByPK(ctx, 0, share.Conversation)
		if err != nil || w.federation == nil || len(w.federation.serversOf(ctx, channel.ID)) == 0 {
			continue
		}
		now, err := me.data.Message(ctx, share.Conversation, share.TS)
		if err != nil {
			continue
		}
		was := now
		was.Files = append(slices.Clone(now.Files), file)
		people, err := me.data.PeopleByPK(ctx, me.workspace, usersOf([]store.Stored{now}))
		if err != nil {
			continue
		}
		record, before := messageRecord(now, people, me.workspace.ID), messageRecord(was, people, me.workspace.ID)
		w.filesChanged(ctx, now, was, &record, &before, people)
		if now.Deleted {
			for _, one := range now.Files {
				record.Files = append(record.Files, w.fileObject(ctx, one, people))
			}
		}
		w.tellCopies(messageChanged(channel, record, nil, store.TS(w.now().UnixMicro())))
	}
}
