package store

import "strings"

// A guest is where they are let into alone, by a workspace each time: the one
// that made them its guest of a channel, or whose people had them come into it. A
// row of conversation_members says which did (let_in), so whoever is a guest of
// more than one workspace, or of one and a member of another, leaves with each what
// that one gave them and nothing else (leftBehind), and each says of its own alone
// (thereBy). A member comes into a channel by being one, and nothing is noted of it.
// Where one was let in by nobody knows which, it is told by what the person was in
// the workspace they leave (wasMember).

// stepLetIn keeps the workspaces that let a guest into a channel, by their IDs with
// a space between. Of who was in one before nobody noted by which ("?"): only that
// whoever is a guest of every workspace of theirs that has it was let in, where a
// member of one may be there by that alone. (A step's SQL never changes.)
const stepLetIn = `
ALTER TABLE conversation_members ADD COLUMN let_in TEXT NOT NULL DEFAULT '';
ALTER TABLE conversation_members_aside ADD COLUMN let_in TEXT NOT NULL DEFAULT '';
CREATE TEMP TABLE let_in_before AS
	SELECT cm.conversation, cm.user FROM workspace_members AS wm JOIN workspaces AS w ON w.id = wm.workspace AND w.deleted_at IS NULL
	JOIN conversation_members AS cm ON cm.user = wm.user
	JOIN conversations AS c ON c.pk = cm.conversation AND c.org = w.org AND c.kind IN ('public', 'private')
	WHERE wm.left_at IS NULL AND wm.user IN (SELECT user FROM workspace_members WHERE left_at IS NULL AND role IN ('multi_channel_guest', 'single_channel_guest'))
		AND (c.org_wide = 1 OR EXISTS (SELECT 1 FROM conversation_workspaces WHERE conversation = c.pk AND workspace = wm.workspace))
	GROUP BY cm.conversation, cm.user HAVING max(wm.role NOT IN ('multi_channel_guest', 'single_channel_guest')) = 0;
UPDATE conversation_members SET let_in = '?' WHERE (conversation, user) IN (SELECT conversation, user FROM let_in_before);
DROP TABLE let_in_before;
UPDATE conversation_members_aside SET let_in = '?' WHERE EXISTS (SELECT 1 FROM workspace_members AS wm
	WHERE wm.workspace = conversation_members_aside.workspace AND wm.user = conversation_members_aside.user AND wm.role IN ('multi_channel_guest', 'single_channel_guest'));
`

// unknownBy says of someone's row at cm that nobody noted who let them in.
const unknownBy = `(cm.let_in = '' OR instr(' ' || cm.let_in || ' ', ' ? ') > 0)`

// letBy says of someone's row at cm that a workspace let them in, as SQL.
func letBy(workspace string) string {
	return `instr(' ' || cm.let_in || ' ', ' ' || ` + workspace + ` || ' ') > 0`
}

// guestIn says of someone's row at cm that they are a guest of a workspace that has
// its channel.
func guestIn(workspace string) string {
	return `EXISTS (SELECT 1 FROM workspace_members WHERE workspace = ` + workspace + ` AND user = cm.user AND left_at IS NULL AND role IN ` + guestRoles + `)
		AND EXISTS (SELECT 1 FROM conversations AS c WHERE c.pk = cm.conversation AND c.kind IN ('public', 'private') AND c.org = (SELECT org FROM workspaces WHERE id = ` + workspace + `)
			AND (c.org_wide = 1 OR EXISTS (SELECT 1 FROM conversation_workspaces WHERE conversation = c.pk AND workspace = ` + workspace + `)))`
}

// noteLetIn and forgetLetIn have the rows at cm say, and no more say, that the
// workspace at ?1 let them in.
const (
	noteLetIn   = `UPDATE conversation_members AS cm SET let_in = trim(cm.let_in || ' ' || ?1)`
	forgetLetIn = `UPDATE conversation_members AS cm SET let_in = trim(replace(' ' || cm.let_in || ' ', ' ' || ?1 || ' ', ' '))`
)

// LetIn notes that a workspace someone is a guest of let them into some channels of
// its they are in; of anyone else, nothing.
func (w *Writer) LetIn(workspace string, user int64, channels ...int64) error {
	for _, channel := range channels {
		if _, err := w.exec(noteLetIn+` WHERE cm.conversation = ?2 AND cm.user = ?3 AND NOT `+letBy("?1")+` AND `+guestIn("?1"), workspace, channel, user); err != nil {
			return err
		}
	}
	return nil
}

// LetInHere is LetIn of every guest of a workspace who is in a channel.
func (w *Writer) LetInHere(workspace string, channel int64) error {
	_, err := w.exec(noteLetIn+` WHERE cm.conversation = ?2 AND NOT `+letBy("?1")+` AND `+guestIn("?1"), workspace, channel)
	return err
}

// LetInAs has those of a channel (from) who are in another that takes its place (to)
// be let into that by whoever let them into it.
func (w *Writer) LetInAs(from, to int64) error {
	_, err := w.exec(`UPDATE conversation_members AS cm SET let_in = was.let_in FROM conversation_members AS was
		WHERE was.conversation = ?1 AND was.user = cm.user AND cm.conversation = ?2`, from, to)
	return err
}

// takesBack has a workspace have let someone into none of its channels but some, and
// says whether it had let them into another.
func (w *Writer) takesBack(workspace string, user int64, but string) (bool, error) {
	result, err := w.exec(forgetLetIn+` WHERE cm.user = ?2 AND `+letBy("?1")+` AND cm.conversation NOT IN (SELECT value FROM json_each(?3))`, workspace, user, but)
	if err != nil {
		return false, err
	}
	took, err := result.RowsAffected()
	return took > 0, err
}

// claimLetIn has someone be let into a channel by whoever let one they are now
// (imported) into it, as a table keeps that one's row.
func (w *Writer) claimLetIn(table string, conversation, imported, person int64) error {
	var by string
	if err := w.row(`SELECT let_in FROM `+table+` WHERE conversation = ? AND user = ?`, conversation, imported).Scan(&by); err != nil {
		return err
	}
	for _, workspace := range strings.Fields(by) {
		if _, err := w.exec(noteLetIn+` WHERE cm.conversation = ?2 AND cm.user = ?3 AND NOT `+letBy("?1"), workspace, conversation, person); err != nil {
			return err
		}
	}
	return nil
}
