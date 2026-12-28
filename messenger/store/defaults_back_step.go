package store

// stepDefaultsBack makes the channels every new member comes into so again,
// where saving another setting of theirs took that from them: what a channel's
// rules were kept in was written anew each time, and held that too.
//
// The log says what was chosen: a channel in the last list of a workspace's
// that names it, or one made with the workspace that no list names since, and
// whose rules were changed after. One someone took out of the list is in none
// of it: it stays out. The log says what was given back, by nobody, in a line
// for each workspace; who came in the meantime isn't put into them.
const stepDefaultsBack = `
CREATE TEMP TABLE told AS
	SELECT e.id AS at, json_extract(e.entity, '$.workspace.id') AS place, CASE one.type WHEN 'object' THEN json_extract(one.value, '$.id') ELSE one.value END AS channel, 1 AS made
		FROM audit_events AS e, json_each(e.details, '$.new_value') AS one WHERE e.action = 'pref.enterprise_default_channels'
	UNION ALL SELECT e.id, json_extract(e.entity, '$.workspace.id'), CASE one.type WHEN 'object' THEN json_extract(one.value, '$.id') ELSE one.value END, 0
		FROM audit_events AS e, json_each(e.details, '$.previous_value') AS one WHERE e.action = 'pref.enterprise_default_channels';
CREATE TEMP TABLE chosen AS
	SELECT place, channel, max(at * 2 + made) / 2 AS at, max(at * 2 + made) % 2 AS made FROM told GROUP BY place, channel;
CREATE TEMP TABLE changed AS
	SELECT json_extract(entity, '$.channel.id') AS channel, max(id) AS at FROM audit_events WHERE action = 'channel_posting_pref_changed' GROUP BY 1;
CREATE TEMP TABLE given_back AS
	SELECT c.pk, w.id AS place FROM changed AS r JOIN conversations AS c ON c.id = r.channel
		JOIN conversation_workspaces AS cw ON cw.conversation = c.pk JOIN workspaces AS w ON w.id = cw.workspace
		LEFT JOIN chosen AS t ON t.place = w.id AND t.channel = c.id
	WHERE c.kind = 'public' AND c.is_general = 0 AND c.host_server IS NULL AND c.erased_at IS NULL AND w.deleted_at IS NULL AND json_type(c.prefs, '$.default_for_new') IS NULL
		AND r.at > ifnull(t.at, 0) AND CASE WHEN t.channel IS NULL THEN c.created_at = w.created_at ELSE t.made END;
CREATE TEMP TABLE lists_before AS
	SELECT w.id AS place, w.org, w.name, (SELECT json_group_array(json_object('id', c.id, 'name', c.name) ORDER BY c.name)
		FROM conversations AS c JOIN conversation_workspaces AS cw ON cw.conversation = c.pk
		WHERE cw.workspace = w.id AND c.archived_at IS NULL AND c.is_general = 0 AND json_extract(c.prefs, '$.default_for_new') = 1) AS had
	FROM workspaces AS w WHERE w.id IN (SELECT place FROM given_back);
UPDATE conversations SET prefs = json_set(prefs, '$.default_for_new', 1) WHERE pk IN (SELECT pk FROM given_back);
INSERT INTO audit_events (org, event_id, action, actor, entity, details, created_at)
	SELECT b.org, lower(hex(randomblob(8))), 'pref.enterprise_default_channels', '{"type":"user","user":{"email":"","id":"","name":""}}',
		json_object('type', 'workspace', 'workspace', json_object('id', b.place, 'name', b.name)),
		json_object('previous_value', json(b.had), 'new_value', json((SELECT json_group_array(json_object('id', c.id, 'name', c.name) ORDER BY c.name)
			FROM conversations AS c JOIN conversation_workspaces AS cw ON cw.conversation = c.pk
			WHERE cw.workspace = b.place AND c.archived_at IS NULL AND c.is_general = 0 AND json_extract(c.prefs, '$.default_for_new') = 1)), 'given_before', json('true')), unixepoch()
	FROM lists_before AS b ORDER BY b.place;
DROP TABLE lists_before;
DROP TABLE given_back;
DROP TABLE changed;
DROP TABLE chosen;
DROP TABLE told;
`
