package workflowdoc

import (
	"slices"
	"time"
)

var weekdays = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}

// Passed says that a schedule starts nothing after a time.
func (trigger Trigger) Passed(now time.Time) error {
	if trigger.Type != Schedule {
		return nil
	}
	if next, err := trigger.Next(now); err != nil || !next.IsZero() {
		return err
	}
	return bad("", "start_passed", "the time has passed")
}

// Again is how a schedule that starts a workflow every day, week, month or
// year comes again, where that isn't each of them for good.
type Again struct {
	// Interval is every how many days, weeks, months or years; 0 is each.
	Interval int `json:"interval,omitempty"`
	// Week has a month's on the day of the week it first starts on, rather
	// than on its date: the first (1) to the fourth of the month, or its last (-1).
	Week int `json:"week,omitempty"`
	// Until is the last day it starts on ("2027-03-01"), and Times how many
	// times it does in all; none, for good.
	Until string `json:"until,omitempty"`
	Times int    `json:"times,omitempty"`
	// WeekStart is the day the weeks of one that starts every so many of them
	// begin on ("sun"); none, on Monday.
	WeekStart string `json:"week_start,omitempty"`
}

// MostAgain bounds how far apart a schedule's starts are, and how many times
// it has.
const MostAgain = 999

// rule is a schedule read: its first start, and until when it goes on.
type rule struct {
	Trigger
	start, end time.Time
	interval   int
}

func (trigger Trigger) rule() (rule, error) {
	read := rule{Trigger: trigger, interval: max(1, trigger.Interval)}
	zone, err := time.LoadLocation(trigger.Zone)
	if err != nil || trigger.Zone == "" {
		return read, bad("", "invalid_trigger", "time zone %q", trigger.Zone)
	}
	if read.start, err = time.ParseInLocation("2006-01-02T15:04", trigger.Start, zone); err != nil {
		return read, bad("", "invalid_trigger", "start %q", trigger.Start)
	}
	switch trigger.Every {
	case "":
		read.Every = "once"
	case "once", "daily", "monthly", "yearly":
	case "weekdays":
		read.Every, read.Days = "weekly", weekdays[1:6]
	case "weekly":
		if slices.ContainsFunc(trigger.Days, func(day string) bool { return !slices.Contains(weekdays, day) }) {
			return read, bad("", "invalid_trigger", "days")
		}
		if len(trigger.Days) == 0 {
			read.Days = []string{weekdays[read.start.Weekday()]}
		}
	default:
		return read, bad("", "invalid_trigger", "every %q", trigger.Every)
	}
	if trigger.WeekStart != "" && !slices.Contains(weekdays, trigger.WeekStart) {
		return read, bad("", "invalid_trigger", "week_start %q", trigger.WeekStart)
	}
	if trigger.Interval < 0 || trigger.Interval > MostAgain || trigger.Times < 0 || trigger.Times > MostAgain {
		return read, bad("", "invalid_trigger", "interval and times: at most %d", MostAgain)
	}
	if trigger.Week < -1 || trigger.Week > 4 {
		return read, bad("", "invalid_trigger", "week: 1 to 4, or -1 for the last")
	}
	if trigger.Until != "" {
		if read.end, err = time.ParseInLocation(time.DateOnly, trigger.Until, zone); err != nil {
			return read, bad("", "invalid_trigger", "until %q", trigger.Until)
		}
		// The whole of its last day.
		read.end = read.end.AddDate(0, 0, 1)
	}
	return read, nil
}

// Next is when a schedule starts after a time; the zero time, without an
// error, when it doesn't any more.
func (trigger Trigger) Next(after time.Time) (time.Time, error) {
	rule, err := trigger.rule()
	if err != nil {
		return time.Time{}, err
	}
	turn, count := 0, 0
	// Those gone by are passed over at once, but where they are counted.
	if trigger.Times == 0 && after.After(rule.start) {
		turn = max(0, rule.turns(after)-1)
	}
	// Each turn has a start of its own, but the first of a week's or a month's.
	for last := turn + MostAgain + 2; turn < last; turn++ {
		for _, at := range rule.starts(turn) {
			if at.Before(rule.start) {
				continue
			}
			if count++; trigger.Times > 0 && count > trigger.Times || !rule.end.IsZero() && !at.Before(rule.end) {
				return time.Time{}, nil
			}
			if at.After(after) {
				return at, nil
			}
		}
	}
	return time.Time{}, nil
}

// turns is about how many of its days, weeks, months or years have gone by at
// a time: never more than have, less one.
func (rule rule) turns(at time.Time) int {
	at = at.In(rule.start.Location())
	switch rule.Every {
	case "daily", "weekly":
		days := int(at.Sub(rule.start).Hours() / 24)
		if rule.Every == "weekly" {
			days /= 7
		}
		return days / rule.interval
	case "monthly", "yearly":
		months := (at.Year()-rule.start.Year())*12 + int(at.Month()-rule.start.Month())
		if rule.Every == "yearly" {
			months /= 12
		}
		return months / rule.interval
	}
	return 0
}

// starts are when its nth day, week, month or year starts it, in order: a
// month or a year without the day (the 31st, the 29th of February) has it on
// the month's last.
func (rule rule) starts(turn int) []time.Time {
	year, month, day := rule.start.Date()
	clock := func(year int, month time.Month, day int) time.Time {
		return time.Date(year, month, day, rule.start.Hour(), rule.start.Minute(), 0, 0, rule.start.Location())
	}
	// The date in a month, and the last a month has.
	dated := func(year int, month time.Month) []time.Time {
		last := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC)
		return []time.Time{clock(last.Year(), last.Month(), min(day, last.Day()))}
	}
	turn *= rule.interval
	switch rule.Every {
	case "daily":
		return []time.Time{clock(year, month, day+turn)}
	case "weekly":
		begins := time.Monday
		if at := slices.Index(weekdays, rule.WeekStart); at >= 0 {
			begins = time.Weekday(at)
		}
		times, first := []time.Time{}, day-int(rule.start.Weekday()-begins+7)%7+turn*7
		for add := range 7 {
			if at := clock(year, month, first+add); slices.Contains(rule.Days, weekdays[at.Weekday()]) {
				times = append(times, at)
			}
		}
		return times
	case "monthly":
		if rule.Week == 0 {
			return dated(year, month+time.Month(turn))
		}
		on := int(rule.start.Weekday())
		if rule.Week == -1 {
			last := time.Date(year, month+time.Month(turn)+1, 0, 0, 0, 0, 0, time.UTC)
			return []time.Time{clock(last.Year(), last.Month(), last.Day()-(int(last.Weekday())-on+7)%7)}
		}
		first := time.Date(year, month+time.Month(turn), 1, 0, 0, 0, 0, time.UTC)
		return []time.Time{clock(first.Year(), first.Month(), 1+(on-int(first.Weekday())+7)%7+(rule.Week-1)*7)}
	case "yearly":
		return dated(year+turn, month)
	}
	if turn == 0 {
		return []time.Time{rule.start}
	}
	return nil
}

// AfterWeekdays is the same time of day some weekdays after one, Saturdays
// and Sundays not counted.
func AfterWeekdays(from time.Time, days int) time.Time {
	at := from
	for days > 0 {
		at = at.AddDate(0, 0, 1)
		if day := at.Weekday(); day != time.Saturday && day != time.Sunday {
			days--
		}
	}
	return at
}
