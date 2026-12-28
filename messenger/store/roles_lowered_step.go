package store

// stepLoweredRoles gives those who were made an administrator or a member of
// their workspace, and stayed what they were in its organization, the role they
// were given: the answer and the audit log said they had it (SetRole). Only
// whoever the log says it of, as the last word of their role, and no lower than
// it says: an organization that never had another workspace, as the log names
// none; a role there that is still that one; and nobody who handed the ownership
// on since. A higher role that came another way — of a workspace made and
// deleted since — nobody took from them, and it stays. Nor is anybody's lowered
// where no primary owner is left. The log says what was done, by nobody.
const stepLoweredRoles = `
CREATE TEMP TABLE lowered_roles AS
	SELECT om.org, om.user, u.id AS named, wm.workspace, om.role AS was, wm.role AS role
	FROM org_members AS om JOIN users AS u ON u.pk = om.user
	JOIN workspaces AS ws ON ws.org = om.org AND ws.deleted_at IS NULL
	JOIN workspace_members AS wm ON wm.workspace = ws.id AND wm.user = om.user
	WHERE om.deactivated_at IS NULL AND (om.role = 'owner' AND wm.role IN ('admin', 'member') OR om.role = 'admin' AND wm.role = 'member')
		AND (SELECT count(*) FROM workspaces WHERE org = om.org) = 1
		AND EXISTS (SELECT 1 FROM org_members AS head JOIN workspace_members AS top ON top.user = head.user AND top.workspace = ws.id AND top.role = 'primary_owner' AND top.left_at IS NULL
			JOIN users AS hu ON hu.pk = head.user AND hu.deactivated_at IS NULL
			WHERE head.org = om.org AND head.role = 'primary_owner' AND head.deactivated_at IS NULL AND head.user != om.user);
-- What the log says of their roles alone, however long it is.
CREATE TEMP TABLE role_words AS
	SELECT e.id, e.org, e.action, json_extract(e.entity, '$.user.id') AS user, json_extract(e.actor, '$.user.id') AS by, json_extract(e.details, '$.previous_owner.id') AS giver
	FROM audit_events AS e
	WHERE EXISTS (SELECT 1 FROM lowered_roles) AND e.org IN (SELECT org FROM lowered_roles)
		AND e.action IN ('role_change_to_owner', 'role_change_to_admin', 'role_change_to_user', 'role_change_to_guest', 'owner_transferred')
		AND json_valid(e.entity) AND json_valid(e.actor) AND json_valid(e.details)
		AND (e.action = 'owner_transferred' OR json_extract(e.entity, '$.user.id') IN (SELECT named FROM lowered_roles));
DELETE FROM lowered_roles WHERE ifnull((SELECT said.action FROM role_words AS said WHERE said.org = lowered_roles.org AND said.user = lowered_roles.named ORDER BY said.id DESC LIMIT 1), '')
		!= CASE role WHEN 'admin' THEN 'role_change_to_admin' ELSE 'role_change_to_user' END
	OR EXISTS (SELECT 1 FROM role_words AS handed WHERE handed.org = lowered_roles.org AND handed.action = 'owner_transferred' AND lowered_roles.named IN (handed.by, handed.giver)
		AND handed.id > (SELECT max(said.id) FROM role_words AS said WHERE said.org = lowered_roles.org AND said.user = lowered_roles.named));
UPDATE org_members SET role = (SELECT l.role FROM lowered_roles AS l WHERE l.org = org_members.org AND l.user = org_members.user)
	WHERE EXISTS (SELECT 1 FROM lowered_roles AS l WHERE l.org = org_members.org AND l.user = org_members.user);
-- @admins and @owners follow the roles.
DELETE FROM usergroup_users WHERE EXISTS (SELECT 1 FROM lowered_roles AS l
	JOIN workspace_settings AS s ON s.workspace = l.workspace AND s.key = 'role_groups' AND json_valid(s.value)
	WHERE l.user = usergroup_users.user AND (usergroup_users.usergroup = json_extract(s.value, '$.owners')
		OR l.role = 'member' AND usergroup_users.usergroup = json_extract(s.value, '$.admins')));
INSERT INTO audit_events (org, event_id, action, actor, entity, details, created_at)
	SELECT l.org, lower(hex(randomblob(8))), CASE l.role WHEN 'admin' THEN 'role_change_to_admin' ELSE 'role_change_to_user' END,
		'{"type":"user","user":{"email":"","id":"","name":""}}',
		json_object('type', 'user', 'user', json_object('email', ifnull(p.email, ''), 'id', l.named, 'name', coalesce(nullif(trim(p.display_name), ''), nullif(p.real_name, ''), u.tomb_name, ''))),
		json_object('previous_role', l.was, 'given_before', json('true')), unixepoch()
	FROM lowered_roles AS l JOIN users AS u ON u.pk = l.user LEFT JOIN profiles AS p ON p.user = l.user AND p.org = l.org ORDER BY l.user;
DROP TABLE lowered_roles;
DROP TABLE role_words;
`
