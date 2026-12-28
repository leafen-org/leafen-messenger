package store

import "strconv"

// What a person's activity says of a canvas or a list — that they are named
// in one, what is said of one, an item of one that is theirs — stands there,
// by a line and by a number, only while it is still there and they may open
// it: who can't isn't told by a number either, that there is something.

// activityShown is activityVisible, less what is about a canvas or a list the
// person can't open any more, or that is gone from it.
func (store *Store) activityShown() string {
	return activityVisible + ` AND CASE
		WHEN a.kind = '` + ActivityListItem + `' THEN ` + store.itemOpens() + `
		WHEN a.kind = '` + ActivityListUpdate + `' THEN ` + store.itemOpens() + `
		WHEN a.kind IN ('` + ActivityComment + `', '` + ActivityCommentNamed + `') THEN ` + calledThereShows + ` OR EXISTS (SELECT 1 FROM file_comments AS said
			WHERE said.id = a.detail ->> '$.comment' AND ` + store.fileLevel("said.file", "a.user") + ` > 0)
		WHEN a.kind = '` + ActivityCanvas + `' THEN ` + calledThereShows + ` OR EXISTS (SELECT 1 FROM files AS held
			WHERE held.id = a.detail ->> '$.file' AND ` + store.fileLevel("held.pk", "a.user") + ` > 0)
		ELSE 1 END`
}

// itemOpens is a list's item that is still in its list, which the person may
// open.
func (store *Store) itemOpens() string {
	return `EXISTS (SELECT 1 FROM files AS held JOIN list_items AS row ON row.list = held.pk AND row.id = a.detail ->> '$.item'
			WHERE held.id = a.detail ->> '$.list' AND ` + store.fileLevel("held.pk", "a.user") + ` > 0)`
}

// noticeFile has those told of a canvas or a list, with something of it
// unread, hear how many of their items are unread now: who may open it
// changed, or it went or came back.
func (w *Writer) noticeFile(file int64) error {
	mentions := canvasMentionKey(file, "")
	rows, err := w.tx.QueryContext(w.ctx, `SELECT user FROM activity WHERE key >= ?2 AND key < ?3 AND key != '' AND read_at IS NULL
		UNION SELECT a.user FROM file_comments AS c JOIN activity AS a ON a.key IN ('`+commentKey("")+`' || ifnull(c.thread, c.id), '`+namedKey("")+`' || c.id) AND a.key != '' WHERE c.file = ?1 AND a.read_at IS NULL
		UNION SELECT a.user FROM list_items AS i JOIN activity AS a ON a.key IN ('`+assignedKey+`' || i.id, '`+updatedKey+`' || i.id) AND a.key != '' WHERE i.list = ?1 AND a.read_at IS NULL`,
		file, mentions, mentions+"\uffff")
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

// stepHiddenRead reads what waited unread of a canvas or a list its person had
// only through a conversation: it was shown to none of them until now, and
// would all come up as new at once. It stands on their activity, read.
const stepHiddenRead = `
UPDATE activity SET read_at = unixepoch() * 1000000 WHERE read_at IS NULL AND kind IN ('` + ActivityListItem + `', '` + ActivityListUpdate + `', '` + ActivityComment + `', '` + ActivityCanvas + `')
	AND NOT EXISTS (SELECT 1 FROM files AS f WHERE CASE activity.kind
			WHEN '` + ActivityComment + `' THEN f.pk = (SELECT c.file FROM file_comments AS c WHERE c.id = activity.detail ->> '$.comment')
			WHEN '` + ActivityCanvas + `' THEN f.id = activity.detail ->> '$.file'
			ELSE f.id = activity.detail ->> '$.list' END
		AND (f.user = activity.user OR f.everyone != ''
			OR EXISTS (SELECT 1 FROM file_access AS g WHERE g.file = f.pk AND g.user = activity.user)
			OR EXISTS (SELECT 1 FROM conversation_members AS m WHERE m.conversation = f.home AND m.user = activity.user)));
`

// canvasMentionKey is the key of the item of someone named in a section of a
// canvas.
func canvasMentionKey(file int64, section string) string {
	return "v:" + strconv.FormatInt(file, 10) + ":" + section
}
