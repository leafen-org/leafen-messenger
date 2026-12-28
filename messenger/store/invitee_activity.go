package store

// What the activity of someone invited holds as it becomes the person's who
// came: of two items about one thing the newer stands, as a newer one takes
// an item's place on anyone's list (putActivity); what the person wrote
// themselves is no news to them; and what they read already, before the item
// was theirs, they have read.

// activityNewest is, of several items about one thing, the newest of them:
// max(created_at) has every other column be of the row it is found in.
const activityNewest = `max(l.created_at) AS created_at, l.kind, l.conversation, l.ts, l.thread_ts, l.actor, l.detail, l.read_at, l.cleared_at`

const activityTakes = `kind = i.kind, conversation = i.conversation, ts = i.ts, thread_ts = i.thread_ts, actor = i.actor, detail = i.detail,
		created_at = i.created_at, read_at = i.read_at, cleared_at = i.cleared_at`

// readWithPlace are the kinds of item that reading a conversation reads
// (readActivityUpTo); an item of a thread is read with the thread.
const readWithPlace = `'at_user', 'at_channel', 'at_everyone', 'keyword', 'dm', 'channel_post'`

// readBefore says that a person (c.new) read an unread item (a) before it was
// theirs: they had read its thread, or its conversation, up to its message.
// How far a conversation is read is moved, too, as they come into it and as
// the messenger says there that they came, with nothing read: such a place
// says they read what is before it only once they looked there on a later
// day.
const readBefore = `CASE WHEN a.thread_ts IS NOT NULL THEN a.ts <= (SELECT s.last_read FROM thread_subscriptions AS s
			WHERE s.user = c.new AND s.conversation = a.conversation AND s.thread_ts = a.thread_ts)
		ELSE a.kind IN (` + readWithPlace + `) AND a.ts <= (SELECT cm.last_read FROM conversation_members AS cm
			WHERE cm.conversation = a.conversation AND cm.user = c.new AND (cm.last_read >= 1000000 * (cm.joined_at + 1)
				AND NOT EXISTS (SELECT 1 FROM messages AS own WHERE own.conversation = cm.conversation AND own.ts = cm.last_read
					AND own.user = cm.user AND own.subtype IN ('channel_join', 'joiner_notification_for_inviter'))
				OR EXISTS (SELECT 1 FROM daily_use AS d WHERE d.user = cm.user AND d.conversation = cm.conversation AND d.viewed = 1
					AND d.day > max(cm.last_read / 1000000, cm.joined_at) / 86400))) END`

// activityBefore are the statements that ready an invited one's items to be
// the person's, before they are (inviteeRow.moves).
func activityBefore(claims string) []string {
	return []string{
		`DELETE FROM activity WHERE id IN (SELECT a.id FROM ` + claims + ` AS c JOIN activity AS a ON a.user = c.old WHERE a.actor = c.new)`,
		`UPDATE activity AS a SET read_at = CAST(unixepoch('subsec') * 1000000 AS INTEGER) FROM ` + claims + ` AS c
	WHERE a.user = c.old AND a.read_at IS NULL AND ` + readBefore,
	}
}

// notLooked says that a person (c.new) hasn't looked at the thread or the
// conversation of an item (a) since it became theirs (c.moved): their place
// in it is as it was, and no later day has them look there.
const notLooked = `CASE WHEN a.thread_ts IS NOT NULL THEN EXISTS (SELECT 1 FROM thread_subscriptions AS s
				WHERE s.user = c.new AND s.conversation = a.conversation AND s.thread_ts = a.thread_ts AND s.updated_at < c.moved)
			ELSE EXISTS (SELECT 1 FROM conversation_members AS cm
				WHERE cm.conversation = a.conversation AND cm.user = c.new AND cm.last_read < 1000000 * c.moved)
				AND NOT EXISTS (SELECT 1 FROM daily_use AS d
					WHERE d.user = c.new AND d.day > c.moved / 86400 AND d.conversation = a.conversation AND d.viewed = 1) END`

// stepInviteesRead puts right what the arrivals of those invited left as they
// came before their items were made theirs as they are now
// (stepInviteesClaimed, as it was first released): what they had read came
// back unread, and a thread they were called into, which they had read since,
// was followed no more. It goes by what the file itself says, and changes
// nothing else:
//
//   - An item older than the person was the invited one's. It is read where the
//     person had read past it before it was theirs, and hasn't looked there
//     since: whoever has looked has read it, and one unread after that was made
//     so by them. Someone who has gone through their list since — an item of
//     these is read, or off the list, where they haven't looked — has the rest
//     as they left it.
//   - A message older than the person that names them, neither edited nor
//     brought over, called on the invited one, who followed its thread. The
//     person, having only read it (threadOnlyRead: they never said), follows
//     it. One who stopped following, or follows, stays as they are.
//
// Nothing in it can fail for what a file holds, so it never keeps one closed:
// it sets two columns, one row for one, that no index holds to be alone, no
// check limits and no other table is named by; a time it can't read is no
// time, which touches nothing. Run again, it finds nothing more.
const stepInviteesRead = `
DROP TABLE IF EXISTS temp.came_invitees;
CREATE TEMP TABLE came_invitees AS SELECT p.pk AS new, p.id AS new_id, p.created_at AS came,
	max(min(iv.accepted_at), ifnull((SELECT CAST(unixepoch(applied_at) AS INTEGER) FROM messenger_schema WHERE version = 153), 0)) AS moved, 0 AS by_hand
	FROM invites AS iv JOIN users AS p ON p.pk = iv.accepted_by
	WHERE iv.invitee IS NOT NULL AND iv.invitee != iv.accepted_by AND iv.accepted_at IS NOT NULL
	GROUP BY p.pk;
UPDATE temp.came_invitees AS c SET by_hand = 1 WHERE EXISTS (SELECT 1 FROM activity AS a
	WHERE a.user = c.new AND a.created_at < 1000000 * c.came AND a.read_at >= 1000000 * c.moved AND ` + notLooked + `);
UPDATE activity AS a SET read_at = CAST(unixepoch('subsec') * 1000000 AS INTEGER) FROM temp.came_invitees AS c
	WHERE c.by_hand = 0 AND a.user = c.new AND a.read_at IS NULL AND a.created_at < 1000000 * c.came AND ` + readBefore + ` AND ` + notLooked + `;
UPDATE thread_subscriptions AS s SET subscribed = 1 FROM temp.came_invitees AS c
	WHERE s.user = c.new AND s.subscribed = 2 AND EXISTS (SELECT 1 FROM messages AS m INDEXED BY messages_thread
		WHERE m.conversation = s.conversation AND m.thread_ts = s.thread_ts AND m.ts < 1000000 * c.came AND m.user IS NOT c.new
			AND m.deleted_at IS NULL AND m.edited_ts IS NULL AND m.import_job IS NULL AND instr(m.text, '<@' || c.new_id || '>') > 0);
DROP TABLE temp.came_invitees;
`
