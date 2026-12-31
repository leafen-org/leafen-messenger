package messenger

import (
	"context"
	"encoding/json"
	"time"

	"leafen.org/leafen/internal/clockback"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// What comes again in the messenger — people's and channels' reminders, the
// workflows a schedule starts — has its next time kept. On a server whose clock
// ran ahead and was put back (internal/clockback) that lay as far ahead as the
// clock had been, and nothing came till then, nor did what waits for a while
// (clock_back_waits.go) go on. Each is brought back to when it comes next, and
// comes again at the times it came at early.
//
// A workflow's next start follows from its schedule alone. A reminder's first
// time is whatever its person chose, so it keeps the moment it last came by the
// clock then (repeated.Came), and only one that came at one still to come is
// brought back.
//
// A clock that was days behind for longer than is waited has them brought back
// too, to days they came on already. As it is put right they are late for them
// all at once: what came then isn't said again (clockback.Passed), it goes on to
// its next time.

// clockLooked is called each time what comes again is looked at.
func (w *web) clockLooked(ctx context.Context, data *store.Store) {
	now := w.now()
	from, goes := w.clock.Look(now, w.checks.MadeAt)
	if w.clock.PutOn() {
		guard.Failed("workflows' waits as the clock is put right", w.waitsPutRight(ctx, data, now))
	}
	if !goes {
		return
	}
	if err := w.bringBack(ctx, data, from, now); err != nil {
		w.clock = clockback.Watch{} // looked at anew
	}
}

// bringBack brings what comes again back to when it does from a moment on.
func (w *web) bringBack(ctx context.Context, data *store.Store, from, now time.Time) error {
	ahead := now.Add(clockback.Slack)
	people, err := data.RepeatingAfter(ctx, ahead)
	if err != nil {
		return err
	}
	channels, err := data.ChannelReminders(ctx, 0, 0)
	if err != nil {
		return err
	}
	workflows, err := data.WorkflowsAfter(ctx, ahead)
	if err != nil {
		return err
	}
	changes, err := w.waitsBroughtBack(ctx, data, from, now)
	if err != nil {
		return err
	}
	for _, one := range people {
		if next, sooner := keptRepeat(one.Repeat).broughtBack(one.DueAt, from, now); sooner {
			changes = append(changes, func(writer *store.Writer) error { return writer.PutOffReminder(one.ID, next, one.Repeat) })
		}
	}
	for _, one := range channels {
		if next, sooner := keptRepeat(one.Repeat).broughtBack(one.DueAt, from, now); sooner {
			changes = append(changes, func(writer *store.Writer) error { return writer.PutOffChannelReminder(one.ID, next, one.Repeat) })
		}
	}
	for _, one := range workflows {
		definition := workflowdoc.Definition{}
		if json.Unmarshal([]byte(one.Published), &definition) != nil {
			continue
		}
		last, err := data.StartedBy(ctx, one.ID, workflowdoc.Schedule, ahead)
		if err != nil {
			return err
		}
		after := clockback.After(from, now, last, time.Unix(one.PublishedAt, 0))
		next, _ := w.workflows.nextStart(ctx, data, one, definition, after)
		if next.IsZero() || one.NextAt > 0 && next.Unix() >= one.NextAt {
			continue
		}
		changes = append(changes, func(writer *store.Writer) error { return writer.NextStart(one.ID, next.Unix()) })
	}
	return changedTogether(ctx, data, changes)
}

// broughtBack is when a reminder due at a time comes from a moment on, where a
// clock that ran ahead had it come at a time still to come and that is sooner.
func (repeat *repeated) broughtBack(due int64, from, now time.Time) (next int64, sooner bool) {
	if repeat == nil || repeat.Came == 0 || !clockback.Ahead(time.Unix(repeat.Came, 0), now) {
		return 0, false
	}
	next = repeat.first(from, due).Unix()
	return next, next < due
}

// first is the first time it comes from a moment on, in step with one it is due at after it.
func (repeat *repeated) first(from time.Time, due int64) time.Time {
	zone, err := time.LoadLocation(repeat.Zone)
	if err != nil {
		zone = time.UTC
	}
	start := from.In(zone)
	switch repeat.Frequency {
	case "weekly":
		// Every other week goes on by the weeks it came in: some whole fortnights before the moment.
		in := time.Unix(due, 0).In(zone)
		start = in.AddDate(0, 0, -(int(in.Sub(start).Hours()/24)/14+2)*14)
	case "monthly":
		start = time.Date(start.Year(), start.Month()-1, 1, 0, 0, 0, 0, zone)
	case "yearly":
		start = time.Date(start.Year()-1, start.Month(), 1, 0, 0, 0, 0, zone)
	default:
		start = start.AddDate(0, 0, -1)
	}
	// The first moment of it is one of its times too.
	return repeat.next(start, from.Add(-time.Second))
}

// passed says whether what is due at a time came then already, by a clock that
// was right, and is late for it now: it isn't to be said again. Else it keeps
// that it comes now.
func (repeat *repeated) passed(due int64, now time.Time) bool {
	if clockback.Passed(time.Unix(due, 0), time.Unix(repeat.Came, 0), now) {
		return true
	}
	repeat.Came = max(repeat.Came, now.Unix())
	return false
}
