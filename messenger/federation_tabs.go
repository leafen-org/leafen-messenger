package messenger

import (
	"context"
	"errors"
	"maps"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/canvasdoc"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A canvas or a list stays with the server of the organization that made it,
// wherever it is shared: one of a copy's people may put one of the copy's at
// the top of the host's channel. The copy gives it to its copy of the channel,
// so whoever is in the channel may open it there, and tells the host, which
// keeps it as the copy's file (its address "leafen-host:<server>/<file>", as a
// copy keeps its host's): the tab and its title. Whoever opens it — on the
// host, or on another server the channel is shared with, by way of the host —
// is answered by the server that keeps it; what changes in it that server tells
// the host, and the host the other servers.

// shutArg says, of a tab one of its people puts at the top of a host's channel,
// that the channel doesn't have what it is (store.ShutTab).
const shutArg = "shut"

// keptThere is a canvas or a list of the asking server's that a tab puts in
// a channel kept here: with no title where the channel doesn't have it.
type keptThere struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Filetype string `json:"filetype"`
}

// fileKeeper is the server that keeps a file brought here from another, ""
// for one of this server's own.
func fileKeeper(file store.File) string {
	rest, ok := strings.CutPrefix(file.URL, hostFilePrefix)
	if !ok {
		return ""
	}
	server, _, _ := strings.Cut(rest, "/")
	return server
}

// keeperOf is the server that keeps a canvas or a list by its ID, "" for
// this one or one unknown.
func keeperOf(ctx context.Context, data *store.Store, id string) string {
	file, err := data.FileByID(ctx, id)
	if err == nil {
		return fileKeeper(file)
	}
	if errors.Is(err, store.ErrNotFound) {
		server, _ := data.RemoteCanvas(ctx, id)
		return server
	}
	return ""
}

// tabKeptHere puts a canvas or a list of this server's at the top of a
// channel another server keeps: the host adds the tab, then the copy here
// is given the file, as a tab gives it to a channel kept here.
func (w *web) tabKeptHere(ctx context.Context, me caller, call *slackapi.Call, host store.RemoteServer, channel store.Channel, file store.File, access string) (slackapi.Result, error) {
	if !host.Connected() {
		return nil, slackapi.Refuse("channel_not_found")
	}
	kind := map[bool]string{true: "lists", false: "canvases"}[file.Filetype == store.ListFiletype]
	for _, what := range []string{"connect", kind} {
		if err := w.refuseAcrossIn(ctx, me, channel, what); err != nil {
			return nil, err
		}
	}
	out, err := w.leaving(ctx, me, host, "conversations.tabs.add", call)
	if err != nil {
		return nil, err
	}
	gives, err := w.givesAtTop(ctx, me, file, access)
	if err != nil {
		return nil, err
	}
	open := gives
	if !open {
		if open, err = me.data.OpenTo(ctx, file.PK, channel.PK); err != nil {
			return nil, err
		}
	}
	title, args := file.Title, maps.Clone(out.call.Args)
	if delete(args, shutArg); !open {
		title, args[shutArg] = "", "true"
	}
	out.call = with(out.call, args)
	answer, err := w.askKeeper(ctx, me, out, map[string]any{"id": file.ID, "title": title, "filetype": file.Filetype})
	if err != nil {
		return nil, err
	}
	if gives {
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			return giveAtTop(writer, me, file, tabGrant(call, channel.PK), w.now())
		}); err != nil {
			return nil, err
		}
	}
	w.announceGiven(ctx, me, file)
	// What it holds now says nothing in the host's channel; what it gains
	// does (canvas_said_elsewhere.go).
	if file.Filetype == store.CanvasFiletype {
		w.canvases.noteCanvasNow(ctx, me.data, file)
	}
	return slackapi.Result(answer), nil
}

// keepCopyAt keeps a canvas a person copied, at the top of a channel when one
// is named: one another server keeps has its host put it there, the canvas
// staying here.
func (w *web) keepCopyAt(ctx context.Context, call *slackapi.Call, me caller, made canvasdoc.Canvas, channel *store.Channel, copied store.File) (store.File, error) {
	if channel == nil {
		return w.keepCanvas(ctx, me, made, nil, false, false, copied)
	}
	host, elsewhere := w.hostElsewhere(ctx, me.data, *channel)
	if !elsewhere {
		return w.keepCanvas(ctx, me, made, channel, false, false, copied)
	}
	// An app or a workflow of this server would change its copy alone.
	if _, within := call.As.(caller); within {
		return store.File{}, slackapi.Refuse("channel_kept_elsewhere")
	} else if host.ID == "" {
		return store.File{}, slackapi.Refuse("remote_unreachable")
	}
	file, err := w.keepCanvas(ctx, me, made, nil, false, false, copied)
	if err != nil {
		return file, err
	}
	_, err = w.tabKeptHere(ctx, me, &slackapi.Call{Args: map[string]any{"channel": channel.ID, "file_id": file.ID}}, host, *channel, file, "owner")
	return file, err
}

