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
// The history keeps a list whole once in a while and, after that, what was
// written in it since (listPart, stepListTouched): a line changed in a list of
// thousands reads and adds that line. A whole one begins as gzip does; a part
// with partMark, then the number of the whole one it goes by.
const partMark = 'p'

type listPart struct {
	ListState
	// Gone are the items of the whole one that this has no more, by their IDs;
	// among them ones that came and went since.
	Gone []string
}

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
	return w.keepVersion(file, list, func() (ListState, error) { return w.standing(file, list, false) })
}

// standing is a list as it is in this write, those of its items put away last:
// all of them, or those written since it was last kept whole (touched).
func (w *Writer) standing(file int64, list List, touched bool) (ListState, error) {
	state := ListState{List: list}
	if err := w.row(`SELECT title FROM files WHERE pk = ?`, file).Scan(&state.Title); err != nil {
		return state, err
	}
	of := `WHERE i.list = ? `
	if touched {
		of = `WHERE i.id IN (SELECT item FROM list_touched WHERE list = ?) `
	}
	var err error
	state.Items, err = scanItems(w.tx.QueryContext(w.ctx, itemQuery+of+`ORDER BY i.archived_at IS NOT NULL, i.position`, file))
	return state, err
}

// keepVersion keeps how a list stands (whole, read where it has to be) in the
// version of the minute it was last edited in, or in a new one where the newest
// is another minute's or another person's, or is one no edit goes into
// (KeepStanding); it answers which.
func (w *Writer) keepVersion(file int64, list List, whole func() (ListState, error)) (int64, error) {
	var last, began, lastBy, lastAt int64
	err := w.row(`SELECT version, began_at, ifnull(edited_by, 0), edited_at FROM list_versions WHERE list = ? ORDER BY version DESC LIMIT 1`, file).
		Scan(&last, &began, &lastBy, &lastAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if last == 0 || began == 0 || lastAt/60 != list.EditedAt/60 || (lastBy != 0 && list.EditedBy != 0 && lastBy != list.EditedBy) {
		last, began = last+1, list.EditedAt
	}
	title, kept, err := w.packed(file, last, list, whole)
	if err != nil {
		return 0, err
	}
	if _, err := w.exec(`INSERT INTO list_versions (list, version, state, title, edited_by, began_at, edited_at)
		VALUES (?, ?, ?, ?, nullif(?, 0), ?, ?)
		ON CONFLICT (list, version) DO UPDATE SET state = excluded.state, title = excluded.title, edited_by = excluded.edited_by, edited_at = excluded.edited_at`,
		file, last, kept, title, list.EditedBy, began, list.EditedAt); err != nil {
		return 0, err
	}
	return last, w.thinVersions(file, last)
}

// packed is how a list stands as a version keeps it, with its title: by what was
// written since the last one kept whole, or whole itself once those after that
// one take as much room as it does.
func (w *Writer) packed(file, version int64, list List, whole func() (ListState, error)) (string, []byte, error) {
	var from, room, took int64
	if err := w.row(`SELECT l.whole, ifnull((SELECT length(state) FROM list_versions WHERE list = l.file AND version = l.whole), 0),
		ifnull((SELECT sum(length(state)) FROM list_versions WHERE list = l.file AND version > l.whole AND version < ?), 0)
		FROM lists AS l WHERE l.file = ?`, version, file).Scan(&from, &room, &took); err != nil {
		return "", nil, err
	}
	if from > 0 && from < version && took < room {
		state, err := w.standing(file, list, true)
		if err != nil {
			return "", nil, err
		}
		part := listPart{ListState: state}
		if part.Gone, err = w.texts(`SELECT item FROM list_touched AS t WHERE list = ? AND NOT EXISTS (SELECT 1 FROM list_items WHERE id = t.item)`, file); err != nil {
			return "", nil, err
		}
		kept, err := zipped(part)
		if err != nil || took+int64(len(kept)) < room {
			return state.Title, append(binary.BigEndian.AppendUint64([]byte{partMark}, uint64(from)), kept...), err
		}
	}
	state, err := whole()
	if err != nil {
		return "", nil, err
	}
	for _, change := range []string{`UPDATE lists SET whole = ?2 WHERE file = ?1`, `DELETE FROM list_touched WHERE list = ?1 AND ?2 > 0`} {
		if _, err := w.exec(change, file, version); err != nil {
			return "", nil, err
		}
	}
	kept, err := zipped(state)
	return state.Title, kept, err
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

// ListVersions are the versions of a list its history has, the newest first,
// those before one (0 for the newest), at most limit.
func (store *Store) ListVersions(ctx context.Context, file, before int64, limit int) ([]CanvasVersion, error) {
	if before == 0 {
		before = 1 << 60
	}
	out, err := store.outOfHistory(ctx, file)
	if err != nil {
		return nil, err
	}
	without, err := json.Marshal(append([]int64{}, out...))
	if err != nil {
		return nil, err
	}
	return scanVersions(store.db.QueryContext(ctx, `SELECT version, title, ifnull(edited_by, 0), edited_at FROM list_versions
		WHERE list = ? AND version < ? AND version NOT IN (SELECT value FROM json_each(?)) ORDER BY version DESC LIMIT ?`, file, before, string(without), limit))
}

// ListVersion is a list as one of the versions its history has kept it.
func (store *Store) ListVersion(ctx context.Context, file, version int64) (ListState, error) {
	if out, err := store.outOfHistory(ctx, file); err != nil {
		return ListState{}, err
	} else if slices.Contains(out, version) {
		return ListState{}, ErrNotFound
	}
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
	gone, err := w.goneBy(list.File, by, at)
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
