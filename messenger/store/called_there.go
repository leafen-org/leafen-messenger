package store

import (
	"context"
	"encoding/json"
	"time"
)

// What calls on someone here in a canvas or a list another server keeps —
// their name in its words, a comment that names them or answers theirs —
// stands on their activity as that server told it (its item's server): the
// words with it, as they are read there alone. It is about the conversation
// they read it through, and shows while that one is shared with it.

// CalledThere is one such: a canvas's section that names them, or a comment.
type CalledThere struct {
	Server   string `json:"server"`
	File     string `json:"file"`
	Title    string `json:"title"`
	Filetype string `json:"filetype"`
	Section  string `json:"section,omitempty"`
	Line     string `json:"line,omitempty"`
	Comment  string `json:"comment,omitempty"`
	// Thread is the comment that began the one's thread, itself when it did.
	Thread string `json:"thread,omitempty"`
	// Said is the comment as that server told it.
	Said json.RawMessage `json:"said,omitempty"`
}

func calledKey(file, section string) string { return "v:" + file + ":" + section }

// NoteCalledThere puts it on someone's activity, as one kept here is
// (NoteCanvasMention, NoteComment), a comment naming them (named) as such.
func (w *Writer) NoteCalledThere(user, conversation, actor int64, one CalledThere, named bool, at time.Time) error {
	detail, err := json.Marshal(one)
	if err != nil {
		return err
	}
	item := Activity{Key: calledKey(one.File, one.Section), Kind: ActivityCanvas, Conversation: conversation, Actor: actor, Detail: string(detail), At: at.UnixMicro()}
	if one.Comment != "" {
		item.Key, item.Kind = commentKey(one.Thread), ActivityComment
		if named {
			item.Key, item.Kind = namedKey(one.Comment), ActivityCommentNamed
		}
	}
	return w.putActivity(user, item)
}

// ForgetCalledThere takes a comment a server says is gone off the activity of
// those here it called on — a thread's first, whatever was said in it since —,
// or with none named ("") all of a file that is.
func (w *Writer) ForgetCalledThere(server, file, comment string) error {
	where, args := `kind IN ('`+ActivityCanvas+`', '`+ActivityComment+`', '`+ActivityCommentNamed+`')`, []any{server, file}
	if comment != "" {
		where, args = `kind IN ('`+ActivityComment+`', '`+ActivityCommentNamed+`') AND ?3 IN (detail ->> '$.comment', detail ->> '$.thread')`, append(args, comment)
	}
	rows, err := w.tx.QueryContext(w.ctx, `DELETE FROM activity WHERE conversation IS NOT NULL AND `+where+` AND detail ->> '$.server' = ?1 AND detail ->> '$.file' = ?2 RETURNING user`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var user int64
		if err := rows.Scan(&user); err != nil {
			return err
		}
		w.noticeTo(user)
	}
	return rows.Err()
}

// RetellCalledThere has a comment a server says was changed read so.
func (w *Writer) RetellCalledThere(server, file, comment, thread, text string) error {
	_, err := w.exec(`UPDATE activity SET detail = json_set(detail, '$.said.text', ?5) WHERE user IN (SELECT pk FROM users WHERE account_id IS NOT NULL) AND key IN (?3, ?6) AND key != ''
		AND detail ->> '$.server' = ?1 AND detail ->> '$.file' = ?2
		AND detail ->> '$.comment' = ?4`, server, file, commentKey(thread), comment, text, namedKey(comment))
	return err
}

// SharedWith says whether a conversation is shared with a server, or kept by
// it, that goes on.
func (store *Store) SharedWith(ctx context.Context, conversation int64, server string) (bool, error) {
	var found int
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM conversations AS c WHERE c.pk = ?1 AND `+sharedStill("?2")+`)`, conversation, server).Scan(&found)
	return found == 1, err
}

// sharedStill is whether a conversation (c) is shared with a server, or kept
// by it, that goes on.
func sharedStill(server string) string {
	return `(c.host_server = ` + server + ` AND NOT (` + copyFrozen + `)
		OR EXISTS (SELECT 1 FROM connect_invites AS i WHERE i.conversation = c.pk AND i.server = ` + server + ` AND i.status = 'approved' AND i.direction = 'outgoing'))`
}

// calledThereShows is an item (a) another server told of, in a conversation
// shared with it still.
var calledThereShows = `(a.detail ->> '$.server' IS NOT NULL AND EXISTS (SELECT 1 FROM conversations AS c WHERE c.pk = a.conversation AND ` + sharedStill("a.detail ->> '$.server'") + `))`