// keepTabbed keeps the asking server's canvas or list a tab of a channel
// here names, for the tab to stand on.
func (w *web) keepTabbed(ctx context.Context, me caller, method string, args map[string]any, file keptThere) error {
	if method != "conversations.tabs.add" || file.ID != mcpArg(args, "file_id") {
		return slackapi.Refuse("invalid_arguments")
	}
	title := file.Title
	if letters := []rune(title); len(letters) > mostTitle {
		title = string(letters[:mostTitle])
	}
	err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.KeepElsewhere(store.OldFile{ID: file.ID, Org: me.workspace.Org, Title: title, Filetype: file.Filetype, User: me.user.PK,
			URL: hostFilePrefix + me.remote + "/" + file.ID}, me.remote, w.now())
	})
	if errors.Is(err, store.ErrAnothers) {
		return slackapi.Refuse("file_not_found")
	}
	return wordsRefused(err)
}

// relayed asks the server that keeps a canvas or a list a person of another
// server names, when it is neither this one nor theirs: one of a third
// server's, a tab of a channel kept here. That server knows them as this
// one's, as it knows the channel's people.
func (w *web) relayed(ctx context.Context, me caller, call *slackapi.Call, method string) (slackapi.Result, bool, error) {
	id, server := aboutWhich(ctx, me.data, method, call)
	if server == "" || server == me.remote || cmpOr(arg(call, "channel_id"), arg(call, "channel")) != "" {
		return nil, false, nil
	}
	known, err := me.data.RemoteServerByID(ctx, server)
	if err != nil || !known.Connected() {
		return nil, true, slackapi.Refuse("canvas_not_found")
	}
	out, err := w.leaving(ctx, me, known, method, call)
	if err == nil && method == filesCommentsAddMethod {
		out.call, err = w.filesOnTheWay(ctx, me, known, call, map[string]any{"file": id})
	} else if err == nil && method == filesCommentsEditMethod {
		out.call, err = w.editedOnTheWay(ctx, me, known, call)
	}
	if err != nil {
		return nil, true, err
	}
	answer, err := w.askKeeper(ctx, me, out, nil)
	if err == nil && method == canvasesConnectMethod {
		answer, err = w.canvases.passThrough(me, known, answer, false)
	}
	if err != nil {
		return nil, true, err
	}
	return slackapi.Result(answer), true, nil
}

// tellServers tells the servers a canvas or a list kept here is a tab on of
// a change to it, with its title now.
func (w *web) tellServers(ctx context.Context, data *store.Store, id string, event realtime.Event) {
	if servers, err := data.TabServers(ctx, id); err == nil {
		w.toServers(ctx, data, servers, id, event, "")
	}
}

// toServers sends a change to a canvas or a list to some servers but one: its
// title to those one of whose channels has it (store.TabServers), and, of one
// kept here, which of the channels each keeps has it now.
func (w *web) toServers(ctx context.Context, data *store.Store, servers map[string]bool, id string, event realtime.Event, except string) {
	if w.federation == nil || len(servers) == 0 {
		return
	}
	file, err := data.FileByID(ctx, id)
	for server, named := range servers {
		if server == except {
			continue
		}
		told := map[string]any{"op": "file.event", "file": id, "event": event, "title": ""}
		if err == nil && named {
			told["title"] = file.Title
		}
		if err == nil && fileKeeper(file) == "" {
			if given, err := data.GivenThere(ctx, id, server); err == nil {
				told["given"] = given
			}
		}
		w.outbox.put(serverTarget+server, told)
		w.federation.send(server)
	}
}

// keptThereChanged is a change its keeper told of a canvas or a list here:
// one kept as its tab is told its title, or that it went, and which of the
// channels here have it (given, nil where its keeper is from before and doesn't
// say); the channels it is a tab of are told their tabs anew, and the servers
// they are shared with hear of it from here.
func (w *web) keptThereChanged(ctx context.Context, data *store.Store, keeper, id, title string, given []string, event realtime.Event) {
	kind, _ := event["type"].(string)
	changed, channels := false, []string{}
	if err := data.Write(ctx, func(writer *store.Writer) (err error) {
		if changed, err = writer.TellElsewhere(id, hostFilePrefix+keeper+"/"+id, title, kind == "file_deleted", w.now()); err != nil || given == nil {
			return err
		}
		channels, err = writer.ShutTabs(id, given)
		return err
	}); err == nil {
		if changed {
			channels, _ = data.TabbedIn(ctx, id)
		}
		for _, channel := range channels {
			w.tabsChanged(ctx, data, channel)
		}
	}
	if servers, err := data.TabServers(ctx, id); err == nil {
		w.toServers(ctx, data, servers, id, event, keeper)
	}
}
