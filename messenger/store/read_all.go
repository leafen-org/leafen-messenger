package store

import (
	"errors"
	"math"
	"time"
)

// Everything read at once, and taken back.

// ReadBefore is how far a person had read a conversation, by its ID, as it was
// read to its end with the rest.
type ReadBefore struct {
	Conversation string `json:"channel"`
	TS           int64  `json:"ts"`
}

// ReadAll reads every conversation a person is in to its newest message, and
// all of their activity — of messages, of threads, of what else called on them
// — at one time, by which UnreadAll knows it again; what came after through
// they haven't read. It answers how far they had read each conversation that
// had something unread.
func (w *Writer) ReadAll(user int64, at, through time.Time) ([]ReadBefore, error) {
	stmt, err := w.prepare(`SELECT c.id, m.last_read FROM conversation_members AS m JOIN conversations AS c ON c.pk = m.conversation
		WHERE m.user = ? AND min(c.latest_ts, ?) > m.last_read`)
	if err != nil {
		return nil, err
	}
	// A message brought over may bear a time to come: read at once, it is read whatever its time.
	last := through.UnixMicro()
	if !through.Before(at) {
		last = math.MaxInt64
	}
	rows, err := stmt.QueryContext(w.ctx, user, last)
	if err != nil {
		return nil, err
	}
	before := []ReadBefore{}
	for rows.Next() {
		one := ReadBefore{}
		if err := rows.Scan(&one.Conversation, &one.TS); err != nil {
			rows.Close()
			return nil, err
		}
		before = append(before, one)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	if _, err := w.exec(`UPDATE conversation_members SET last_read = min(c.latest_ts, ?2) FROM conversations AS c
		WHERE c.pk = conversation_members.conversation AND conversation_members.user = ?1 AND min(c.latest_ts, ?2) > conversation_members.last_read`, user, last); err != nil {
		return nil, err
	}
	result, err := w.exec(`UPDATE activity INDEXED BY activity_place SET read_at = ? WHERE user = ? AND read_at IS NULL AND created_at <= ?`, at.UnixMicro(), user, last)
	if err != nil {
		return nil, err
	}
	if changed, _ := result.RowsAffected(); changed > 0 {
		w.noticeTo(user)
	}
	return before, nil
}

// AnyUnread says whether anything waits for a person still, in a conversation
// or on their activity.
func (w *Writer) AnyUnread(user int64) (bool, error) {
	var waits bool
	err := w.row(`SELECT EXISTS (SELECT 1 FROM conversation_members AS m JOIN conversations AS c ON c.pk = m.conversation WHERE m.user = ?1 AND c.latest_ts > m.last_read)
		OR EXISTS (SELECT 1 FROM activity INDEXED BY activity_place WHERE user = ?1 AND read_at IS NULL AND cleared_at IS NULL)`, user).Scan(&waits)
	return waits, err
}

// UnreadAll takes ReadAll back: each conversation read as far as it had been,
// never further than it is, and what was read at that time unread again.
func (w *Writer) UnreadAll(user int64, at time.Time, before []ReadBefore) error {
	for _, one := range before {
		if _, err := w.exec(`UPDATE conversation_members SET last_read = ? WHERE user = ? AND last_read > ?
			AND conversation = (SELECT pk FROM conversations WHERE id = ?)`, one.TS, user, one.TS, one.Conversation); err != nil {
			return err
		}
	}
	if _, err := w.exec(`UPDATE activity SET read_at = NULL WHERE user = ? AND read_at = ?`, user, at.UnixMicro()); err != nil {
		return err
	}
	w.noticeTo(user)
	return nil
}
