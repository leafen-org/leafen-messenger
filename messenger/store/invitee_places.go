package store

import (
	"errors"
	"strings"
)

// What others gave someone invited, beside what they wrote to them (Claim
// and the mentions ClaimInvitee rewrites): while invited they are a person
// of the workspace by their own ID, so whatever names them holds that ID —
// by their number where a row is theirs, by their ID in the words and
// settings that name them. As they come, each of these is the person's
// (claimInviteePlaces); for those who came before it was so, the same is
// done once for all of them (stepInviteesClaimed). One list says where.

// inviteeRow is a place that holds someone by their number (by their ID,
// where byID): its rows are the person's from then on. Where the table lets
// one such row stand once alone, the person's and the invited one's become
// one, by what the table's own unique index says is the same place — a place
// said wrong here is caught beside it (TestInviteePlacesAsTheFileHasThem),
// and stops nothing: a row that can't stand twice is taken in, never refused.
type inviteeRow struct {
	table, column string
	// same are the columns that, with whose it is, may stand once: the rest of
	// the unique index over column, none where a person has one row alone.
	// once says there is such an index, and where is its own condition, of an
	// index over some of the rows.
	once  bool
	same  []string
	where string
	// Of the rows left beside the person's own (p), gathered is what they say
	// together, by their columns' names, and merge what the person's takes on
	// of it (i), when it does (every time where empty).
	gathered, merge, when string
	byID                  bool
	// arrival is moved only as someone comes, with the canvas's document that
	// names them, rewritten then (not here).
	arrival bool
}

// inviteeRows: a canvas or list given them, a thread they were called into
// and follow — what the person said of it themselves stands —, what their
// activity holds (invitee_activity.go), a list item given them or followed
// for them, a workflow they manage or one waiting on them, a role, a hold,
// an app they help make, a notice kept for after their hours, and the
// canvases that call on them.
var inviteeRows = []inviteeRow{
	{table: "file_access", column: "user", once: true, same: []string{"file"}, where: "user IS NOT NULL",
		gathered: `max(access = 'write') AS writes, max(comments) AS comments`,
		merge:    `access = iif(i.writes, 'write', p.access), comments = max(p.comments, i.comments)`},
	{table: "thread_subscriptions", column: "user", once: true, same: []string{"conversation", "thread_ts"},
		gathered: `min(subscribed) AS subscribed, max(last_read) AS last_read`,
		merge:    `subscribed = iif(p.subscribed = 2, i.subscribed, p.subscribed), last_read = max(p.last_read, i.last_read)`},
	{table: "activity", column: "user", once: true, same: []string{"key"}, where: "key != ''",
		gathered: activityNewest, merge: activityTakes, when: `i.created_at > p.created_at`},
	{table: "list_assignees", column: "user", once: true, same: []string{"item"}},
	{table: "list_item_follows", column: "user", once: true, same: []string{"item"}},
	{table: "workflow_people", column: "user", once: true, same: []string{"workflow"},
		gathered: `max(manages) AS manages`, merge: `manages = max(p.manages, i.manages)`},
	{table: "workflow_runs", column: "waiting_user"},
	{table: "admin_roles", column: "user", once: true, same: []string{"org", "role", "scope"}},
	{table: "legal_hold_custodians", column: "user", once: true, same: []string{"hold"}},
	{table: "app_collaborators", column: "user", once: true, same: []string{"app"}},
	{table: "off_hours_due", column: "user", once: true, gathered: `min(at) AS at`, merge: `at = min(p.at, i.at)`},
	{table: "canvas_mentions", column: "user", once: true, same: []string{"file", "section"}, byID: true, arrival: true},
}

// inviteeWord is where words name someone by their ID: a table's columns,
// those of its rows that can still name them (where), and when a row was
// written, in seconds, where it keeps it (since): their ID stood nowhere
// before they were invited.
type inviteeWord struct {
	table   string
	columns []string
	where   string
	since   string
	// later is a place stepInviteesClaimed doesn't go to: one made after it
	// ran, which held nothing of anyone then, or one stepInviteesNamed goes to.
	later bool
}

