package store

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"time"
)

// A run that waits for a press of the buttons of a message waits no more once
// nobody can press them: their message deleted — each of them, where it went to
// several people —, by whoever, a channel's retention or an import undone, or
// the channel it is in deleted whole.

// stepRunsOfPresses keeps which run a button's press split each off, and how
// often a run's buttons were pressed. One split off before began when the one it
// is of did, by the same starter; one that ended long enough ago to be forgotten
// leaves those split off it as runs of their own.
const stepRunsOfPresses = `
ALTER TABLE workflow_runs ADD COLUMN source TEXT;
ALTER TABLE workflow_runs ADD COLUMN clicks INTEGER NOT NULL DEFAULT 0;
CREATE TEMP TABLE pressed_off AS
	SELECT id, workflow, started_how, started_at, json_extract(state, '$.began') AS began, ifnull(json_extract(state, '$.starter'), '') AS starter
	FROM workflow_runs WHERE json_valid(state) AND ifnull(json_extract(state, '$.began'), 0) != 0;
UPDATE workflow_runs SET source = (SELECT s.id FROM pressed_off AS p JOIN workflow_runs AS s ON s.workflow = p.workflow AND s.started_at = p.began
		WHERE p.id = workflow_runs.id AND s.id != p.id AND s.started_how = p.started_how AND json_valid(s.state)
			AND ifnull(json_extract(s.state, '$.began'), 0) = 0 AND ifnull(json_extract(s.state, '$.starter'), '') = p.starter ORDER BY s.id LIMIT 1)
	WHERE id IN (SELECT id FROM pressed_off);
DROP TABLE pressed_off;
CREATE INDEX workflow_runs_source ON workflow_runs(source, started_at) WHERE source IS NOT NULL;
CREATE INDEX workflow_runs_starts ON workflow_runs(workflow, started_at) WHERE source IS NULL;
CREATE TEMP TABLE presses AS
	SELECT ifnull(r.source, r.id) AS run FROM workflow_runs AS r, json_each(CASE WHEN json_valid(r.state) THEN r.state ELSE '{}' END, '$.log') AS l
	WHERE ifnull(json_extract(l.value, '$.pressed'), '') != '' AND (r.source IS NULL OR json_extract(l.value, '$.pressed_at') >= r.started_at);
UPDATE workflow_runs SET clicks = (SELECT count(*) FROM presses WHERE run = workflow_runs.id) WHERE id IN (SELECT run FROM presses);
DROP TABLE presses;
`

// buttonValue is what a workflow's button says as it is pressed: its run, the
// step it waits at and which button it is.
var buttonValue = regexp.MustCompile(`"value":"(Wx[0-9A-Za-z]+)\|([^|"\\]+)\|`)

// waitsAt is a run and the step it waits at for a press, none for "".
type waitsAt struct{ run, step string }

// buttonsAt is whose buttons a message has.
func (w *Writer) buttonsAt(conversation, ts int64) (waitsAt, error) {
	var blocks string
	err := w.row(`SELECT blocks FROM messages WHERE conversation = ? AND ts = ? AND deleted_at IS NULL AND bot IS NOT NULL AND blocks IS NOT NULL`, conversation, ts).Scan(&blocks)
	if errors.Is(err, sql.ErrNoRows) {
		return waitsAt{}, nil
	}
	found := buttonValue.FindStringSubmatch(blocks)
	if err != nil || found == nil {
		return waitsAt{}, err
	}
	return waitsAt{found[1], found[2]}, nil
}

// endWithout ends the run that waited for a button of a message just deleted,
// where that was the last of the messages it stood in.
func (w *Writer) endWithout(buttons waitsAt, at time.Time) error {
	if buttons.run == "" {
		return nil
	}
	_, err := w.exec(endUnstood+` AND id = ? AND waiting_for = ?`, at.Unix(), buttons.run, buttons.step)
	return err
}

// endWithin ends the runs that waited for a button in a channel just deleted
// whole, as endWithout does.
func (w *Writer) endWithin(conversation int64, at time.Time) error {
	_, err := w.exec(endUnstood+` AND EXISTS (SELECT 1 FROM json_each(state, '$.stands') WHERE json_extract(value, '$.channel') = ?)`, at.Unix(), conversation)
	return err
}

// endUnstood ends the runs that wait for a press of buttons none of whose
// messages is there still.
const endUnstood = `UPDATE workflow_runs SET status = 'canceled', error = '` + RunMessageGone + `', waiting_for = '', due_at = NULL, updated_at = ?
	WHERE status IN ('running', 'waiting') AND status = 'waiting' AND waiting_user IS NULL AND json_type(state, '$.stands') = 'array' AND NOT EXISTS (
		SELECT 1 FROM json_each(workflow_runs.state, '$.stands') JOIN messages AS m ON m.conversation = json_extract(value, '$.channel') AND m.ts = json_extract(value, '$.ts')
		JOIN conversations AS c ON c.pk = m.conversation WHERE m.deleted_at IS NULL AND c.erased_at IS NULL)`

// RunsUnplaced are the runs that wait for no one person and say nothing of
// where the messages they wait at are: those from before they did, among others.
func (store *Store) RunsUnplaced(ctx context.Context) ([]Run, error) {
	return store.runs(ctx, `WHERE status IN ('running', 'waiting') AND status = 'waiting' AND waiting_user IS NULL AND json_valid(state) AND json_type(state, '$.stands') IS NULL`)
}

// ButtonPlace is where a message with a run's buttons is.
type ButtonPlace struct{ Conversation, TS int64 }

// ButtonsOf are the messages a bot wrote since a time that have a run's buttons
// of a step still.
func (store *Store) ButtonsOf(ctx context.Context, bot int64, run, step string, since time.Time) ([]ButtonPlace, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT conversation, ts FROM messages INDEXED BY messages_sender
		WHERE user = ? AND ts >= ? AND deleted_at IS NULL AND instr(blocks, ?) > 0
			AND (SELECT erased_at FROM conversations WHERE pk = conversation) IS NULL ORDER BY ts`, bot, since.UnixMicro(), `"`+run+"|"+step+"|")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	places := []ButtonPlace{}
	for rows.Next() {
		one := ButtonPlace{}
		if err := rows.Scan(&one.Conversation, &one.TS); err != nil {
			return nil, err
		}
		places = append(places, one)
	}
	return places, rows.Err()
}
