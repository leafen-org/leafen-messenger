package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Brought is what a workflow that came in from another Leafen came as.
type Brought struct {
	// Of is the bringing in and its part, Key the workflow's name in that part,
	// and Did a digest of what it did as it came.
	Of, Key, Did string
}

// Mark is how a workflow keeps it, "" for one made here.
func (brought Brought) Mark() string {
	if brought.Of == "" {
		return ""
	}
	return strings.Join([]string{brought.Of, brought.Key, brought.Did}, " ")
}

// BroughtOf reads a workflow's mark.
func BroughtOf(mark string) Brought {
	parts := strings.Split(mark, " ")
	if len(parts) != 3 {
		return Brought{}
	}
	return Brought{Of: parts[0], Key: parts[1], Did: parts[2]}
}

// WorkflowsBrought are the workflows here that came with a part of a bringing
// in (Brought.Of), and those made of them, in the order they came.
func (store *Store) WorkflowsBrought(ctx context.Context, of string) ([]Workflow, error) {
	return store.workflows(ctx, `WHERE w.brought > ?1 || ' ' AND w.brought < ?1 || '!' AND w.deleted_at IS NULL ORDER BY w.created_at, w.id`, of)
}

// MarkBrought says what a workflow came as.
func (w *Writer) MarkBrought(workflow string, brought Brought) error {
	_, err := w.exec(`UPDATE workflows SET brought = ? WHERE id = ?`, brought.Mark(), workflow)
	return err
}

// MarkBroughtThing says a canvas, a list or a channel holds words that came in,
// by the bringing in and its part: it came with them, or a workflow that did
// wrote there. One that says so already stays.
func (w *Writer) MarkBroughtThing(id, of string) error {
	_, err := w.exec(`INSERT OR IGNORE INTO brought_things (id, brought) VALUES (?, ?)`, id, Brought{Of: of}.Mark())
	return err
}

// CarryBroughtThing has one that takes in another's words say of itself what
// that one does: the words are still of whoever wrote them, and stay so once
// what they came on is gone.
func (w *Writer) CarryBroughtThing(to, from string) error {
	_, err := w.exec(`INSERT OR IGNORE INTO brought_things (id, brought) SELECT ?1, brought FROM brought_things WHERE id = ?2 AND id != ?1`, to, from)
	return err
}

// FileThere finds a file by its ID, whether or not it is hidden or deleted,
// as this write leaves it: ErrNotFound for none.
func (w *Writer) FileThere(id string) (int64, error) {
	found, err := w.numbers(`SELECT pk FROM files WHERE id = ?`, id)
	if err == nil && len(found) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	return found[0], nil
}

// ConversationThere is FileThere of a conversation.
func (w *Writer) ConversationThere(id string) (int64, error) {
	found, err := w.numbers(`SELECT pk FROM conversations WHERE id = ?`, id)
	if err == nil && len(found) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	return found[0], nil
}

// ItemThere says whether a list's item is there by its ID.
func (w *Writer) ItemThere(id string) (bool, error) {
	found, err := w.numbers(`SELECT pk FROM list_items WHERE id = ?`, id)
	return len(found) > 0, err
}

// CanvasOf makes a canvas a channel's own.
func (w *Writer) CanvasOfChannel(file, conversation int64) error {
	_, err := w.exec(`UPDATE files SET home = ? WHERE pk = ?`, conversation, file)
	return err
}

// ShowFiles has files that came in hidden seen from now on, as of a time.
func (w *Writer) ShowFiles(files []int64, at time.Time) error {
	for _, file := range files {
		if _, err := w.exec(`UPDATE files SET hidden = 0, created_at = ?1, updated_at = ?1 WHERE pk = ?2 AND hidden = 1`, at.Unix(), file); err != nil {
			return err
		}
	}
	return nil
}

