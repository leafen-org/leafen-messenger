package messenger

import (
	"context"
	"errors"
	"slices"
	"unicode/utf8"

	"leafen.org/leafen/leafen-messenger/messenger/ids"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A conversation's tabs: what its people keep at its top beside its
// messages — its canvases (and its lists), each a file. The Web API has no
// methods to add, rename, order or take them off; these ones' names are ours,
// what they answer is the Web API's properties.tabs.
func (w *web) registerTabs(api *slackapi.API) {
	api.Handle(conversationsTabsListMethod, reading(w.tabsList))
	api.Handle(conversationsTabsAddMethod, changing(w.tabsAdd))
	api.Handle(conversationsTabsRemoveMethod, changing(w.tabsRemove))
	api.Handle(conversationsTabsRenameMethod, changing(w.tabsRename))
	api.Handle(conversationsTabsReorderMethod, changing(w.tabsReorder))
	api.Handle(conversationsTabsSetPostUpdatesMethod, changing(w.tabsPostUpdates))
	api.Handle(conversationsTabsSetHiddenMethod, changing(w.tabsSetHidden))
}

// mostTabs is how many tabs a conversation keeps.
const mostTabs = 50

// roomAtTop refuses one more tab to a conversation that keeps as many as one may.
func roomAtTop(ctx context.Context, me caller, channel store.Channel) error {
	tabs, err := me.data.Tabs(ctx, channel.PK)
	if err == nil && len(tabs) >= mostTabs {
		err = slackapi.Refuse("too_many_tabs")
	}
	return err
}

// tabID makes a tab's ID, Ct and letters.
func tabID() (string, error) { return ids.Named("Ct", 12) }

// topChange is a change to what stands at a conversation's top.
type topChange int

const (
	// tabRow is one to the row of tabs itself: a tab added — a canvas, a list
	// or a folder made there among them —, taken off, moved, shown or hidden,
	// called something else or told what it says of itself.
	tabRow topChange = iota
	// tabInside is one to a folder: its links and files, its name, its going.
	// It stays everyone's there whatever the channel's rule says of the row, but
	// for who may not post there (topsHere).
	tabInside
)

// tabChannel is a conversation whose top the caller may change so, by its rules
// of who posts there and who changes its tabs. Every method that adds, changes
// or takes away a tab, a folder, or a link or a file in one asks here, and
// nowhere else.
func (w *web) tabChannel(ctx context.Context, me caller, id string, what topChange) (store.Channel, error) {
	channel, err := w.topChannel(ctx, me, id)
	if err != nil {
		return channel, err
	}
	if what == tabInside {
		may, err := w.topsHere(ctx, me, channel)
		if err == nil && !may {
			err = slackapi.Refuse("restricted_action")
		}
		return channel, err
	}
	return channel, w.refuseAct(ctx, me, channel, changesTabs)
}

// topChannel is a conversation whose top may change at all: one the caller is
// in and that still goes on.
func (w *web) topChannel(ctx context.Context, me caller, id string) (store.Channel, error) {
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
	switch {
	case errors.Is(err, store.ErrNotFound), err == nil && !readable(me, channel):
		return channel, slackapi.Refuse("channel_not_found")
	case err != nil:
		return channel, err
	case !channel.IsMember:
		return channel, slackapi.Refuse("not_in_channel")
	case channel.Archived:
		return channel, slackapi.Refuse("is_archived")
	}
	if !me.unjudged() {
		if err := w.readAlone(ctx, me, channel); err != nil {
			return channel, err
		}
	}
	return channel, w.unpartedIn(ctx, me, channel, "")
}

// tabObjects are tabs as they are told: a folder's and a link's only to a
// screen that asks for them, as one that doesn't know them would take it for a
// canvas.
func tabObjects(tabs []store.Tab, folders, links bool) []conversationTabWire {
	objects := []conversationTabWire{}
	for _, tab := range tabs {
		if link := tab.Link(); link != "" {
			if links {
				objects = append(objects, conversationTabWire{ID: tab.ID, Type: "link", Label: tab.Label, Data: &conversationTabDataWire{Link: link, Icon: tab.Icon}})
			}
			continue
		}
		if tab.Kind == store.FolderTab {
			if folders {
				objects = append(objects, conversationTabWire{ID: tab.ID, Type: "folder", Data: &conversationTabDataWire{FolderID: tab.Target, Title: tab.Title}})
			}
			continue
		}
		if slices.Contains(store.BuiltInTabs, tab.Kind) {
			// A built-in tab says only where it stands and whether it was
			// shown or hidden on purpose.
			objects = append(objects, conversationTabWire{ID: tab.ID, Type: tab.Kind, IsHidden: tab.Hidden})
			continue
		}
		kind := tab.Kind
		if kind == fileTab {
			kind = "file"
		}
		empty, posts := tab.Empty, !tab.Quiet
		object := conversationTabWire{ID: tab.ID, Type: kind, Label: tab.Label,
			Data: &conversationTabDataWire{FileID: tab.Target, Title: tab.Title, IsEmpty: &empty}}
		if tab.Kind == "canvas" {
			object.PostUpdates = &posts
		}
		objects = append(objects, object)
	}
	return objects
}

func (w *web) tabsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	all, err := me.data.Tabs(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	tabs, err := tabsSeen(ctx, me, all)
	if err != nil {
		return nil, err
	}
	own, empty, err := me.data.ChannelCanvas(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	has, err := me.data.HasFiles(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	ordered, err := me.data.TabsOrdered(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	answer := tabsListAnswer{Tabs: tabObjects(tabs, flag(call, "folders"), flag(call, "links")), HasFiles: has, IsOrdered: ordered, IsFull: len(all) >= mostTabs}
	if own != "" {
		answer.Canvas = &conversationOwnCanvasWire{FileID: own, IsEmpty: empty}
	}
	w.iconsLater(ctx, me, channel)
	return slackapi.Answer(answer), nil
}

// tabsAdd puts a link (addLinkTab), a file (addFileTab), or a canvas or a list the caller may open at a conversation's top; its
// people who couldn't open it then may, when the caller may give it to them
// (givesAtTop), as access_level asks. What they may do with one they had stays.
func (w *web) tabsAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.tabChannel(ctx, me, arg(call, "channel"), tabRow)
	if err != nil {
		return nil, err
	}
	if arg(call, "link") != "" {
		return w.addLinkTab(ctx, me, channel, call)
	}
	if plain, err := me.data.FileByID(ctx, arg(call, "file_id")); err == nil && !plain.Given() {
		return w.addFileTab(ctx, me, channel, plain)
	}
	file, access, err := w.givenByID(ctx, me, arg(call, "file_id"))
	// One another server keeps is put here by that server's people alone:
	// the others who may open it can't share it on.
	keeper := fileKeeper(file)
	if err == nil && keeper != "" && keeper != me.remote {
		err = store.ErrNotFound
	}
	if err == nil && channel.ExtShared {
		kind := map[bool]string{true: "lists", false: "canvases"}[file.Filetype == store.ListFiletype]
		if err := w.refuseAcrossIn(ctx, me, channel, kind); err != nil {
			return nil, err
		}
	}
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("file_not_found")
	} else if err != nil {
		return nil, err
	}
	kind := "canvas"
	if file.Filetype == store.ListFiletype {
		kind = "list"
	}
	if err := roomAtTop(ctx, me, channel); err != nil {
		return nil, err
	}
	gives, err := w.givesAtTop(ctx, me, file, access)
	if err != nil {
		return nil, err
	}
	id, err := tabID()
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		// Who opens one another server keeps is that server's to say.
		if id, err = addTab(writer, me, store.Tab{ID: id, Kind: kind, Target: file.ID}, file.Title, channel, w.now()); err == nil && keeper != "" {
			return writer.ShutTab(channel.PK, file.ID, flag(call, shutArg))
		}
		if err != nil || !gives {
			return err
		}
		return giveAtTop(writer, me, file, tabGrant(call, channel.PK), w.now())
	}); err != nil {
		return nil, err
	}
	if kind == "canvas" && keeper == "" {
		w.canvases.noteCanvasNow(ctx, me.data, file)
	}
	w.announceTabs(ctx, me, channel)
	w.announceGiven(ctx, me, file)
	if gives {
		w.tabsAnew(ctx, me.data, file.ID, channel.ID)
	}
	return slackapi.Answer(tabsAddAnswer{Tab: conversationTabAddedWire{ID: id}}), nil
}

