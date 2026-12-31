package store

import (
	"context"
	"encoding/json"
	"time"
)

// stepSharedFiles keeps, of a channel shared by a link, what its last packing
// named — the canvases, the lists and the files that went, and those that
// stayed —, and counts what is changed of each since, so that how the channel
// stands is told without reading them (bring_in_stands.go). less counts what
// leaves less of one to be had: an item gone from a list, a column, a file
// deleted or closed. A file of no shared channel has no row, and costs a look.
const stepSharedFiles = `
CREATE TABLE shared_files (
	conversation INTEGER NOT NULL REFERENCES conversations(pk) ON DELETE CASCADE,
	file INTEGER NOT NULL REFERENCES files(pk) ON DELETE CASCADE,
	changes INTEGER NOT NULL,
	less INTEGER NOT NULL,
	PRIMARY KEY (conversation, file)
) STRICT, WITHOUT ROWID;
CREATE INDEX shared_files_file ON shared_files(file);
CREATE TRIGGER shared_canvas_kept AFTER UPDATE OF state ON canvases BEGIN
	UPDATE shared_files SET changes = changes + 1 WHERE file = new.file;
END;
CREATE TRIGGER shared_canvas_written AFTER INSERT ON canvas_updates BEGIN
	UPDATE shared_files SET changes = changes + 1 WHERE file = new.canvas;
END;
CREATE TRIGGER shared_list_changed AFTER UPDATE OF columns, views, description, todo_mode ON lists BEGIN
	UPDATE shared_files SET changes = changes + 1, less = less + (old.columns != new.columns) WHERE file = new.file;
END;
CREATE TRIGGER shared_item_made AFTER INSERT ON list_items BEGIN
	UPDATE shared_files SET changes = changes + 1 WHERE file = new.list;
END;
CREATE TRIGGER shared_item_changed AFTER UPDATE OF parent, position, cells, archived_at ON list_items BEGIN
	UPDATE shared_files SET changes = changes + 1, less = less + (new.archived_at IS NOT old.archived_at) WHERE file = new.list;
END;
CREATE TRIGGER shared_item_gone AFTER DELETE ON list_items BEGIN
	UPDATE shared_files SET changes = changes + 1, less = less + 1 WHERE file = old.list;
END;
CREATE TRIGGER shared_file_changed AFTER UPDATE OF name, title, alt_txt, filetype, stored_key, external_url, size, deleted_at, hidden, everyone, home ON files BEGIN
	UPDATE shared_files SET changes = changes + 1,
		less = less + (new.deleted_at IS NOT old.deleted_at OR new.hidden != old.hidden OR new.everyone != old.everyone OR new.home IS NOT old.home) WHERE file = new.pk;
END;
`

// SharedFile is a file a shared channel's last packing named, as it stands.
type SharedFile struct {
	ID            string
	Changes, Less int64
	// Had says the channel has it, or everyone in the organization opens it.
	Had bool
}

// SharedFiles are those of a conversation, in the order of their IDs.
func (store *Store) SharedFiles(ctx context.Context, conversation int64) ([]SharedFile, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT f.id, s.changes, s.less, f.deleted_at IS NULL AND f.hidden = 0 AND (f.everyone != '' OR f.home IS s.conversation
			OR EXISTS (SELECT 1 FROM file_access WHERE file = f.pk AND conversation = s.conversation) OR EXISTS (SELECT 1 FROM file_shares WHERE file = f.pk AND conversation = s.conversation))
		FROM shared_files AS s JOIN files AS f ON f.pk = s.file WHERE s.conversation = ? ORDER BY f.id`, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := []SharedFile{}
	for rows.Next() {
		file := SharedFile{}
		if err := rows.Scan(&file.ID, &file.Changes, &file.Less, &file.Had); err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, rows.Err()
}

// KeepShared keeps the files a conversation's packing named, by their IDs, and
// where they are all of them no other. One that was named before goes on being
// counted; one that is new begins at a count it never had.
func (w *Writer) KeepShared(conversation int64, files []string, all bool, at time.Time) error {
	named, err := json.Marshal(append([]string{}, files...))
	if err != nil {
		return err
	}
	if !all {
		// The others stay as they are.
	} else if _, err := w.exec(`DELETE FROM shared_files WHERE conversation = ?
		AND file NOT IN (SELECT pk FROM files WHERE id IN (SELECT value FROM json_each(?)))`, conversation, string(named)); err != nil {
		return err
	}
	_, err = w.exec(`INSERT OR IGNORE INTO shared_files (conversation, file, changes, less) SELECT ?1, pk, ?2, ?2 FROM files WHERE id IN (SELECT value FROM json_each(?3))`,
		conversation, at.UnixNano(), string(named))
	return err
}

// ChannelsWith are the channels, by their IDs, that go with a canvas, a list or
// a file in them as one is shared by a link: it is theirs, was given to them or
// stands in a tab, or what they hold named it as they were last gathered.
func (store *Store) ChannelsWith(ctx context.Context, file int64) ([]string, error) {
	return store.idsOf(ctx, `SELECT id FROM conversations WHERE kind IN ('public', 'private') AND pk IN (
		SELECT home FROM files WHERE pk = ?1 AND home IS NOT NULL
		UNION SELECT conversation FROM file_access WHERE file = ?1 AND conversation IS NOT NULL
		UNION SELECT conversation FROM shared_files WHERE file = ?1
		UNION SELECT t.conversation FROM conversation_tabs AS t JOIN files AS f ON f.id = t.target WHERE f.pk = ?1) ORDER BY id`, file)
}

// ChannelsOfWorkflow are the channels, by their IDs, a workflow stands in
// (WorkflowsAt).
func (store *Store) ChannelsOfWorkflow(ctx context.Context, workflow string) ([]string, error) {
	return store.idsOf(ctx, `SELECT id FROM conversations WHERE pk IN (SELECT conversation FROM workflow_bookmarked WHERE workflow = ?1
		UNION SELECT conversation FROM workflow_featured WHERE workflow = ?1
		UNION SELECT target FROM workflow_watches WHERE workflow = ?1 AND kind != 'list_item') ORDER BY id`, workflow)
}
