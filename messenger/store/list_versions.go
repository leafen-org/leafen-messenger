package store

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"time"
)

// ListState is a list as one of its versions keeps it.
type ListState struct {
	Title string
	List  List
	Items []ListItem
}

// A list's history has a version for each minute of the clock it was edited in,
// and for each person who did: it holds how the list stood once that person's
// edits in that minute were in. What others edited before is kept before an edit
// goes in (WriteList), so no version holds two people's; the newest is kept a
// while after its last edit (SettleList), for one that nothing comes after.
//
// The history keeps a list whole once in a while and, after that, what is not
// as it was then (listPart): a line changed in a list of thousands adds that
// line. A whole one begins as gzip does; a part with partMark, then the number
// of the whole one it goes by.
const partMark = 'p'

type listPart struct {
	ListState
	// Gone are the items of the whole one that this has no more, by their IDs.
	Gone []string
}

// mostListVersions is how many versions a list keeps: a day and a half of one
// person's editing without a pause, less of several people's at once.
const mostListVersions = 2000

// WriteList is a write of one person's (by) to a list, before which what
// someone else, or they in another minute, left in it is kept as a version.
func (store *Store) WriteList(ctx context.Context, file File, by int64, at time.Time, write func(*Writer) error) error {
	return store.Write(ctx, func(w *Writer) error {
		list, err := w.ListOf(file.PK)
		if errors.Is(err, ErrNotFound) {
			return write(w)
		} else if err != nil {
			return err
		}
		if list.EditedBy != by || list.EditedAt/60 != at.Unix()/60 {
			if _, err := w.settleList(file.PK, list); err != nil {
				return err
			}
		}
		return write(w)
	})
}

// SettleList keeps how a list stands as its newest version.
func (store *Store) SettleList(ctx context.Context, file File) error {
	return store.Write(ctx, func(w *Writer) error {
		list, err := w.ListOf(file.PK)
		if err != nil {
			return err
		}
		_, err = w.settleList(file.PK, list)
		return err
	})
}

func (w *Writer) settleList(file int64, list List) (int64, error) {
	state, err := w.standing(file, list)
	if err != nil {
		return 0, err
	}
	return w.keepVersion(file, state)
}

// standing is a list as it is in this write, those of its items put away last.
func (w *Writer) standing(file int64, list List) (ListState, error) {
	state := ListState{List: list}
	if err := w.row(`SELECT title FROM files WHERE pk = ?`, file).Scan(&state.Title); err != nil {
		return state, err
	}
	var err error
	state.Items, err = scanItems(w.tx.QueryContext(w.ctx, itemQuery+`WHERE i.list = ? ORDER BY i.archived_at IS NOT NULL, i.position`, file))
	return state, err
}

