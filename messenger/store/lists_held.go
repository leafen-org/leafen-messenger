package store

import (
	"context"
	"encoding/json"
	"slices"
)

// What a hold covers of a list stays for the export of a case, out of
// everyone's sight: the versions its history would let go of (thinVersions),
// and the items deleted from it, whatever takes those away — the day they can
// be put back in being over, the account of whoever deleted them gone, the list
// itself deleted.

// heldLists are the lists a hold in force covers, among those a query names.
func heldLists(among string) string {
	return `(SELECT f.pk FROM files AS f WHERE f.pk IN (` + among + `) AND ` + heldFile + `)`
}

// asideMark stands in the ID of a deleted item put aside: no item's ID has it.
// What puts items back reads those not put aside alone (notAside), whatever ID
// it is told.
const (
	asideMark = `~`
	notAside  = `instr(id, '` + asideMark + `') = 0`
)

// letGoneGo lets go of items deleted from lists, those a condition is true of,
// and puts aside those of a list a hold covers.
func (w *Writer) letGoneGo(which string, args ...any) error {
	held, twice := heldLists(`SELECT list FROM list_items_gone WHERE `+which), append(slices.Clone(args), args...)
	if _, err := w.exec(`UPDATE list_items_gone SET id = id || '`+asideMark+`' || rowid WHERE `+notAside+` AND `+which+` AND list IN `+held,
		twice...); err != nil {
		return err
	}
	_, err := w.exec(`DELETE FROM list_items_gone WHERE `+which+` AND list NOT IN `+held, twice...)
	return err
}

// dropped runs a delete and says how many rows went.
func (w *Writer) dropped(query string, args ...any) (int64, error) {
	result, err := w.exec(query, args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// GoneItem is an item deleted from a list as it is kept, with its people by
// their IDs: who deleted it (0 for nobody known) and when, and each change that
// was made to its cells.
type GoneItem struct {
	ListItem
	Created, Updated string
	Changes          []ItemSet
	DeletedBy        int64
	DeletedAt        int64
}

// ItemSet is one change to an item's cells: who made it, by their ID, when,
// and what it set (a null for a cell emptied).
type ItemSet struct {
	User  string
	At    int64
	Cells map[string]json.RawMessage
}

// ItemsGone are the items deleted from a list as far as they are kept, those
// that stood in them too, the first deleted first.
func (store *Store) ItemsGone(ctx context.Context, list int64) ([]GoneItem, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT parent, rows, ifnull(deleted_by, 0), deleted_at FROM list_items_gone WHERE list = ? ORDER BY deleted_at, rowid`, list)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	gone := []GoneItem{}
	for rows.Next() {
		var parent, text string
		var by, at int64
		if err := rows.Scan(&parent, &text, &by, &at); err != nil {
			return nil, err
		}
		kept := []goneItem{}
		if err := json.Unmarshal([]byte(text), &kept); err != nil {
			return nil, err
		}
		for place, one := range kept {
			// The first is the one deleted, the rest stood in it.
			above := parent
			if place > 0 {
				above = kept[0].ID
			}
			item := GoneItem{ListItem: ListItem{ID: one.ID, List: list, ParentID: above, Position: one.Position, Cells: one.Cells, CreatedAt: one.CreatedAt, UpdatedAt: one.UpdatedAt,
				Archived: one.ArchivedAt != 0, Done: one.Done != 0}, Created: one.CreatedBy, Updated: one.UpdatedBy, DeletedBy: by, DeletedAt: at}
			for _, change := range one.Changes {
				item.Changes = append(item.Changes, ItemSet(change))
			}
			gone = append(gone, item)
		}
	}
	return gone, rows.Err()
}

// ItemsSet is every change made to the cells of a list's items, by the item's
// ID, the first first.
func (store *Store) ItemsSet(ctx context.Context, list int64) (map[string][]ItemSet, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT i.id, ifnull(u.id, ''), c.at, c.cells FROM list_items AS i JOIN list_item_changes AS c ON c.item = i.pk
		LEFT JOIN users AS u ON u.pk = c.user WHERE i.list = ? ORDER BY c.item, c.pk`, list)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	set := map[string][]ItemSet{}
	for rows.Next() {
		var id, cells string
		one := ItemSet{}
		if err := rows.Scan(&id, &one.User, &one.At, &cells); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(cells), &one.Cells); err != nil {
			return nil, err
		}
		set[id] = append(set[id], one)
	}
	return set, rows.Err()
}

// ListStep is one of the versions kept of a list, those out of its history
// among them: how it was, who edited it and when, its items as far as they
// may be others than in the step before — all of them in a Whole one — and,
// beside those not in a Whole one, the ones it had no more (Gone, by their IDs).
type ListStep struct {
	ListState
	Whole  bool
	Gone   []string
	By, At int64
}

// ListSteps goes through the versions kept of a list, the first first.
func (store *Store) ListSteps(ctx context.Context, file int64, each func(ListStep) error) error {
	rows, err := store.db.QueryContext(ctx, `SELECT state, ifnull(edited_by, 0), edited_at FROM list_versions WHERE list = ? ORDER BY version`, file)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		step, kept, part := ListStep{}, []byte{}, listPart{}
		if err := rows.Scan(&kept, &step.By, &step.At); err != nil {
			return err
		}
		if step.Whole = len(kept) < 9 || kept[0] != partMark; !step.Whole {
			kept = kept[9:]
		}
		if err := unzipped(kept, &part); err != nil {
			return err
		}
		step.ListState, step.Gone = part.ListState, part.Gone
		if err := each(step); err != nil {
			return err
		}
	}
	return rows.Err()
}