// inviteeWords: what a channel says it is for and who may write in it, who an
// app is for, what is yet to be sent — drafts, scheduled messages,
// reminders —, to-dos, settings that list people (VIPs among them), list
// items and their history, a list's views and columns (the person a column
// starts with), workflows and the runs still going, profile fields and file
// comments.
var inviteeWords = []inviteeWord{
	{table: "conversations", columns: []string{"topic", "purpose", "prefs"}, later: true},
	{table: "app_access", columns: []string{"users"}, later: true},
	{table: "admin_app_acl", columns: []string{"users"}, later: true},
	{table: "drafts", columns: []string{"text", "blocks"}, where: "deleted_at IS NULL"},
	{table: "scheduled_messages", columns: []string{"text", "blocks", "attachments"}, where: "sent_ts IS NULL AND deleted_at IS NULL"},
	{table: "todos", columns: []string{"title", "notes"}, since: "updated_at"},
	{table: "reminders", columns: []string{"text"}, where: "deleted_at IS NULL AND completed_at IS NULL"},
	{table: "channel_reminders", columns: []string{"text"}},
	{table: "user_prefs", columns: []string{"value"}},
	{table: "list_items", columns: []string{"cells"}, since: "updated_at"},
	{table: "list_item_changes", columns: []string{"cells"}, since: "at"},
	{table: "list_items_gone", columns: []string{"rows"}, later: true},
	{table: "lists", columns: []string{"views", "columns"}},
	{table: "workflows", columns: []string{"draft", "published"}},
	{table: "workflow_runs", columns: []string{"state"}, where: "status IN ('running', 'waiting')"},
	{table: "profile_values", columns: []string{"value"}},
	{table: "file_comments", columns: []string{"text", "blocks"}},
	{table: "scheduled_comments", columns: []string{"text", "blocks"}, later: true},
}

// moves are the statements that make a place's rows the person's: claims is
// who was invited as whom, a table of an old and a new. What can be the
// person's as it is becomes theirs; what stands beside a row of theirs is
// told to that one (merge) and goes, however many of them there are.
func (row inviteeRow) moves(claims string) []string {
	theirs := row.column + ` IN (SELECT old FROM ` + claims + `)`
	moves := []string{`UPDATE OR IGNORE ` + row.table + ` SET ` + row.column + ` = (SELECT c.new FROM ` + claims + ` AS c WHERE c.old = ` + row.table + `.` + row.column + `)
	WHERE ` + theirs}
	if !row.once {
		return moves
	}
	if row.merge != "" {
		left, match := []string{"c.new AS person"}, "p."+row.column+" = i.person"
		alike := []string{"c.new"}
		for _, column := range row.same {
			left, alike = append(left, "l."+column), append(alike, "l."+column)
			match += " AND p." + column + " = i." + column
		}
		some := ""
		if row.where != "" {
			some, match = " WHERE l."+row.where, match+" AND p."+row.where
		}
		if row.when != "" {
			match += " AND " + row.when
		}
		moves = append(moves, `UPDATE `+row.table+` AS p SET `+row.merge+`
	FROM (SELECT `+strings.Join(left, ", ")+`, `+row.gathered+` FROM `+claims+` AS c JOIN `+row.table+` AS l ON l.`+row.column+` = c.old`+some+`
		GROUP BY `+strings.Join(alike, ", ")+`) AS i
	WHERE `+match)
	}
	return append(moves, `DELETE FROM `+row.table+` WHERE `+theirs)
}

// oneClaim is a claim of one invited person (?1) by the person (?2).
const oneClaim = `(SELECT ?1 AS old, ?2 AS new)`

// claim rewrites one invited person's ID (?1) as the person's (?2), in
// what was written since they were invited (?3).
func (word inviteeWord) claim() string {
	set, named := []string{}, []string{}
	for _, column := range word.columns {
		set = append(set, column+` = replace(`+column+`, ?1, ?2)`)
		named = append(named, `instr(`+column+`, ?1) > 0`)
	}
	where := ""
	if word.where != "" {
		where = word.where + " AND "
	}
	if word.since != "" {
		where += word.since + " >= ?3 AND "
	}
	return `UPDATE ` + word.table + ` SET ` + strings.Join(set, ", ") + ` WHERE ` + where + `(` + strings.Join(named, " OR ") + `)`
}

// anyoneNamed is how words that name someone made here look: a U and fifteen
// letters and digits of an ID. Where a table is long, most of its rows name
// nobody, and are passed over by that alone.
var anyoneNamed = `'*U` + strings.Repeat(`[0-9A-Z]`, 15) + `*'`

