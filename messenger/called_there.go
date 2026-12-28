package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Someone of another server named in a canvas kept here, or called on by a
// comment in one or in a list, hears of it as those here do, on their
// activity: their own server is told (file.called), with the words, and
// shows it while the conversation they read it through is shared.

// mostSection is the longest a section's ID or an anchor told may be.
const mostSection = 200

// callThere tells the servers of some people of them that they were called
// on in a file kept here, by whom: the section and its line, or the comment.
func (w *web) callThere(ctx context.Context, data *store.Store, file store.File, by string, called map[string]any, people ...int64) {
	if w.federation == nil {
		return
	}
	for _, pk := range people {
		// Each one's own server: one met through a third is told at theirs.
		server, theirs, err := data.HomeOf(ctx, pk)
		if err != nil {
			continue
		}
		channel := mentionPlace(ctx, data, file, pk)
		if channel == "" {
			continue
		}
		event := map[string]any{"user": by}
		for name, value := range called {
			event[name] = value
		}
		// The channels it names go by name to a server they are shared with alone.
		if event, err = w.federation.named(ctx, server, event); err != nil {
			continue
		}
		names, _ := w.namesOutside(ctx, data, []string{by})
		w.outbox.put(serverTarget+server, map[string]any{"op": "file.called", "person": theirs, "channel": channel, "file": file.ID, "title": file.Title,
			"filetype": file.Filetype, "event": event, "names": names})
		w.federation.send(server)
	}
}

// tellCommentThere tells those of other servers a comment is heard by, who may
// open what it is said of, and those it names that it does.
func (w *web) tellCommentThere(ctx context.Context, me caller, file store.File, id string, heard, named []int64) {
	away := []int64{}
	for _, pk := range heard {
		if _, _, err := me.data.HomeOf(ctx, pk); err != nil {
			continue
		}
		if access, err := me.data.FileAccess(ctx, pk, file.PK); err == nil && access != "" {
			away = append(away, pk)
		}
	}
	if len(away) == 0 {
		return
	}
	comment, err := me.data.CommentByID(ctx, id)
	if err != nil {
		return
	}
	objects, err := w.commentRecords(ctx, me, []store.Comment{comment})
	if err != nil {
		return
	}
	said := map[string]any{"id": comment.ID, "thread": comment.Thread, "anchor": comment.Anchor, "quote": comment.Quote, "text": comment.Text, "created": comment.CreatedAt}
	files := []any{}
	for _, one := range objects[0].Files {
		files = append(files, map[string]any{"name": one.Name})
	}
	if len(files) > 0 {
		said["files"] = files
	}
	for _, pk := range away {
		w.callThere(ctx, me.data, file, me.user.ID, map[string]any{"comment": said, "named": slices.Contains(named, pk)}, pk)
	}
}

// commentThereWire is a comment of another server's as an item of someone's
// activity has it.
type commentThereWire struct {
	ID      string `json:"id"`
	User    string `json:"user"`
	Thread  string `json:"thread,omitempty"`
	Anchor  string `json:"anchor"`
	Quote   string `json:"quote,omitempty"`
	Text    string `json:"text"`
	Created int64  `json:"created"`
	Files   []struct {
		Name string `json:"name"`
	} `json:"files,omitempty"`
}

