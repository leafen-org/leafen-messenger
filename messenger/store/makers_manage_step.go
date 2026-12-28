package store

// stepMakersManage has whoever made a channel that was brought here — by an
// export, or as a channel elsewhere was joined to a new one here — manage it,
// as whoever makes one here does: neither had them do so. Only where nobody
// manages it, and its maker is in it now: someone of its organization with an
// account, no guest, who isn't known to have left it here — by a line in it,
// which a public channel has none of, or by the audit log, which noted it only
// of late. Where a manager of it was taken out since it came, that was meant,
// and it stays without. The first imports didn't note what they made: a channel
// of theirs has the ID it had there, by what the import notes of it, and no
// workspace here is where it came from. The log says what was done, by nobody.
const stepMakersManage = `
CREATE TEMP TABLE makers AS
	SELECT c.pk AS conversation, c.org, c.id, c.kind, ifnull(c.name, '') AS name, c.created_by AS user, u.id AS person,
		(SELECT j.created_at FROM import_jobs AS j WHERE j.id = c.import_job) AS came
	FROM conversations AS c JOIN users AS u ON u.pk = c.created_by
	JOIN conversation_members AS cm ON cm.conversation = c.pk AND cm.user = c.created_by
	WHERE c.kind IN ('public', 'private') AND c.erased_at IS NULL AND u.account_id IS NOT NULL AND u.deactivated_at IS NULL
		AND (c.import_job IS NOT NULL
			OR EXISTS (SELECT 1 FROM import_id_map AS m WHERE m.target_kind = 'conversation' AND m.target_id = c.id AND m.source_id = c.id AND m.first_job IS NOT NULL
				AND NOT EXISTS (SELECT 1 FROM workspaces AS own WHERE own.id = m.source_team))
			OR EXISTS (SELECT 1 FROM bridges AS b WHERE b.conversation = c.pk AND b.created_by = c.created_by AND b.created_at BETWEEN c.created_at - 2 AND c.created_at + 2))
		AND NOT EXISTS (SELECT 1 FROM conversation_members AS has WHERE has.conversation = c.pk AND has.channel_manager = 1)
		AND EXISTS (SELECT 1 FROM workspace_members AS wm JOIN workspaces AS ws ON ws.id = wm.workspace AND ws.org = c.org
			WHERE wm.user = c.created_by AND wm.left_at IS NULL AND wm.role NOT IN ('multi_channel_guest', 'single_channel_guest'))
		AND NOT EXISTS (SELECT 1 FROM messages AS said WHERE said.conversation = c.pk AND said.subtype IN ('channel_join', 'channel_leave') AND said.deleted_at IS NULL
			AND +said.subtype = 'channel_leave' AND said.user = c.created_by AND said.import_job IS NULL
			AND said.ts >= 1000000 * ifnull((SELECT min(j.created_at) FROM import_jobs AS j WHERE j.id = c.import_job
				OR j.id IN (SELECT m.first_job FROM import_id_map AS m WHERE m.target_kind = 'conversation' AND m.target_id = c.id)), 0));
DELETE FROM makers WHERE conversation IN (SELECT m.conversation FROM audit_events AS a CROSS JOIN makers AS m
	WHERE a.org IN (SELECT org FROM makers) AND a.action IN ('role_removed', 'user_channel_leave')
		AND json_valid(a.actor) AND json_valid(a.entity) AND json_valid(a.details)
		AND m.org = a.org AND a.created_at >= ifnull(m.came, 0) AND (a.action = 'role_removed' OR json_extract(a.actor, '$.user.id') = m.person)
		AND m.id = CASE a.action WHEN 'role_removed' THEN json_extract(a.details, '$.channel.id') ELSE json_extract(a.entity, '$.channel.id') END);
UPDATE conversation_members SET channel_manager = 1, manager_since = unixepoch() WHERE (conversation, user) IN (SELECT conversation, user FROM makers);
INSERT INTO audit_events (org, event_id, action, actor, entity, details, created_at)
	SELECT m.org, lower(hex(randomblob(8))), 'role_assigned', '{"type":"user","user":{"email":"","id":"","name":""}}',
		json_object('type', 'user', 'user', json_object('email', ifnull(p.email, ''), 'id', u.id, 'name', coalesce(nullif(trim(p.display_name), ''), nullif(p.real_name, ''), u.tomb_name, ''))),
		json_object('role', 'channel_manager', 'channel', json_object('id', m.id, 'name', m.name, 'privacy', m.kind), 'given_before', json('true')), unixepoch()
	FROM makers AS m JOIN users AS u ON u.pk = m.user LEFT JOIN profiles AS p ON p.user = m.user AND p.org = m.org ORDER BY m.conversation;
DROP TABLE makers;
`
