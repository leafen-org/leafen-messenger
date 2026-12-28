package store

// An item on someone's activity and the place it is about are read together. One
// that stands for a whole place — a direct message, a channel they hear every
// post of, a thread — is that place: marked read or cleared, the place is read
// up to it; marked unread, the place waits from it on. And a place marked
// unread from a message on has what it called them for there wait again. One
// about a single message of a channel, where someone named them, stands for that
// message alone: the channel stays as it was.

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Moved is a conversation whose read cursor a mark on someone's activity moved:
// on, or back.
type Moved struct {
	Conversation, TS int64
	Back             bool
}

// standsFor says that an item at a stands for the place it is in, up to its
// message.
const standsFor = `a.conversation IS NOT NULL AND a.ts IS NOT NULL AND (a.kind = 'dm' OR a.kind IN ('thread_v2', ` + readWithPlace + `)
	AND (a.thread_ts IS NOT NULL OR EXISTS (SELECT 1 FROM conversations AS c WHERE c.pk = a.conversation AND c.kind IN ('im', 'mpim'))))`

// MovePlaces has the places a person's items stand for follow what is done with
// them (MarkActivity, which marks the items themselves after it). It answers
// which conversations it moved.
func (w *Writer) MovePlaces(user int64, keys []string, how, through string, at time.Time) ([]Moved, error) {
	if how == "restore" {
		return nil, nil
	}
	type place struct{ conversation, thread, ts int64 }
	places := []place{}
	read := func(query string, args ...any) error {
		stmt, err := w.prepare(query)
		if err != nil {
			return err
		}
		rows, err := stmt.QueryContext(w.ctx, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			one := place{}
			if err := rows.Scan(&one.conversation, &one.thread, &one.ts); err != nil {
				rows.Close()
				return err
			}
			places = append(places, one)
		}
		return errors.Join(rows.Err(), rows.Close())
	}
	for _, key := range keys {
		var err error
		if strings.HasPrefix(key, postsPrefix) {
			err = read(`SELECT a.conversation, 0, a.ts FROM `+newPosts(false)+` AS a WHERE a.key = ?3`, user, at.Unix(), key)
		} else {
			err = read(`SELECT a.conversation, ifnull(a.thread_ts, 0), ifnull(a.ts, 0) FROM activity AS a WHERE a.user = ? AND a.key = ? AND a.key != ''
				AND (`+standsFor+` OR a.kind = '`+ActivityInvite+`' AND EXISTS (SELECT 1 FROM conversation_members AS cm WHERE cm.conversation = a.conversation AND cm.user = a.user))`, user, key)
		}
		if err != nil {
			return nil, err
		}
	}
	if through != "" {
		before, err := w.placeOf(user, through, at)
		if err != nil {
			return nil, err
		}
		if err := errors.Join(
			read(`SELECT a.conversation, ifnull(a.thread_ts, 0), a.ts FROM activity AS a INDEXED BY activity_unread WHERE a.user = ? AND a.read_at IS NULL
				AND a.cleared_at IS NULL AND a.kind != 'channel_post' AND a.created_at <= ? AND `+standsFor, user, before),
			read(`SELECT a.conversation, 0, a.ts FROM `+newPosts(true)+` AS a WHERE NOT a.read AND NOT a.cleared AND a.ts <= ?3`, user, at.Unix(), before)); err != nil {
			return nil, err
		}
	}
	moved := []Moved{}
	for _, one := range places {
		// That they were put there, read: nothing in the place moves.
		if one.ts == 0 {
			if how != "unread" {
				was, err := w.ReadCursor(one.conversation, user)
				if err != nil {
					return nil, err
				}
				moved = append(moved, Moved{Conversation: one.conversation, TS: was})
			}
			continue
		}
		if one.thread != 0 {
			var err error
			if how == "unread" {
				_, err = w.exec(`UPDATE thread_subscriptions SET last_read = ?4 WHERE user = ?1 AND conversation = ?2 AND thread_ts = ?3 AND last_read > ?4`,
					user, one.conversation, one.thread, one.ts-1)
			} else {
				err = w.MarkThreadRead(user, one.conversation, one.thread, one.ts, at)
			}
			if err != nil {
				return nil, err
			}
			continue
		}
		was, err := w.ReadCursor(one.conversation, user)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		} else if err != nil {
			return nil, err
		}
		switch {
		case how == "unread" && was >= one.ts:
			err = w.MarkRead(one.conversation, user, one.ts-1)
			moved = append(moved, Moved{Conversation: one.conversation, TS: one.ts - 1, Back: true})
		case how != "unread" && was < one.ts:
			err = w.ReadUpTo([]ReadPosition{{Conversation: one.conversation, User: user, TS: one.ts}})
			moved = append(moved, Moved{Conversation: one.conversation, TS: one.ts})
		}
		if err != nil {
			return nil, err
		}
	}
	return moved, nil
}

