package store

import (
	"context"
	"database/sql"
	"errors"
)

// DownloadsKeptSince is since when (unix seconds) an organization's audit log
// keeps who downloads what, 0 while it doesn't — as every organization begins,
// until an owner has it kept (KeepDownloads).
func (store *Store) DownloadsKeptSince(ctx context.Context, org string) (int64, error) {
	var since int64
	err := store.db.QueryRowContext(ctx, `SELECT ifnull(json_extract(settings, '$.downloads_kept_since'), 0) FROM organizations WHERE id = ?`, org).Scan(&since)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return since, err
}

// KeepDownloads has an organization's audit log keep who downloads what since a
// time, or with 0 keep it no more: what it kept stays.
func (w *Writer) KeepDownloads(org string, since int64) error {
	if since == 0 {
		_, err := w.exec(`UPDATE organizations SET settings = json_remove(settings, '$.downloads_kept_since') WHERE id = ?`, org)
		return err
	}
	_, err := w.exec(`UPDATE organizations SET settings = json_set(settings, '$.downloads_kept_since', ?) WHERE id = ?`, since, org)
	return err
}
