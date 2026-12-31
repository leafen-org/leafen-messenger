package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// An item deleted from a list is out of it at once, its subtasks with it, and
// kept beside it for a day (GoneItemsKept) for whoever deleted it to put back:
// its cells and place, what each person asked to hear of it, and the changes
// made to it. Its comments stay with the list, under its ID. Nothing else reads
// what is kept here — not a view, a search or a list's own export; a version of
// the list put back by whoever deleted it takes from it what a version has none
// of —, and it goes with its list, or with the account of whoever deleted it.
// While a hold covers the list it stays past all of that, for the export of a
// case alone (lists_held.go).
const stepListItemsGone = `
CREATE TABLE list_items_gone (
	id TEXT PRIMARY KEY,
	list INTEGER NOT NULL REFERENCES lists(file) ON DELETE CASCADE,
	parent TEXT NOT NULL,
	after TEXT NOT NULL,
	rows TEXT NOT NULL,
	deleted_by INTEGER REFERENCES users(pk),
	deleted_at INTEGER NOT NULL
) STRICT;
CREATE INDEX list_items_gone_list ON list_items_gone(list);
CREATE INDEX list_items_gone_at ON list_items_gone(deleted_at);
CREATE INDEX list_items_gone_by ON list_items_gone(deleted_by);
`

// GoneItemsKept is how long a deleted item can be put back.
const GoneItemsKept = 24 * time.Hour

// goneItem is a deleted item, or a subtask of one, as it is kept: its people
// by their IDs.
type goneItem struct {
	ID         string                     `json:"id"`
	Position   int64                      `json:"position"`
	Cells      map[string]json.RawMessage `json:"cells"`
	CreatedBy  string                     `json:"created_by"`
	CreatedAt  int64                      `json:"created_at"`
	UpdatedBy  string                     `json:"updated_by"`
	UpdatedAt  int64                      `json:"updated_at"`
	Done       int                        `json:"done"`
	ArchivedAt int64                      `json:"archived_at"`
	Follows    [][2]string                `json:"follows"`
	Changes    []struct {
		User  string                     `json:"user"`
		At    int64                      `json:"at"`
		Cells map[string]json.RawMessage `json:"cells"`
	} `json:"changes"`
}

// DeleteListItem takes an item and its subtasks out of a list, keeping them for
// whoever deletes them (by) to put back.
func (w *Writer) DeleteListItem(item, by int64, at time.Time) error {
	// It may have been deleted before, and come back with a version of the list.
	if err := w.letGoneGo(`id = (SELECT i.id FROM list_items AS i WHERE i.pk = ?)`, item); err != nil {
		return err
	}
	if _, err := w.exec(`INSERT INTO list_items_gone (id, list, parent, after, rows, deleted_by, deleted_at)
		SELECT i.id, i.list, ifnull((SELECT id FROM list_items WHERE pk = i.parent), ''),
			ifnull((SELECT id FROM list_items WHERE list = i.list AND position < i.position ORDER BY position DESC LIMIT 1), ''),
			(SELECT json_group_array(json_object('id', r.id, 'position', r.position, 'cells', json(r.cells), 'created_by', ifnull((SELECT id FROM users WHERE pk = r.created_by), ''), 'created_at', r.created_at,
				'updated_by', ifnull((SELECT id FROM users WHERE pk = r.updated_by), ''), 'updated_at', r.updated_at, 'done', r.done, 'archived_at', ifnull(r.archived_at, 0),
				'follows', json((SELECT json_group_array(json_array(u.id, f.level)) FROM list_item_follows AS f JOIN users AS u ON u.pk = f.user WHERE f.item = r.pk)),
				'changes', json((SELECT json_group_array(json_object('user', ifnull((SELECT id FROM users WHERE pk = c.user), ''), 'at', c.at, 'cells', json(c.cells)))
					FROM (SELECT user, at, cells FROM list_item_changes WHERE item = r.pk ORDER BY pk) AS c))))
				FROM (SELECT * FROM list_items WHERE pk = i.pk OR parent = i.pk ORDER BY parent IS NOT NULL, position) AS r),
			nullif(?2, 0), ?3
		FROM list_items AS i WHERE i.pk = ?1`, item, by, at.Unix()); err != nil {
		return err
	}
	_, err := w.exec(`DELETE FROM list_items WHERE pk = ?`, item)
	return err
}