// activitySlack is how much earlier than its message an item may say it came:
// it is kept as the message is, by the server's own clock.
const activitySlack = 60 * 1_000_000

// waitAgain marks unread what a conversation — in a thread of it, that one —
// called a person for after a time, as they go back before it. What they
// cleared stays off their list.
func (w *Writer) waitAgain(user, conversation, thread, after int64) error {
	only, args := `kind IN (`+readWithPlace+`) AND thread_ts IS NULL`, []any{user, after - activitySlack, conversation, after}
	if thread != 0 {
		only, args = `kind IN ('thread_v2', `+readWithPlace+`) AND thread_ts = ?5`, append(args, thread)
	}
	if _, err := w.exec(`UPDATE activity INDEXED BY activity_user SET read_at = NULL WHERE user = ?1 AND created_at > ?2 AND conversation = ?3 AND ts > ?4
		AND read_at IS NOT NULL AND cleared_at IS NULL AND `+only, args...); err != nil {
		return err
	}
	// A channel's new posts, nothing kept of them, are unread by its cursor alone.
	w.noticeTo(user)
	return nil
}

// MarkThreadUnread has a thread wait for a person from a reply on: read up to
// just before it, followed, and on their activity. It answers whether anything
// waits: what they wrote themselves doesn't.
func (w *Writer) MarkThreadUnread(user, conversation, thread, ts int64, at time.Time) (bool, error) {
	var newest int64
	var author sql.NullInt64
	err := w.row(`SELECT ts, user FROM messages INDEXED BY messages_thread WHERE conversation = ? AND thread_ts = ? AND ts >= ? AND ts != thread_ts
		AND deleted_at IS NULL AND user IS NOT ? ORDER BY ts DESC LIMIT 1`, conversation, thread, ts, user).Scan(&newest, &author)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if err := w.FollowThread(user, conversation, thread, true, true, at); err != nil {
		return false, err
	}
	if _, err := w.exec(`UPDATE thread_subscriptions SET last_read = ? WHERE user = ? AND conversation = ? AND thread_ts = ?`, ts-1, user, conversation, thread); err != nil {
		return false, err
	}
	if err := w.waitAgain(user, conversation, thread, ts-1); err != nil {
		return false, err
	}
	var waits bool
	if err := w.row(`SELECT EXISTS (SELECT 1 FROM activity INDEXED BY activity_place WHERE user = ? AND conversation = ? AND thread_ts = ? AND ts >= ? AND read_at IS NULL AND cleared_at IS NULL
		AND kind IN ('thread_v2', `+readWithPlace+`))`, user, conversation, thread, ts).Scan(&waits); err != nil || waits {
		return true, err
	}
	return true, w.putActivity(user, Activity{Key: threadKey(conversation, thread), Kind: ActivityThread, Conversation: conversation, TS: newest,
		ThreadTS: thread, Actor: author.Int64, At: newest})
}

// UnreadInvites are the conversations someone was put in and hasn't looked at
// yet, with nothing of them counted unread.
func (store *Store) UnreadInvites(ctx context.Context, user int64) ([]Unread, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT c.pk, c.id, c.kind, cm.last_read, c.latest_ts FROM activity AS a INDEXED BY activity_unread
		JOIN conversations AS c ON c.pk = a.conversation JOIN conversation_members AS cm ON cm.conversation = c.pk AND cm.user = a.user
		WHERE a.user = ? AND a.read_at IS NULL AND a.cleared_at IS NULL AND a.kind = '`+ActivityInvite+`' AND c.archived_at IS NULL`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	invites := []Unread{}
	for rows.Next() {
		one := Unread{}
		if err := rows.Scan(&one.Conversation, &one.ID, &one.Kind, &one.LastRead, &one.Latest); err != nil {
			return nil, err
		}
		invites = append(invites, one)
	}
	return invites, rows.Err()
}

// ReadInvite marks read that someone was put in a conversation, as they look
// at it; whether it was unread.
func (w *Writer) ReadInvite(user, conversation int64) (bool, error) {
	result, err := w.exec(`UPDATE activity INDEXED BY activity_place SET read_at = ? WHERE user = ? AND conversation = ? AND read_at IS NULL AND kind = '`+ActivityInvite+`'`,
		time.Now().UnixMicro(), user, conversation)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	if changed > 0 {
		w.noticeTo(user)
	}
	return changed > 0, err
}
