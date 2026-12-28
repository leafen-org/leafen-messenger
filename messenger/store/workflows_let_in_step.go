package store

// stepWorkflowsLetIn names among those who post in a channel kept to some the
// workflows that wrote there already: a workflow wrote wherever its publisher
// could read, whoever posting was kept to, and goes by the channel's rules from
// now on. What they may stays as it was, said where who manages the channel
// reads it and takes them out again.
//
// Only what goes on: a workflow that is published, by someone still in its
// workspace — an app's by its app —, and of a private channel, where they are in
// it. It writes where its steps say (or those of a run of it still under way):
// a channel named, the ones it is started in where it goes back there, and,
// where the channel or the message comes of its values, those it wrote in. What
// answers in threads is named among those who answer there, where that is kept
// to some too. A channel another server keeps goes by its host's rules. The log
// says what was done, by nobody, once for each channel. What a step shows to who
// its run is with alone is written in no channel.
const stepWorkflowsLetIn = workflowsToLetIn + workflowsNamed

// stepWorkflowsLetInAgain does it once more, for those published or kept from a
// channel since: a workflow wrote there also where whoever published it may, and
// goes by its bot alone from now on. Only one that writes there by that now is
// named. One who manages the channel took out isn't: it was named there as the
// log has it, and what the log has next kept the channel to some without it.
const stepWorkflowsLetInAgain = workflowsToLetIn + `
DELETE FROM let_in WHERE NOT EXISTS (
	SELECT 1 FROM users AS b JOIN workflows AS w ON w.bot = b.pk AND w.app = '' JOIN users AS p ON p.pk = w.published_by
		JOIN workspace_members AS wm ON wm.workspace = w.workspace AND wm.user = p.pk JOIN conversations AS c ON c.pk = let_in.conversation
		LEFT JOIN org_members AS om ON om.org = w.org AND om.user = p.pk AND om.deactivated_at IS NULL
		JOIN (SELECT CASE let_in.answers WHEN 1 THEN '$.can_thread' ELSE '$.who_can_post' END AS rule) AS r
	WHERE b.id = let_in.named AND (
		EXISTS (SELECT 1 FROM json_each(c.prefs, r.rule || '.user') AS u WHERE u.value = p.id)
		OR EXISTS (SELECT 1 FROM json_each(c.prefs, r.rule || '.subteam') AS s JOIN usergroups AS g ON g.id = s.value AND g.org = w.org AND (g.disabled_at IS NULL OR g.company_group IS NOT NULL)
			JOIN usergroup_users AS gu ON gu.usergroup = g.id AND gu.user = p.pk)
		OR wm.role NOT IN ('multi_channel_guest', 'single_channel_guest') AND EXISTS (SELECT 1 FROM json_each(c.prefs, r.rule || '.type') AS k
			WHERE k.value = 'ra' OR k.value IN ('admin', 'org_admin') AND (wm.role IN ('primary_owner', 'owner', 'admin') OR om.role IN ('primary_owner', 'owner', 'admin')))));
CREATE TEMP TABLE told_of AS
	SELECT e.id, c.pk AS conversation, e.details FROM audit_events AS e CROSS JOIN conversations AS c ON c.id = json_extract(e.entity, '$.channel.id') AND c.org = e.org
	WHERE e.org IN (SELECT org FROM kept_channels) AND e.action = 'channel_posting_pref_changed' AND c.pk IN (SELECT conversation FROM let_in) AND json_valid(e.details);
DELETE FROM let_in WHERE 'object' = (
	SELECT json_type(n.details, CASE let_in.answers WHEN 1 THEN '$.prefs.can_thread' ELSE '$.prefs.who_can_post' END) FROM told_of AS n
	WHERE n.conversation = let_in.conversation AND n.id > (
		SELECT max(t.id) FROM told_of AS t, json_each(t.details, CASE let_in.answers WHEN 1 THEN '$.prefs.can_thread.user' ELSE '$.prefs.who_can_post.user' END) AS had
		WHERE t.conversation = let_in.conversation AND had.value = let_in.named)
	ORDER BY n.id LIMIT 1);
DROP TABLE told_of;
` + workflowsNamed