// keepVersion keeps how a list stands in the version of the minute it was last
// edited in, or in a new one where the newest is another minute's or another
// person's, or is one no edit goes into (KeepStanding); it answers which.
func (w *Writer) keepVersion(file int64, state ListState) (int64, error) {
	list := state.List
	var last, began, lastBy, lastAt int64
	err := w.row(`SELECT version, began_at, ifnull(edited_by, 0), edited_at FROM list_versions WHERE list = ? ORDER BY version DESC LIMIT 1`, file).
		Scan(&last, &began, &lastBy, &lastAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if last == 0 || began == 0 || lastAt/60 != list.EditedAt/60 || (lastBy != 0 && list.EditedBy != 0 && lastBy != list.EditedBy) {
		last, began = last+1, list.EditedAt
	}
	kept, err := w.packed(file, last, state)
	if err != nil {
		return 0, err
	}
	if _, err := w.exec(`INSERT INTO list_versions (list, version, state, title, edited_by, began_at, edited_at)
		VALUES (?, ?, ?, ?, nullif(?, 0), ?, ?)
		ON CONFLICT (list, version) DO UPDATE SET state = excluded.state, title = excluded.title, edited_by = excluded.edited_by, edited_at = excluded.edited_at`,
		file, last, kept, state.Title, list.EditedBy, began, list.EditedAt); err != nil {
		return 0, err
	}
	// Those too many go, but for the whole one the first kept goes by.
	if last > mostListVersions {
		_, err = w.exec(`DELETE FROM list_versions WHERE list = ?1 AND version < ifnull((SELECT version FROM list_versions
			WHERE list = ?1 AND version <= ?2 AND substr(state, 1, 1) != ?3 ORDER BY version DESC LIMIT 1), 0)`, file, last-mostListVersions+1, []byte{partMark})
	}
	return last, err
}

// packed is a state as a version keeps it: by what it differs in from the last
// one kept whole, or whole itself once those after that one take as much room
// as it does.
func (w *Writer) packed(file, version int64, state ListState) ([]byte, error) {
	var from, room, took int64
	var base []byte
	err := w.row(`SELECT version, state FROM list_versions WHERE list = ? AND version < ? AND substr(state, 1, 1) != ? ORDER BY version DESC LIMIT 1`,
		file, version, []byte{partMark}).Scan(&from, &base)
	if errors.Is(err, sql.ErrNoRows) {
		return zipped(state)
	} else if err != nil {
		return nil, err
	}
	if err := w.row(`SELECT ifnull(sum(length(state)), 0) FROM list_versions WHERE list = ? AND version > ? AND version < ?`, file, from, version).Scan(&took); err != nil {
		return nil, err
	}
	if room = int64(len(base)); took >= room {
		return zipped(state)
	}
	whole := ListState{}
	if err := unzipped(base, &whole); err != nil {
		return nil, err
	}
	part, err := partOf(whole, state)
	if err != nil {
		return nil, err
	}
	kept, err := zipped(part)
	if err != nil {
		return nil, err
	}
	if took+int64(len(kept)) >= room {
		return zipped(state)
	}
	return append(binary.BigEndian.AppendUint64([]byte{partMark}, uint64(from)), kept...), nil
}

// partOf is what of a state is not as a whole one before it had it.
func partOf(whole, state ListState) (listPart, error) {
	part := listPart{ListState: ListState{Title: state.Title, List: state.List}}
	was := map[string][]byte{}
	for _, item := range whole.Items {
		text, err := json.Marshal(item)
		if err != nil {
			return part, err
		}
		was[item.ID] = text
	}
	for _, item := range state.Items {
		text, err := json.Marshal(item)
		if err != nil {
			return part, err
		}
		if !bytes.Equal(was[item.ID], text) {
			part.Items = append(part.Items, item)
		}
		delete(was, item.ID)
	}
	part.Gone = slices.Sorted(maps.Keys(was))
	return part, nil
}

// over is the state a part was of, on the whole one it goes by.
func (part listPart) over(whole ListState) ListState {
	set := map[string]bool{}
	for _, id := range part.Gone {
		set[id] = true
	}
	for _, item := range part.Items {
		set[item.ID] = true
	}
	items := slices.DeleteFunc(whole.Items, func(item ListItem) bool { return set[item.ID] })
	items = append(items, part.Items...)
	slices.SortStableFunc(items, func(a, b ListItem) int {
		if a.Archived != b.Archived {
			if b.Archived {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Position, b.Position)
	})
	return ListState{Title: part.Title, List: part.List, Items: items}
}

func zipped(state any) ([]byte, error) {
	var kept bytes.Buffer
	writer := gzip.NewWriter(&kept)
	if err := errors.Join(json.NewEncoder(writer).Encode(state), writer.Close()); err != nil {
		return nil, err
	}
	return kept.Bytes(), nil
}

func unzipped(kept []byte, state any) error {
	reader, err := gzip.NewReader(bytes.NewReader(kept))
	if err != nil {
		return err
	}
	return json.NewDecoder(reader).Decode(state)
}

// ListVersions are a list's kept versions, the newest first, those before one
// (0 for the newest), at most limit.
func (store *Store) ListVersions(ctx context.Context, file, before int64, limit int) ([]CanvasVersion, error) {
	if before == 0 {
		before = 1 << 60
	}
	return scanVersions(store.db.QueryContext(ctx, `SELECT version, title, ifnull(edited_by, 0), edited_at FROM list_versions
		WHERE list = ? AND version < ? ORDER BY version DESC LIMIT ?`, file, before, limit))
}

// ListVersion is a list as one of its versions kept it.
func (store *Store) ListVersion(ctx context.Context, file, version int64) (ListState, error) {
	kept, err := store.listVersion(ctx, file, version)
	if err != nil {
		return ListState{}, err
	}
	if len(kept) < 9 || kept[0] != partMark {
		state := ListState{}
		return state, unzipped(kept, &state)
	}
	part, whole := listPart{}, ListState{}
	base, err := store.listVersion(ctx, file, int64(binary.BigEndian.Uint64(kept[1:9])))
	if err != nil {
		return whole, err
	}
	if err := errors.Join(unzipped(kept[9:], &part), unzipped(base, &whole)); err != nil {
		return whole, err
	}
	return part.over(whole), nil
}

func (store *Store) listVersion(ctx context.Context, file, version int64) ([]byte, error) {
	kept := []byte{}
	err := store.db.QueryRowContext(ctx, `SELECT state FROM list_versions WHERE list = ? AND version = ?`, file, version).Scan(&kept)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return kept, err
}

// EmptyList takes out a list's items while nothing is written in any of them;
// false, with all of them left, where something is.
func (w *Writer) EmptyList(list int64) (bool, error) {
	var written bool
	if err := w.row(`SELECT EXISTS (SELECT 1 FROM list_items WHERE list = ?1 AND (cells != '{}' OR archived_at IS NOT NULL OR parent IS NOT NULL))
		OR EXISTS (SELECT 1 FROM file_comments WHERE file = ?1)`, list).Scan(&written); err != nil || written {
		return false, err
	}
	_, err := w.exec(`DELETE FROM list_items WHERE list = ?`, list)
	return err == nil, err
}

// RestoreItems puts a list's items back as a version kept them, by whom and
// when: one that is still there stays itself, with what was changed in it and
// who hears of it, its cells put back a change of theirs; one that is not comes
// back under the ID it had, and one the version doesn't have goes as any deleted.
// It answers them as they are now.
func (w *Writer) RestoreItems(list List, items []ListItem, by int64, at time.Time) ([]ListItem, error) {
	standing, err := scanItems(w.tx.QueryContext(w.ctx, itemQuery+`WHERE i.list = ? ORDER BY i.parent IS NOT NULL, i.position`, list.File))
	if err != nil {
		return nil, err
	}
	now := map[string]ListItem{}
	for _, item := range standing {
		now[item.ID] = item
	}
	gone, err := w.goneBy(list.File, by)
	if err != nil {
		return nil, err
	}
	restored := []ListItem{}
	for _, parents := range []bool{true, false} {
		for _, item := range items {
			if (item.ParentID == "") != parents {
				continue
			}
			item.List, item.Parent = list.File, now[item.ParentID].PK
			here, there := now[item.ID]
			away := item.Archived
			switch {
			case there:
				item, err = w.restoreItem(here, item, list, by, at)
			case gone[item.ID].ID != "":
				item, err = w.putBackRow(item, gone[item.ID])
			default:
				item, err = w.AddListItem(item)
			}
			if err != nil {
				return nil, err
			}
			if _, err := w.exec(`UPDATE list_items SET archived_at = iif(?, ifnull(archived_at, ?), NULL) WHERE pk = ?`, away, at.Unix(), item.PK); err != nil {
				return nil, err
			}
			item.Archived = away
			now[item.ID] = item
			restored = append(restored, item)
		}
	}
	// Those left are out of the way of the rest, which may have stood in them.
	kept := map[string]bool{}
	for _, item := range restored {
		kept[item.ID] = true
	}
	for _, item := range standing {
		if !kept[item.ID] && !(item.ParentID != "" && !kept[item.ParentID]) {
			if err := w.DeleteListItem(item.PK, by, at); err != nil {
				return nil, err
			}
		}
	}
	return restored, nil
}

// restoreItem puts an item that is there (here) back as a version had it.
func (w *Writer) restoreItem(here, item ListItem, list List, by int64, at time.Time) (ListItem, error) {
	item.PK = here.PK
	set := map[string]json.RawMessage{}
	for _, column := range list.Columns {
		if then := item.Cells[column.ID]; string(then) != string(here.Cells[column.ID]) {
			if set[column.ID] = then; len(then) == 0 {
				set[column.ID] = json.RawMessage("null")
			}
		}
	}
	item.UpdatedBy, item.UpdatedAt = here.UpdatedBy, here.UpdatedAt
	if len(set) > 0 {
		item.UpdatedBy, item.UpdatedAt = by, at.Unix()
		if err := w.NoteItemChange(item.PK, by, at, set); err != nil {
			return item, err
		}
	}
	return item, w.SaveListItem(item)
}
