package listdoc

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// A view is filtered by a day as the day it is ("2026-12-29") or as one that
// goes on with the calendar — today, this week —, read as whoever looks at the
// view has it: their day, and weeks from Sunday on, as the month a day is
// picked from is drawn. The screens keep the same rules
// (messenger-web/src/list/days.ts).
const daily = "2006-01-02"

// relativeDays are the first and the last day each of those names comes to,
// from today.
var relativeDays = map[string]func(today time.Time) (time.Time, time.Time){
	"today":     func(today time.Time) (time.Time, time.Time) { return today, today },
	"yesterday": func(today time.Time) (time.Time, time.Time) { return today.AddDate(0, 0, -1), today.AddDate(0, 0, -1) },
	"tomorrow":  func(today time.Time) (time.Time, time.Time) { return today.AddDate(0, 0, 1), today.AddDate(0, 0, 1) },
	"this_week": func(today time.Time) (time.Time, time.Time) { return week(today, 0) },
	"next_week": func(today time.Time) (time.Time, time.Time) { return week(today, 1) },
	"last_week": func(today time.Time) (time.Time, time.Time) { return week(today, -1) },
}

func week(today time.Time, on int) (time.Time, time.Time) {
	sunday := today.AddDate(0, 0, 7*on-int(today.Weekday()))
	return sunday, sunday.AddDate(0, 0, 6)
}

// byDay are the operators a filter compares days by; the rest are asked of a
// cell's words.
var byDay = []string{"is", "is_not", "greater", "less"}

// holdsDays says whether a column's cells are days, or a time of one.
func (column Column) holdsDays() bool {
	return column.Holds() == "date" || strings.HasSuffix(column.Type, "_time")
}

// Today is the day it is at a time where someone is, as Names has it.
func Today(at time.Time) string { return at.Format(daily) }

// daysNamed are the first and the last day a filter's value comes to.
func daysNamed(word string, names Names) (string, string, bool) {
	if relative, ok := relativeDays[word]; ok {
		today, err := time.Parse(daily, names.Today)
		if err != nil {
			return "", "", false
		}
		from, to := relative(today)
		return from.Format(daily), to.Format(daily), true
	}
	return daysOf(word)
}

// daysOf are the first and the last of a day, or of a run of them
// ("2026-12-13:2026-12-15").
func daysOf(word string) (string, string, bool) {
	from, to, run := strings.Cut(word, ":")
	if !run {
		to = from
	}
	for _, day := range []string{from, to} {
		if _, err := time.Parse(daily, day); err != nil {
			return "", "", false
		}
	}
	return from, to, true
}

// daysIn are the first and the last day a cell holds: a time's, where who
// looks is.
func (column Column) daysIn(value json.RawMessage, names Names) (string, string, bool) {
	if column.Holds() == "date" {
		held := Strings(value)
		if len(held) == 0 {
			return "", "", false
		}
		return daysOf(held[0])
	}
	if len(value) == 0 {
		return "", "", false
	}
	zone := names.Zone
	if zone == nil {
		zone = time.UTC
	}
	day := Today(time.Unix(int64(size(value)), 0).In(zone))
	return day, day, true
}

// fitsDay says whether a cell of days is as a filter says: of the days it
// names, before the first or after the last of them. One naming no day keeps
// what its operator keeps of an empty cell.
func (column Column) fitsDay(value json.RawMessage, filter Filter, names Names) bool {
	from, to, named := daysNamed(filter.Values[0], names)
	first, last, held := column.daysIn(value, names)
	among := named && held && first <= to && last >= from
	switch filter.Operator {
	case "is":
		return among
	case "is_not":
		return !among
	case "less":
		return named && held && first < from
	default:
		return named && held && first > to
	}
}

// CheckDays refuses a view filtered by a day that is none: a word of a caller's
// own would keep every item out, and say nothing of it.
func (view View) CheckDays(columns []Column) error {
	for _, filter := range view.Filters {
		column, ok := ColumnOf(columns, filter.Column)
		if !ok || !column.holdsDays() || !slices.Contains(byDay, filter.Operator) {
			continue
		}
		for _, word := range filter.Values {
			if _, ok := relativeDays[word]; ok {
				continue
			}
			if _, _, ok := daysOf(word); !ok {
				return bad("invalid_view_metadata", "%q is no day: a day as 2026-12-29, today, yesterday, tomorrow, this_week, next_week or last_week", word)
			}
		}
	}
	return nil
}
