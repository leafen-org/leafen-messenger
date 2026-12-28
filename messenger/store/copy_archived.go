package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// The server keeping a channel archives it, or brings it back, for every copy
// of it: a copy is archived with it, and comes back as it does. One archived
// here before is archived by both, and stays so as its keeper's comes back.
// Which it is stands among the copy's rules, its keeper's to make.
const (
	ArchivedThere = "there"
	ArchivedBoth  = "both"
)

// archivedThere is whether the keeper of a conversation (c) archived it, "" for
// one it didn't.
const archivedThere = `ifnull(json_extract(c.prefs, '$.archived_there'), '')`

// KeeperArchived archives a copy as its keeper did, or brings it back; false
// where it stays as it is here.
func (w *Writer) KeeperArchived(conversation int64, archived bool, at time.Time) (bool, error) {
	if archived {
		changed, err := w.exec(`UPDATE conversations SET archived_at = ?, prefs = json_set(prefs, '$.archived_there', ?) WHERE pk = ? AND archived_at IS NULL`,
			seconds(at), ArchivedThere, conversation)
		if err != nil {
			return false, err
		}
		if turned, err := changed.RowsAffected(); err != nil || turned > 0 {
			return turned > 0, err
		}
		_, err = w.exec(`UPDATE conversations AS c SET prefs = json_set(prefs, '$.archived_there', ?) WHERE pk = ? AND `+archivedThere+` = ''`, ArchivedBoth, conversation)
		return false, err
	}
	changed, err := w.exec(`UPDATE conversations AS c SET archived_at = NULL WHERE pk = ? AND `+archivedThere+` = ?`, conversation, ArchivedThere)
	if err != nil {
		return false, err
	}
	turned, err := changed.RowsAffected()
	return turned > 0, errors.Join(err, w.forgetArchivedThere(conversation))
}

// forgetArchivedThere lets go of a keeper's archiving: it brought the channel
// back, or the copy is shared anew.
func (w *Writer) forgetArchivedThere(conversation int64) error {
	_, err := w.exec(`UPDATE conversations AS c SET prefs = json_remove(prefs, '$.archived_there') WHERE pk = ? AND `+archivedThere+` != ''`, conversation)
	return err
}

// LastArchiveLine is the kind of the last line of a conversation that says it
// was archived or brought back, "" for none.
func (store *Store) LastArchiveLine(ctx context.Context, conversation int64) (string, error) {
	kind := ""
	err := store.db.QueryRowContext(ctx, `SELECT subtype FROM messages WHERE conversation = ? AND subtype IN ('channel_archive', 'channel_unarchive')
		ORDER BY ts DESC LIMIT 1`, conversation).Scan(&kind)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return kind, err
}