// changeTabs changes the tabs of the conversation a call names.
func (w *web) changeTabs(ctx context.Context, call *slackapi.Call, what topChange, change func(*store.Writer, caller, store.Channel) error) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.tabChannel(ctx, me, arg(call, "channel"), what)
	if err != nil {
		return nil, err
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error { return change(writer, me, channel) })
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("tab_not_found")
	} else if err != nil {
		return nil, err
	}
	w.announceTabs(ctx, me, channel)
	return slackapi.Result{}, nil
}

// tabsRemove takes a tab off, and with a folder's what its lines gave
// (takenDown); what a canvas's or a list's gave stays until it is taken back.
func (w *web) tabsRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	var me caller
	var channel store.Channel
	var gone []string
	answer, err := w.changeTabs(ctx, call, tabRow, func(writer *store.Writer, who caller, where store.Channel) (err error) {
		me, channel = who, where
		gone, err = removeTab(writer, me, channel, arg(call, "tab_id"), w.now())
		return err
	})
	if err != nil || len(gone) == 0 {
		return answer, err
	}
	return answer, w.takenDown(ctx, me, channel, gone)
}

func (w *web) tabsRename(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	label := arg(call, "label")
	if utf8.RuneCountInString(label) > 80 {
		return nil, slackapi.Refuse("name_too_long")
	}
	return w.changeTabs(ctx, call, tabRow, func(writer *store.Writer, _ caller, channel store.Channel) error {
		return writer.RenameTab(channel.PK, arg(call, "tab_id"), label)
	})
}

