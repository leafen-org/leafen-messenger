package messenger

import (
	"context"
	"errors"
	"slices"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Whom a conversation's tabs are told to. A canvas, a list or a file at its top
// is told of to whoever may open it, as one in a folder there is
// (fileInFolder): to anybody else it isn't there, nor what it is called. One
// another server keeps opens as that server says, which tells this one
// whether the channel has it (store.ShutTabs): one it hasn't is told to that
// server's people alone, with no title, and that server puts it on for those
// who may open it and leaves it out for the others (ownTabs).

// tabsFor are a conversation's tabs as the caller sees them, in their order.
func (w *web) tabsFor(ctx context.Context, me caller, channel store.Channel) ([]store.Tab, error) {
	tabs, err := me.data.Tabs(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	seen := []store.Tab{}
	for _, tab := range tabs {
		keeper, sees, err := seesTab(ctx, me, tab)
		if err != nil {
			return nil, err
		} else if !sees {
			continue
		}
		if keeper != "" && isShut(tab) {
			tab.Title = ""
		}
		seen = append(seen, tab)
	}
	return seen, nil
}

// isShut says whether a tab is one whose keeper, another server, said the
// conversation doesn't have it.
func isShut(tab store.Tab) bool { return tab.Hidden != nil && *tab.Hidden }

// seesTab says whether a tab is told to the caller, and which other server
// keeps what it is, "" for none.
func seesTab(ctx context.Context, me caller, tab store.Tab) (keeper string, sees bool, err error) {
	if tab.Kind == store.FolderTab || slices.Contains(store.BuiltInTabs, tab.Kind) {
		return "", true, nil
	}
	if keeper = fileKeeper(store.File{URL: tab.Address}); keeper != "" {
		return keeper, keeper == me.remote || !isShut(tab), nil
	}
	// The caller reads the conversation, and so what it has.
	if tab.Had {
		return "", true, nil
	}
	_, err = fileFor(ctx, me, me.user.PK, tab.Target)
	if isRefusal(err) {
		return "", false, nil
	}
	return "", err == nil, err
}

// ownTabs puts right, in what the server keeping a channel answers of its tabs,
// those of canvases and lists this server keeps: one the caller may open has
// its title from here, and one they may not is left out. A host that names one
// the channel doesn't have knows the name from before it was told whether it
// has: it is told now, and no more than once an hour, as one from before goes
// on naming it.
func (w *web) ownTabs(ctx context.Context, me caller, host, channel string, answer map[string]any) error {
	copied, err := me.data.CopyOf(ctx, host, channel)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	tabs, _ := answer["tabs"].([]any)
	told := []any{}
	for _, one := range tabs {
		tab, _ := one.(map[string]any)
		detail, _ := tab["data"].(map[string]any)
		id := mcpArg(detail, "file_id")
		file, err := me.data.FileByID(ctx, id)
		if id == "" || errors.Is(err, store.ErrNotFound) || err == nil && fileKeeper(file) != "" {
			told = append(told, one)
			continue
		} else if err != nil {
			return err
		}
		if mcpArg(detail, "title") != "" && copied != 0 {
			if open, err := me.data.OpenTo(ctx, file.PK, copied); err != nil {
				return err
			} else if !open && w.saysShut(host, id) {
				w.toServers(ctx, me.data, map[string]bool{host: false}, id, fileEvent(w.fileSaid(fileChangeEvent, id)), "")
			}
		}
		file, err = fileFor(ctx, me, me.user.PK, id)
		if isRefusal(err) {
			continue
		} else if err != nil {
			return err
		}
		detail["title"] = file.Title
		told = append(told, one)
	}
	if tabs != nil {
		answer["tabs"] = told
	}
	return nil
}

// saysShut says whether it is time to tell a server that a channel of its
// doesn't have a canvas or a list, which it names still.
func (w *web) saysShut(host, file string) bool {
	last, _ := w.shutSaid.Load(host + " " + file)
	if at, said := last.(time.Time); said && w.now().Sub(at) < time.Hour {
		return false
	}
	w.shutSaid.Store(host+" "+file, w.now())
	return true
}

// withUnseen are the IDs a caller puts a conversation's tabs in the order of,
// with those tabs they aren't told of, which they can't name: each after the
// tab it stands after now, so that who sees them finds them there still.
func (w *web) withUnseen(ctx context.Context, me caller, channel store.Channel, ids []string) ([]string, error) {
	tabs, err := me.data.Tabs(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	for at, tab := range tabs {
		if slices.Contains(ids, tab.ID) {
			continue
		}
		keeper, sees, err := seesTab(ctx, me, tab)
		if err != nil {
			return nil, err
		}
		// One of the caller's own server's may be left out there.
		if sees && (keeper == "" || keeper != me.remote) {
			continue
		}
		after := 0
		if at > 0 {
			before := tabs[at-1]
			after = slices.IndexFunc(ids, func(id string) bool {
				return id == before.ID || id == before.Kind && slices.Contains(store.BuiltInTabs, id)
			}) + 1
			// After one that isn't named, it stays there with it.
			if after == 0 {
				continue
			}
		}
		ids = slices.Insert(slices.Clone(ids), after, tab.ID)
	}
	return ids, nil
}

// tabsChangedEvent is the live line's word that a conversation's tabs
// changed. It names none: who sees which differs, and each screen asks for its
// reader's.
func tabsChangedEvent(channel string, known []conversationTabWire) realtime.Event {
	return realtime.Event(slackapi.Fields(conversationTabsChangedEventWire{Type: conversationTabsChangedEvent, Channel: channel, Tabs: known}))
}

// announceTabs tells a conversation's people that its tabs changed.
func (w *web) announceTabs(ctx context.Context, me caller, channel store.Channel) {
	w.tellTabs(ctx, me.data, channel.PK, channel.ID)
}

// tabsChanged tells a conversation's people, by its ID, that its tabs
// changed.
func (w *web) tabsChanged(ctx context.Context, data *store.Store, id string) {
	if pk, err := data.ConversationPK(ctx, id); err == nil {
		w.tellTabs(ctx, data, pk, id)
	}
}

func (w *web) tellTabs(ctx context.Context, data *store.Store, pk int64, id string) {
	if accounts, err := data.MemberAccounts(ctx, pk); err == nil {
		w.live.Send(accounts, tabsChangedEvent(id, knownThere(ctx, data, pk)))
	}
}

// knownThere are the canvases and lists of a channel's tabs that the servers it
// is shared with come to know as this one's (noteCanvases), so that their
// people open them by their IDs: those the channel has, with no names. A channel shared with none has nobody to know them.
func knownThere(ctx context.Context, data *store.Store, channel int64) []conversationTabWire {
	if servers, err := data.SharedServers(ctx, channel); err != nil || len(servers) == 0 {
		return nil
	}
	tabs, err := data.Tabs(ctx, channel)
	if err != nil {
		return nil
	}
	known := []conversationTabWire{}
	for _, tab := range tabs {
		if tab.Kind != "canvas" && tab.Kind != "list" || isShut(tab) {
			continue
		}
		if !tab.Had && fileKeeper(store.File{URL: tab.Address}) == "" {
			continue
		}
		known = append(known, conversationTabWire{ID: tab.ID, Type: tab.Kind, Data: &conversationTabDataWire{FileID: tab.Target}})
	}
	return known
}

// tabReach is whom a canvas or a list reaches: the accounts of its people, and
// the servers it is a tab on.
type tabReach struct {
	accounts []string
	servers  map[string]bool
}

func reachOf(ctx context.Context, data *store.Store, file store.File) tabReach {
	accounts, err := data.FileAccounts(ctx, file.PK)
	if err != nil {
		accounts = nil
	}
	servers, err := data.TabServers(ctx, file.ID)
	if err != nil {
		servers = nil
	}
	return tabReach{accounts, servers}
}

// tellOpened has the tabs of a canvas or a list come and go as who may open it
// changed, from what it reached before: the conversations here it is a tab of
// are read again, and so are, by whom it reached or reaches, the copies here of
// other servers' channels, whose tabs are kept there; and a server none of
// whose channels has it any more is told so.
func (w *web) tellOpened(ctx context.Context, data *store.Store, file store.File, was tabReach) {
	w.tabsAnew(ctx, data, file.ID, "")
	now := reachOf(ctx, data, file)
	if copies, err := data.CopiesOf(ctx, slices.Compact(slices.Sorted(slices.Values(slices.Concat(was.accounts, now.accounts))))); err == nil {
		for channel, accounts := range copies {
			w.live.Send(accounts, tabsChangedEvent(channel, nil))
		}
	}
	gone := map[string]bool{}
	for server := range was.servers {
		if _, still := now.servers[server]; !still {
			gone[server] = false
		}
	}
	w.toServers(ctx, data, gone, file.ID, fileEvent(w.fileSaid(fileChangeEvent, file.ID)), "")
}

// tabsAnew has the conversations here a canvas or a list is a tab of read
// their tabs again, but one.
func (w *web) tabsAnew(ctx context.Context, data *store.Store, file, but string) {
	channels, err := data.TabbedIn(ctx, file)
	if err != nil {
		return
	}
	for _, channel := range channels {
		if channel != but {
			w.tabsChanged(ctx, data, channel)
		}
	}
}