// workflowsToLetIn finds them, as let_in: a channel, whether in its threads, and
// the workflow's bot, not among those its rules name.
const workflowsToLetIn = `
CREATE TEMP TABLE kept_channels AS
	SELECT pk, id, org, kind, ifnull(name, '') AS name, json_type(prefs, '$.who_can_post') = 'object' AS posts, json_type(prefs, '$.can_thread') = 'object' AS answers
	FROM conversations WHERE kind IN ('public', 'private') AND host_server IS NULL AND erased_at IS NULL AND json_valid(prefs)
		AND (json_type(prefs, '$.who_can_post') = 'object' OR json_type(prefs, '$.can_thread') = 'object');
CREATE TEMP TABLE going AS
	SELECT w.id, w.org, w.bot, u.id AS named, w.app, w.published, CASE w.app WHEN '' THEN w.published_by ELSE w.bot END AS reader
	FROM workflows AS w JOIN users AS u ON u.pk = w.bot
	WHERE w.published IS NOT NULL AND w.deleted_at IS NULL AND json_valid(w.published) AND w.org IN (SELECT org FROM kept_channels)
		AND (w.app != '' OR EXISTS (SELECT 1 FROM workspace_members AS wm JOIN users AS p ON p.pk = wm.user
			WHERE wm.workspace = w.workspace AND wm.user = w.published_by AND wm.left_at IS NULL AND p.deactivated_at IS NULL));
CREATE TEMP TABLE going_as AS
	SELECT id AS workflow, published AS doc FROM going
	UNION SELECT r.workflow, json_extract(r.state, '$.definition') FROM workflow_runs AS r JOIN going AS w ON w.id = r.workflow
		WHERE r.status IN ('running', 'waiting') AND json_valid(r.state) AND json_type(r.state, '$.definition') = 'object';
-- What of them writes, and where: a channel's ID, or the value it comes of.
CREATE TEMP TABLE writes AS
	SELECT d.workflow, d.doc, json_extract(s.value, '$.id') AS step, json_extract(s.value, '$.type') IN ('reply', 'canvas_reply', 'slack:reply_in_thread', 'slack:share_canvas_in_thread') AS answers,
		trim(ifnull(CASE json_extract(s.value, '$.type') WHEN 'send_channel' THEN json_extract(s.value, '$.inputs.channel') WHEN 'send_ephemeral' THEN json_extract(s.value, '$.inputs.channel')
			WHEN 'reply' THEN json_extract(s.value, '$.inputs.to') WHEN 'canvas_reply' THEN json_extract(s.value, '$.inputs.to')
			WHEN 'slack:send_message' THEN json_extract(s.value, '$.inputs.channel_id') END, '')) AS place
	FROM going_as AS d, json_tree(d.doc) AS s
	WHERE s.type = 'object' AND json_type(s.value, '$.id') = 'text' AND json_extract(s.value, '$.type') IN ('send_channel', 'send_ephemeral', 'reply', 'canvas_reply', 'slack:send_message',
		'slack:share_canvas', 'slack:reply_in_thread', 'slack:share_canvas_in_thread')
		AND (json_extract(s.value, '$.type') != 'send_ephemeral' OR EXISTS (SELECT 1 FROM json_each(s.value, '$.inputs.users') AS u
			WHERE trim(u.value) NOT LIKE '{{%.user}}' OR trim(u.value) = '{{trigger.user}}' AND json_extract(d.doc, '$.trigger.type') = 'webhook'));
CREATE TEMP TABLE let_in AS
	SELECT DISTINCT at.conversation, at.answers, w.named FROM (
		SELECT s.workflow, s.answers, c.pk AS conversation FROM writes AS s JOIN kept_channels AS c ON c.id = s.place
		UNION SELECT s.workflow, s.answers, c.pk FROM writes AS s JOIN json_each(s.doc, '$.trigger.channels') AS t JOIN kept_channels AS c ON c.id = t.value
			WHERE s.place IN ('{{trigger.channel}}', '{{trigger.message}}')
		UNION SELECT s.workflow, s.answers, c.pk FROM writes AS s JOIN writes AS p ON p.workflow = s.workflow AND p.doc = s.doc AND s.place = '{{' || p.step || '.message}}'
			JOIN kept_channels AS c ON c.id = p.place
		UNION SELECT s.workflow, s.answers, c.pk FROM (SELECT DISTINCT workflow, answers FROM writes WHERE place = '' OR place LIKE '%{{%') AS s
			JOIN going AS w ON w.id = s.workflow JOIN kept_channels AS c ON c.org = w.org
			WHERE EXISTS (SELECT 1 FROM messages AS m WHERE m.user = w.bot AND m.conversation = c.pk AND m.bot = w.id AND m.deleted_at IS NULL AND (m.thread_ts IS NOT NULL AND m.thread_ts != m.ts) = s.answers)
	) AS at JOIN going AS w ON w.id = at.workflow JOIN kept_channels AS c ON c.pk = at.conversation AND c.org = w.org
	WHERE CASE at.answers WHEN 1 THEN c.answers ELSE c.posts END
		AND (c.kind = 'public' OR EXISTS (SELECT 1 FROM conversation_members AS cm WHERE cm.conversation = c.pk AND cm.user = w.reader));
DELETE FROM let_in WHERE named IN (SELECT had.value
	FROM conversations AS c, json_each(c.prefs, CASE let_in.answers WHEN 1 THEN '$.can_thread.user' ELSE '$.who_can_post.user' END) AS had WHERE c.pk = let_in.conversation);
`

// workflowsNamed names them there, and says so in the log.
const workflowsNamed = `
UPDATE conversations SET prefs = json_set(prefs, '$.who_can_post.user', json((SELECT json_group_array(named) FROM (
		SELECT value AS named, 0 AS new, key AS at FROM json_each(conversations.prefs, '$.who_can_post.user')
		UNION ALL SELECT named, 1, named FROM let_in WHERE conversation = conversations.pk AND NOT answers ORDER BY 2, 3))))
	WHERE pk IN (SELECT conversation FROM let_in WHERE NOT answers);
UPDATE conversations SET prefs = json_set(prefs, '$.can_thread.user', json((SELECT json_group_array(named) FROM (
		SELECT value AS named, 0 AS new, key AS at FROM json_each(conversations.prefs, '$.can_thread.user')
		UNION ALL SELECT named, 1, named FROM let_in WHERE conversation = conversations.pk AND answers ORDER BY 2, 3))))
	WHERE pk IN (SELECT conversation FROM let_in WHERE answers);
INSERT INTO audit_events (org, event_id, action, actor, entity, details, created_at)
	SELECT k.org, lower(hex(randomblob(8))), 'channel_posting_pref_changed', '{"type":"user","user":{"email":"","id":"","name":""}}',
		json_object('type', 'channel', 'channel', json_object('id', k.id, 'name', k.name, 'privacy', k.kind)),
		json_object('prefs', json(c.prefs), 'given_before', json('true')), unixepoch()
	FROM kept_channels AS k JOIN conversations AS c ON c.pk = k.pk WHERE k.pk IN (SELECT conversation FROM let_in) ORDER BY k.pk;
DROP TABLE let_in;
DROP TABLE writes;
DROP TABLE going_as;
DROP TABLE going;
DROP TABLE kept_channels;
`
