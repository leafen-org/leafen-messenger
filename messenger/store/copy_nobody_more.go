package store

import "fmt"

// The server keeping a channel may let an organization it is shared with bring
// nobody more of its own into it: its people only post there. The copy that
// organization has keeps that server's word of it among its rules, so nobody
// comes into the copy, and reads what was said, while that server isn't there to
// refuse them. Those in it stay, and one who was in it is back in it. A server of
// before says nothing of it, and refuses whom it is told of alone.

// ErrNobodyMore is someone let into a copy whose keeper lets nobody more of this
// organization's in: ErrRestricted too.
var ErrNobodyMore = fmt.Errorf("messenger store: its keeper lets nobody more in: %w", ErrRestricted)

// nobodyMore is whether the keeper of a conversation (c) lets nobody more in.
const nobodyMore = `ifnull(json_extract(c.prefs, '$.nobody_more'), 0)`

// LetNobodyMore keeps the word of a copy's keeper on whether this organization
// brings more of its people into it; true where it is another than before.
func (w *Writer) LetNobodyMore(conversation int64, nobody bool) (bool, error) {
	set := `json_remove(prefs, '$.nobody_more')`
	if nobody {
		set = `json_set(prefs, '$.nobody_more', 1)`
	}
	changed, err := w.exec(`UPDATE conversations AS c SET prefs = `+set+` WHERE pk = ? AND host_server IS NOT NULL AND `+nobodyMore+` != ?`, conversation, nobody)
	if err != nil {
		return false, err
	}
	rows, err := changed.RowsAffected()
	return rows > 0, err
}

// letsNobodyMore says whether a copy's keeper keeps someone of this server's out
// of it: not one who is in it, nor was as they were taken out of their workspace.
func (w *Writer) letsNobodyMore(conversation, user int64) (bool, error) {
	var kept bool
	err := w.row(`SELECT EXISTS (SELECT 1 FROM conversations AS c JOIN users AS u ON u.pk = ?2 WHERE c.pk = ?1 AND c.host_server IS NOT NULL AND `+nobodyMore+` = 1
		AND u.kind != 'remote' AND NOT EXISTS (SELECT 1 FROM conversation_members WHERE conversation = c.pk AND user = u.pk)
		AND NOT EXISTS (SELECT 1 FROM conversation_members_aside WHERE user = u.pk AND conversation = c.pk))`, conversation, user).Scan(&kept)
	return kept, err
}