// tabsPostUpdates says whether a canvas tab tells its conversation of the
// canvas's updates (a choice in the tab's menu), for everyone there.
func (w *web) tabsPostUpdates(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.changeTabs(ctx, call, tabRow, func(writer *store.Writer, _ caller, channel store.Channel) error {
		return writer.SetTabUpdates(channel.PK, arg(call, "tab_id"), flag(call, "post_updates"))
	})
}

// tabsReorder orders a conversation's tabs; a built-in one not yet kept
// may be named by its kind (pins, files, workflows). Those the caller isn't
// told of stay after what they stand after (withUnseen).
func (w *web) tabsReorder(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	ids, err := names(call, "tab_ids")
	if err != nil {
		return nil, err
	}
	made, err := builtInIDs()
	if err != nil {
		return nil, err
	}
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.tabChannel(ctx, me, arg(call, "channel"), tabRow)
	if err != nil {
		return nil, err
	}
	if ids, err = w.withUnseen(ctx, me, channel, ids); err != nil {
		return nil, err
	}
	return w.changeTabs(ctx, call, tabRow, func(writer *store.Writer, _ caller, channel store.Channel) error {
		for i, id := range ids {
			if slices.Contains(store.BuiltInTabs, id) {
				if ids[i], err = writer.BuiltInTab(channel.PK, id, made, w.now()); err != nil {
					return err
				}
			}
		}
		return writer.OrderTabs(channel.PK, ids)
	})
}

// builtInIDs are IDs for a conversation's built-in tabs, should they be kept now.
func builtInIDs() (map[string]string, error) {
	made := map[string]string{}
	for _, kind := range store.BuiltInTabs {
		id, err := tabID()
		if err != nil {
			return nil, err
		}
		made[kind] = id
	}
	return made, nil
}

// tabsSetHidden shows a conversation's built-in tab (its pins, files and
// links, workflows) whatever it holds, or hides it.
func (w *web) tabsSetHidden(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	kind := arg(call, "type")
	if !slices.Contains(store.BuiltInTabs, kind) {
		return nil, slackapi.Refuse("invalid_tab_type")
	}
	made, err := builtInIDs()
	if err != nil {
		return nil, err
	}
	return w.changeTabs(ctx, call, tabRow, func(writer *store.Writer, _ caller, channel store.Channel) error {
		return writer.ShowTab(channel.PK, kind, made, arg(call, "hidden") != "true", w.now())
	})
}
