package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// What waits for a server to introduce those met through it (connect_late.go)
// is kept as things to go out are, by that server: as a target of its own, so
// it holds up nothing that goes there.

// MeetTarget is where what waits for a server's introduction is kept.
const MeetTarget = "meet:"

// OpeningLate marks an opening (Outgoing.LastError) whose opener was told it
// hasn't gone yet.
const OpeningLate = "late"

// WaitsToMeet lets go of what goes to a server of a conversation it refused, from
// that on (seq), and has the conversation wait for whoever is in it to be
// introduced by that server, where it doesn't already.
func (w *Writer) WaitsToMeet(from, server, channel string, seq int64, job string, at time.Time) error {
	if _, err := w.exec(`DELETE FROM outbound WHERE target = ? AND seq >= ? AND json_valid(job) AND json_extract(job, '$.channel') = ?`, from, seq, channel); err != nil {
		return err
	}
	var waits bool
	if err := w.row(`SELECT EXISTS (SELECT 1 FROM outbound WHERE target = ? AND json_extract(job, '$.channel') = ?)`, MeetTarget+server, channel).Scan(&waits); err != nil || waits {
		return err
	}
	return w.AddOutgoing([]Outgoing{{Target: MeetTarget + server, Job: job}}, at)
}

// LateOpening is an opening of a conversation still to go to a server.
type LateOpening struct {
	Seq     int64
	Channel string
}

// LateOpenings are the openings that were to go to a server before a time and
// didn't yet, but for those whose opener was told so.
func (store *Store) LateOpenings(ctx context.Context, target string, before time.Time) ([]LateOpening, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT seq, channel FROM (SELECT seq, json_extract(job, '$.channel') AS channel, json_extract(job, '$.op') AS op,
			CASE WHEN json_extract(job, '$.again') THEN json_extract(job, '$.since') ELSE created_at END AS since
			FROM outbound WHERE target = ? AND json_valid(job) AND last_error != ?)
		WHERE op IN ('dm.open', 'group.open') AND since <= ? ORDER BY seq`, target, OpeningLate, before.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []LateOpening{}
	for rows.Next() {
		one := LateOpening{}
		if err := rows.Scan(&one.Seq, &one.Channel); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// SaidLate notes that an opening's opener was told it hasn't gone yet.
func (w *Writer) SaidLate(seq int64) error {
	_, err := w.exec(`UPDATE outbound SET last_error = ? WHERE seq = ?`, OpeningLate, seq)
	return err
}

// Unmet says whether nobody said yet where someone met through a server is at
// home, and their ID there.
func (store *Store) Unmet(ctx context.Context, user int64, server string) (string, bool, error) {
	var id string
	err := store.db.QueryRowContext(ctx, `SELECT r.remote_id FROM remote_users AS r WHERE r.user = ?1 AND r.server = ?2
		AND NOT EXISTS (SELECT 1 FROM remote_names WHERE user = ?1 AND home = 1)`, user, server).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return id, err == nil, err
}

// InvitesAt has an invitation to someone by name go to the server they are at
// home on.
func (w *Writer) InvitesAt(id, server string) error {
	return moved(w.exec(`UPDATE connect_invites SET server = ? WHERE id = ? AND status = 'pending'`, server, id))
}