// HiddenAmong are those of some files that are there and hidden still, by their
// IDs: of a bringing in that went no further.
func (store *Store) HiddenAmong(ctx context.Context, ids []string) ([]File, error) {
	hidden := []File{}
	for _, id := range ids {
		file, err := store.FileByID(ctx, id)
		if errors.Is(err, ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		if file.Hidden && !file.Deleted {
			hidden = append(hidden, file)
		}
	}
	return hidden, nil
}

// KindOf says what an ID is of here: "person" (a bot too), "channel", "group",
// "file" — a canvas or a list too —, "other" for a workspace, an organization or
// an app, "" for none.
func (store *Store) KindOf(ctx context.Context, id string) (string, error) {
	kind := ""
	err := store.db.QueryRowContext(ctx, `SELECT CASE
		WHEN EXISTS (SELECT 1 FROM users WHERE id = ?1) THEN 'person'
		WHEN EXISTS (SELECT 1 FROM conversations WHERE id = ?1) THEN 'channel'
		WHEN EXISTS (SELECT 1 FROM files WHERE id = ?1) THEN 'file'
		WHEN EXISTS (SELECT 1 FROM usergroups WHERE id = ?1) THEN 'group'
		WHEN EXISTS (SELECT 1 FROM workspaces WHERE id = ?1) OR EXISTS (SELECT 1 FROM organizations WHERE id = ?1) OR EXISTS (SELECT 1 FROM apps WHERE id = ?1) THEN 'other'
		ELSE '' END`, id).Scan(&kind)
	return kind, err
}

// AccountOf is the account of a person by their ID here, "" for a bot and for
// someone of another server's.
func (store *Store) AccountOf(ctx context.Context, id string) (string, error) {
	account := ""
	err := store.db.QueryRowContext(ctx, `SELECT ifnull(account_id, '') FROM users WHERE id = ? AND kind = 'person'`, id).Scan(&account)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return account, err
}

// WorkflowsAt are the published workflows people made that a conversation has:
// those in its Workflows tab, those in its message box, and those something in
// it starts, each once.
func (store *Store) WorkflowsAt(ctx context.Context, conversation int64) ([]Workflow, error) {
	return store.workflows(ctx, `JOIN (SELECT workflow, min(place) AS place FROM (
			SELECT workflow, position AS place FROM workflow_bookmarked WHERE conversation = ?1
			UNION ALL SELECT workflow, 1000000 + position FROM workflow_featured WHERE conversation = ?1
			UNION ALL SELECT workflow, 2000000 FROM workflow_watches WHERE target = ?1 AND kind != 'list_item') GROUP BY workflow) AS at ON at.workflow = w.id
		WHERE w.published IS NOT NULL AND w.deleted_at IS NULL ORDER BY at.place, w.created_at, w.id`, conversation)
}

// MessagesLeft is how many messages people and bots wrote in a conversation.
func (store *Store) MessagesLeft(ctx context.Context, conversation int64) (int, error) {
	count := 0
	err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM messages WHERE conversation = ? AND deleted_at IS NULL
		AND subtype IN ('', 'bot_message', 'me_message', 'thread_broadcast')`, conversation).Scan(&count)
	return count, err
}

// CommentsOn is how many comments a canvas or a list has.
func (store *Store) CommentsOn(ctx context.Context, file int64) (int, error) {
	count := 0
	err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM file_comments WHERE file = ?`, file).Scan(&count)
	return count, err
}

// CameOf are the marks of those of some things that came in, or hold words that
// did, by their IDs (BroughtOf).
func (store *Store) CameOf(ctx context.Context, ids []string) (map[string][]string, error) {
	return store.saidOf(ctx, ids, `SELECT id, brought FROM workflows WHERE brought != '' AND id IN (SELECT value FROM json_each(?1))
		UNION SELECT id, brought FROM brought_things WHERE id IN (SELECT value FROM json_each(?1))`)
}

// ShownOf is what of some things is shown where they are listed, by their IDs:
// a channel's name, topic and purpose, a workflow's name and what it is said to
// do, a file's names and what a picture shows.
func (store *Store) ShownOf(ctx context.Context, ids []string) (map[string][]string, error) {
	return store.saidOf(ctx, ids, `WITH named(id) AS (SELECT value FROM json_each(?1))
		SELECT c.id, v.value FROM named JOIN conversations AS c ON c.id = named.id JOIN json_each(json_array(c.name, c.topic, c.purpose)) AS v ON v.value != ''
		UNION ALL SELECT w.id, v.value FROM named JOIN workflows AS w ON w.id = named.id JOIN json_each(json_array(w.title, w.about)) AS v ON v.value != ''
		UNION ALL SELECT f.id, v.value FROM named JOIN files AS f ON f.id = named.id JOIN json_each(json_array(f.name, f.title, f.alt_txt)) AS v ON v.value != ''`)
}

func (store *Store) saidOf(ctx context.Context, ids []string, query string) (map[string][]string, error) {
	asked, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, query, string(asked))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	said := map[string][]string{}
	for rows.Next() {
		id, of := "", ""
		if err := rows.Scan(&id, &of); err != nil {
			return nil, err
		}
		said[id] = append(said[id], of)
	}
	return said, rows.Err()
}
