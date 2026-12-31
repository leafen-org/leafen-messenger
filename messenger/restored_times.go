package messenger

import (
	"context"
	"time"

	"leafen.org/leafen/internal/clockback"
)

// What comes again — people's and channels' reminders, the workflows a
// schedule starts — has its next time in the messenger's data, so a backup
// brings back times that came since it was made. The messenger said and
// started them then, as like as not, and what says so went with the rest: each
// came a second time as the restored data opened (2026-12-30). One due at a
// time that was over as the data came back isn't said again, and goes on from
// its next time, which one that was to come while the server was off keeps
// too. One that comes once is kept, late: passed over, it would never come.

// restoredPast says whether a time was over as the messenger's data last came
// back from a backup, the server's whole or its own. While that can't be read
// nothing is said (err): it is looked at again in a moment. A standby that took
// over and a server that moved go on where the data stood, and say none came
// back.
func (w *web) restoredPast(ctx context.Context, due int64) (bool, error) {
	if w.checks.DataHistory == nil {
		return false, nil
	}
	history, err := w.checks.DataHistory(ctx)
	if err != nil {
		return false, err
	}
	for _, each := range history.Restored {
		// By a clock that ran ahead then and was put back since, it says nothing.
		if at := each.CameBack(); (each.Service == "" || each.Service == Name) && !at.IsZero() && due <= at.Unix() && !clockback.Ahead(at, w.now()) {
			return true, nil
		}
	}
	return false, nil
}

// restoredAt is when the messenger's data last came back from a backup, zero
// where it never did or a restore's undoing put back the messenger's own. What
// was written down by then to go out of the server — an event for an app's
// address, a word for a joined channel — went since, as like as not, and what
// says so went with the rest: it went a second time (2026-12-30). It stays
// unsent, and what is written down from then on goes. What another Leafen is
// told goes all the same: it takes each thing once.
func (w *web) restoredAt(ctx context.Context) (time.Time, error) {
	if w.checks.DataHistory == nil {
		return time.Time{}, nil
	}
	history, err := w.checks.DataHistory(ctx)
	return history.OutsideSince(Name, func(at time.Time) bool { return clockback.Ahead(at, w.now()) }), err
}

// keptBefore says so of what is written down by the second: one of the second
// the data came back in is new, as a backup is made well before.
func keptBefore(second int64, restored time.Time) bool { return second < restored.Unix() }