// takeCalled is someone here called on in a canvas or a list a server keeps,
// read in a conversation shared with it: put on their activity.
func (w *web) takeCalled(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var told struct {
		Person, Channel, File, Title, Filetype string
		Event                                  struct {
			User, Section, Line string
			Comment             *commentThereWire
			// Named is whether the comment names them; one that only answers doesn't.
			Named bool
		}
		Names map[string]string
		Yours []string
	}
	if err := json.Unmarshal(body, &told); err != nil || !store.RemoteIDOK(told.File) || told.Filetype != store.CanvasFiletype && told.Filetype != store.ListFiletype ||
		len(told.Event.Section) > mostSection || told.Event.Comment == nil && told.Event.Section == "" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	said := told.Event.Comment
	if said != nil && (!store.RemoteCommentOK(said.ID) || said.Thread != "" && !store.RemoteCommentOK(said.Thread) || len(said.Anchor) > mostSection || len(said.Files) > mostFiles) {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	keeper := "S" + strings.ToUpper(fingerprint(key))
	server, err := data.RemoteServerByID(ctx, keeper)
	if err != nil || !server.Connected() {
		return nil, slackapi.Refuse("not_connected")
	}
	// One kept here, or by a third server, isn't that one's to call in.
	if file, err := data.FileByID(ctx, told.File); err == nil && fileKeeper(file) != keeper {
		return map[string]any{}, nil
	}
	if known, err := data.RemoteCanvas(ctx, told.File); err == nil && known != keeper {
		return map[string]any{}, nil
	}
	pk, kind, err := data.UserPK(ctx, told.Person)
	if err != nil || kind == "remote" || kind == "bot" {
		return map[string]any{}, nil
	}
	place, err := data.ConversationPK(ctx, told.Channel)
	if err != nil {
		return map[string]any{}, nil
	}
	if in, err := data.IsMember(ctx, place, pk); err != nil || !in {
		return map[string]any{}, err
	}
	if with, err := data.SharedWith(ctx, place, keeper); err != nil || !with {
		return map[string]any{}, err
	}
	channel, err := data.ChannelByPK(ctx, 0, place)
	if err != nil {
		return nil, err
	}
	host := hostSays{web: w, data: data, server: server, channel: channel, names: told.Names, yours: told.Yours}
	// As of a line in the channel of who updated a canvas (hostSays.message), it
	// is the keeper's word that someone here did: they are read so in it too.
	actor := host.here(ctx, told.Event.User)
	if actor == 0 {
		actor = host.who(ctx, told.Event.User)
	}
	if actor == pk {
		return map[string]any{}, nil
	}
	one := store.CalledThere{Server: keeper, File: told.File, Title: cutTo(told.Title, mostTitle), Filetype: told.Filetype, Section: told.Event.Section, Line: cutTo(told.Event.Line, maxText)}
	if said != nil {
		if said.User, err = data.UserID(ctx, actor); err != nil {
			return nil, err
		}
		said.Text, said.Quote = cutTo(said.Text, maxText), cutTo(said.Quote, maxText)
		one.Section, one.Line, one.Comment, one.Thread = "", "", said.ID, cmpOr(said.Thread, said.ID)
		if one.Said, err = json.Marshal(said); err != nil {
			return nil, err
		}
	}
	return map[string]any{}, data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.KeepRemoteCanvas(told.File, keeper); err != nil {
			return err
		}
		return writer.NoteCalledThere(pk, place, actor, one, told.Event.Named, w.now().Truncate(time.Microsecond))
	})
}

// forgetCalled has a comment its keeper says is gone or changed, or a file
// that is gone, be so on the activity here too.
func (w *web) forgetCalled(ctx context.Context, data *store.Store, keeper, file string, event realtime.Event) {
	gone, changed := mcpArg(event, "gone"), map[string]any{}
	switch event["type"] {
	case "file_deleted":
	case fileCommentEvent:
		if changed, _ = event["comment"].(map[string]any); gone == "" && changed == nil {
			return
		}
	default:
		return
	}
	_ = data.Write(ctx, func(writer *store.Writer) error {
		if id := mcpArg(changed, "id"); gone == "" && id != "" {
			return writer.RetellCalledThere(keeper, file, id, cmpOr(mcpArg(changed, "thread"), id), cutTo(mcpArg(changed, "text"), maxText))
		}
		return writer.ForgetCalledThere(keeper, file, gone)
	})
}

// calledThere is what an activity item another server told of holds.
func calledThere(item store.Activity) (store.CalledThere, bool) {
	one := store.CalledThere{}
	err := json.Unmarshal([]byte(item.Detail), &one)
	return one, err == nil && one.Server != ""
}

// commentThereItem is a comment of another server's as its person's activity
// shows it.
func commentThereItem(one store.CalledThere) map[string]any {
	object := map[string]any{}
	_ = json.Unmarshal(one.Said, &object)
	object["file"], object["title"], object["filetype"] = one.File, one.Title, one.Filetype
	return object
}
