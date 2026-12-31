package store

import (
	"context"
	"strings"
)

// stepLinkIcons keeps, with a link at a conversation's top — in one of its
// folders, or a tab of its own —, where the icon of the site it leads to is: ""
// for one that has none, NULL till its page was read, as of every link kept
// before.
const stepLinkIcons = `
ALTER TABLE bookmarks ADD COLUMN icon TEXT;
ALTER TABLE conversation_tabs ADD COLUMN icon TEXT;
`

// linkTab says a tab (t) is a link's: kept under the kind a file of the
// conversation's own is, by its address where that has the file's ID.
const linkTab = `(t.kind = 'custom' AND instr(t.target, ':') > 0)`

// Link is the address a link's tab leads to, "" for any other tab.
func (tab Tab) Link() string {
	if tab.Kind == "custom" && strings.Contains(tab.Target, ":") {
		return tab.Target
	}
	return ""
}

// LinksUnread are the addresses of the web pages kept at a conversation's top
// that nobody read the icon of yet, each once.
func (store *Store) LinksUnread(ctx context.Context, conversation int64) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT link FROM bookmarks WHERE conversation = ?1 AND type = 'link' AND icon IS NULL AND link LIKE 'http%'
		UNION SELECT t.target FROM conversation_tabs AS t WHERE t.conversation = ?1 AND t.icon IS NULL AND t.target LIKE 'http%' AND `+linkTab, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	links := []string{}
	for rows.Next() {
		var link string
		if err := rows.Scan(&link); err != nil {
			return nil, err
		}
		links = append(links, link)
	}
	return links, rows.Err()
}

// LeaveLinkIcon has nobody look for the icon of a link at a conversation's top
// that nobody has read yet: it is one that has none.
func (w *Writer) LeaveLinkIcon(conversation int64, link string) error {
	if _, err := w.exec(`UPDATE bookmarks SET icon = '' WHERE conversation = ?1 AND type = 'link' AND link = ?2 AND icon IS NULL`, conversation, link); err != nil {
		return err
	}
	_, err := w.exec(`UPDATE conversation_tabs AS t SET icon = '' WHERE t.conversation = ?1 AND t.target = ?2 AND t.icon IS NULL AND `+linkTab, conversation, link)
	return err
}

// KeepLinkIcon notes where the icon is of the site a link at a conversation's
// top leads to, wherever it stands there; "" is one that has none.
func (w *Writer) KeepLinkIcon(conversation int64, link, icon string) error {
	if _, err := w.exec(`UPDATE bookmarks SET icon = ?3 WHERE conversation = ?1 AND type = 'link' AND link = ?2`, conversation, link, icon); err != nil {
		return err
	}
	_, err := w.exec(`UPDATE conversation_tabs SET icon = ?3 WHERE conversation = ?1 AND kind = 'custom' AND target = ?2`, conversation, link, icon)
	return err
}