// backfill rewrites the IDs of everyone in claimed_invitees, one after
// another in the same words, each of those they name alone.
func (word inviteeWord) backfill() string {
	set, named, looks := []string{}, []string{}, []string{}
	for _, column := range word.columns {
		at := word.table + "." + column
		set = append(set, column+` = (WITH RECURSIVE r(n, w) AS (SELECT 0, `+at+`
		UNION ALL SELECT c.n, replace(r.w, c.old_id, c.new_id) FROM r CROSS JOIN temp.claimed_invitees AS c
			ON c.n = (SELECT min(l.n) FROM temp.claimed_invitees AS l WHERE l.n > r.n AND instr(r.w, l.old_id) > 0))
		SELECT w FROM r ORDER BY n DESC LIMIT 1)`)
		named = append(named, `instr(`+at+`, c.old_id) > 0`)
		looks = append(looks, at+` GLOB `+anyoneNamed)
	}
	where := ""
	if word.where != "" {
		where = word.where + " AND "
	}
	since := ""
	if word.since != "" {
		since = ` AND ` + word.table + `.` + word.since + ` >= c.since`
	}
	return `UPDATE ` + word.table + ` SET ` + strings.Join(set, ",\n\t") + `
	WHERE ` + where + `(` + strings.Join(looks, " OR ") + `) AND EXISTS (SELECT 1 FROM temp.claimed_invitees AS c WHERE (` + strings.Join(named, " OR ") + `)` + since + `);` + "\n"
}

// everyClaim is who came by an invitation before, everyone together, as
// claimedInvitees gathers them.
const everyClaim = `temp.claimed_invitees`

const claimedInvitees = `DROP TABLE IF EXISTS temp.claimed_invitees;
CREATE TEMP TABLE claimed_invitees AS SELECT row_number() OVER (ORDER BY iv.invitee) AS n, iv.invitee AS old, iv.accepted_by AS new,
	o.id AS old_id, p.id AS new_id, o.created_at AS since
	FROM invites AS iv JOIN users AS o ON o.pk = iv.invitee JOIN users AS p ON p.pk = iv.accepted_by
	WHERE iv.invitee IS NOT NULL AND iv.accepted_by IS NOT NULL AND iv.invitee != iv.accepted_by AND o.id != '' AND p.id != '';
`

// stepInviteesClaimed gives those who came by an invitation before an
// arrival gave them all of it what still named the invited one, as
// claimInviteePlaces does as one comes: each place once, everyone in it
// together. Where both stand in one place they become one, and a second
// run finds nothing to do. A canvas's document keeps the ID it was written
// with: its words are rewritten only as one comes.
//
// As it was first released it stopped on a file where someone had been
// written to in the same direct message before they came and after, and left
// the file at the step before with the messenger closed. Those files go on
// from here, so it is this step that had to change: one that got through it
// had none of those, and what it did there unlike this is put right by
// stepInviteesRead.
var stepInviteesClaimed = func() string {
	sql := claimedInvitees
	for _, first := range activityBefore(everyClaim) {
		sql += first + ";\n"
	}
	for _, row := range inviteeRows {
		if row.arrival {
			continue
		}
		for _, move := range row.moves(everyClaim) {
			sql += move + ";\n"
		}
	}
	for _, word := range inviteeWords {
		if !word.later {
			sql += word.backfill()
		}
	}
	return sql + "DROP TABLE temp.claimed_invitees;\n"
}()

// claimInviteePlaces gives the person (to, by their ID) what names someone
// invited (from) beside what they wrote to them, and answers the canvases
// that call on them, by their IDs: a canvas's words are its shared
// document's, rewritten as it is edited (not here).
func (w *Writer) claimInviteePlaces(invitee, person int64, from, to string, since int64) ([]string, error) {
	// An ID is made whole and never a part of another's: the words name them
	// by it alone.
	if from == "" || to == "" {
		return nil, errors.New("messenger: an invited person without an ID")
	}
	canvases, err := w.texts(`SELECT DISTINCT f.id FROM canvas_mentions AS m JOIN files AS f ON f.pk = m.file WHERE m.user = ?`, from)
	if err != nil {
		return nil, err
	}
	for _, first := range activityBefore(oneClaim) {
		if _, err := w.exec(first, invitee, person); err != nil {
			return nil, err
		}
	}
	for _, row := range inviteeRows {
		old, now := any(invitee), any(person)
		if row.byID {
			old, now = from, to
		}
		for _, move := range row.moves(oneClaim) {
			if _, err := w.exec(move, old, now); err != nil {
				return nil, err
			}
		}
	}
	for _, word := range inviteeWords {
		args := []any{from, to}
		if word.since != "" {
			args = append(args, since)
		}
		if _, err := w.exec(word.claim(), args...); err != nil {
			return nil, err
		}
	}
	return canvases, nil
}
