package store

import (
	"context"
	"time"
)

// What waits under a time a clock that ran ahead wrote down, once it was put
// back (messenger/clock_back_waits.go).

// RunsWaitingAfter are the runs that go on by themselves after a time.
func (store *Store) RunsWaitingAfter(ctx context.Context, at time.Time) ([]Run, error) {
	return store.runs(ctx, `WHERE status IN ('running', 'waiting') AND status = 'waiting' AND due_at > ?`, at.Unix())
}

// WaitAnew has a run that still waits where it did, since a moment, wait as it
// says now, since and until when.
func (w *Writer) WaitAnew(run Run, since int64) error {
	_, err := w.exec(`UPDATE workflow_runs SET state = ?, due_at = nullif(?, 0), updated_at = ? WHERE id = ? AND status = 'waiting' AND waiting_for = ? AND updated_at = ?`,
		run.State, run.DueAt, run.UpdatedAt, run.ID, run.WaitingFor, since)
	return err
}

// TellNow has what waits to be told apps longer than one tried so many times
// does, or more often with more, told now.
func (w *Writer) TellNow(tries int, more bool, longest, now time.Time) error {
	tried := `attempts = ?`
	if more {
		tried = `attempts >= ?`
	}
	_, err := w.exec(`UPDATE event_deliveries SET next_at = ? WHERE status = 'pending' AND `+tried+` AND next_at > ?`, now.UnixMilli(), tries, longest.UnixMilli())
	return err
}

// OffHoursLookedAfter has those who asked for the off-hours status and are
// looked at after a time looked at now.
func (w *Writer) OffHoursLookedAfter(at time.Time) error {
	_, err := w.exec(`UPDATE off_hours_due SET at = 0 WHERE at > ?`, at.Unix())
	return err
}