// PutBackListItem puts an item someone deleted back in its list, with its
// subtasks, where it was. Cells of fields the list has no more are left out (keeps). It
// answers them as they stand; none where the item is there again already, and
// ErrNotFound for one another person deleted, or that is kept no longer.
func (w *Writer) PutBackListItem(list, by int64, id string, keeps func(column string) bool, now time.Time) ([]ListItem, error) {
	var parent, after, rows string
	err := w.row(`SELECT parent, after, rows FROM list_items_gone WHERE id = ? AND list = ? AND deleted_by = ? AND deleted_at > ? AND `+notAside,
		id, list, by, now.Add(-GoneItemsKept).Unix()).Scan(&parent, &after, &rows)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	if _, err := w.ItemOf(list, id); err == nil {
		return nil, w.letGoneGo(`id = ?`, id)
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	if _, err := w.exec(`DELETE FROM list_items_gone WHERE id = ?`, id); err != nil {
		return nil, err
	}
	kept := []goneItem{}
	if err := json.Unmarshal([]byte(rows), &kept); err != nil {
		return nil, err
	}
	above := ListItem{}
	if parent != "" {
		// A subtask whose item went after it comes back once that is back.
		if above, err = w.ItemOf(list, parent); err != nil {
			return nil, err
		}
	}
	back := []ListItem{}
	for at, one := range kept {
		item := ListItem{ID: one.ID, List: list, Parent: above.PK, ParentID: above.ID, Cells: map[string]json.RawMessage{},
			CreatedAt: one.CreatedAt, UpdatedAt: one.UpdatedAt, Done: one.Done != 0, Archived: one.ArchivedAt != 0}
		for column, value := range one.Cells {
			if keeps(column) {
				item.Cells[column] = value
			}
		}
		if at > 0 {
			// Its subtasks, in their own order.
			item.Parent, item.ParentID, after = back[0].PK, back[0].ID, back[at-1].ID
		}
		if item.Position, err = w.placeBack(list, after, one.Position, at > 0); err != nil {
			return nil, err
		}
		if item, err = w.putBackRow(item, one); err != nil {
			return nil, err
		}
		back = append(back, item)
	}
	return back, nil
}

// goneBy are the items a person deleted from a list that they can still put
// back, those that stood in them too, by their IDs.
func (w *Writer) goneBy(list, by int64, now time.Time) (map[string]goneItem, error) {
	rows, err := w.tx.QueryContext(w.ctx, `SELECT rows FROM list_items_gone WHERE list = ? AND deleted_by = ? AND deleted_at > ? AND `+notAside+` ORDER BY deleted_at`,
		list, by, now.Add(-GoneItemsKept).Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	gone := map[string]goneItem{}
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return nil, err
		}
		kept := []goneItem{}
		if err := json.Unmarshal([]byte(text), &kept); err != nil {
			return nil, err
		}
		for _, one := range kept {
			gone[one.ID] = one
		}
	}
	return gone, rows.Err()
}

// placeBack is where a deleted item goes back: its own place, where nothing is
// there now and what stood before it does still (or, loose, whatever does) —
// the list's places may have been put apart anew —; else right after that one,
// or, that one gone too, after the last there is before its place.
func (w *Writer) placeBack(list int64, after string, place int64, loose bool) (int64, error) {
	var at, before int64
	var id string
	err := w.row(`SELECT pk, id, position FROM list_items WHERE list = ? AND position <= ? ORDER BY position DESC LIMIT 1`, list, place).Scan(&before, &id, &at)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if at != place && (loose || id == after) {
		return place, nil
	}
	if stood, err := w.ItemOf(list, after); err == nil {
		return w.PlaceAfter(list, stood.PK)
	} else if !errors.Is(err, ErrNotFound) {
		return 0, err
	}
	if after == "" || before == 0 {
		return w.PlaceAfter(list, -1)
	}
	return w.PlaceAfter(list, before)
}

func (w *Writer) putBackRow(item ListItem, kept goneItem) (ListItem, error) {
	item, err := w.AddListItem(item)
	if err != nil {
		return item, err
	}
	if _, err := w.exec(`UPDATE list_items SET created_by = (SELECT pk FROM users WHERE id = ?), updated_by = (SELECT pk FROM users WHERE id = ?), archived_at = nullif(?, 0) WHERE pk = ?`,
		kept.CreatedBy, kept.UpdatedBy, kept.ArchivedAt, item.PK); err != nil {
		return item, err
	}
	for _, follow := range kept.Follows {
		if _, err := w.exec(`INSERT INTO list_item_follows (item, user, level) SELECT ?, pk, ? FROM users WHERE id = ? ON CONFLICT DO NOTHING`, item.PK, follow[1], follow[0]); err != nil {
			return item, err
		}
	}
	for _, change := range kept.Changes {
		cells, err := json.Marshal(cellsOf(change.Cells))
		if err != nil {
			return item, err
		}
		if _, err := w.exec(`INSERT INTO list_item_changes (item, user, at, cells) VALUES (?, (SELECT pk FROM users WHERE id = ?), ?, ?)`, item.PK, change.User, change.At, string(cells)); err != nil {
			return item, err
		}
	}
	return w.ItemOf(item.List, item.ID)
}

// ForgetGoneItems lets go of items deleted before a time, at most most of them:
// what a hold covers stays.
func (w *Writer) ForgetGoneItems(before time.Time, most int) (int, error) {
	went, err := w.dropped(`DELETE FROM list_items_gone WHERE id IN (SELECT id FROM list_items_gone WHERE deleted_at < ?1
		AND list NOT IN `+heldLists(`SELECT list FROM list_items_gone WHERE deleted_at < ?1`)+` LIMIT ?2)`, before.Unix(), most)
	return int(went), err
}
