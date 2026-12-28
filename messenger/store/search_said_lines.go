package store

import (
	"context"
	"database/sql"
	"regexp"
	"slices"
	"strings"
)

// A channel archived, brought back or renamed says so in a line that reads two
// ways: in the words it keeps, in English, and in those the searcher's screen
// says it in, which the screen's search tells (LineWords). A search finds the
// line where one of the two says all that is asked, and leaves it out where
// either says what it is without. The index has the words kept alone; the
// others are looked for in the lines themselves, few beside the messages.

// LineWords are the words a searcher's screen says those lines in, "" where it
// tells none: Renamed with {old} and {name} where the two names stand.
type LineWords struct {
	Archived   string `json:"channel_archive"`
	Unarchived string `json:"channel_unarchive"`
	Renamed    string `json:"channel_name"`
}

// saidLine is one of those lines: by what the index finds it, what it keeps
// and other ways to write it, and what the screen says.
type saidLine struct {
	subtype, match string
	kept           []string
	screen         func(LineWords) string
}

var saidLines = []saidLine{
	{"channel_archive", `{text} : NEAR("archived" "channel", 3)`, []string{"archived the channel"}, func(words LineWords) string { return words.Archived }},
	{"channel_unarchive", `{text} : NEAR("archived" "channel", 3)`, []string{"un-archived the channel", "unarchived the channel"}, func(words LineWords) string { return words.Unarchived }},
	{"channel_name", `{text} : NEAR("renamed" "channel", 3)`, []string{`renamed the channel from "{old}" to "{name}"`}, func(words LineWords) string { return words.Renamed }},
}

// whoDid is who a line brought over begins with.
var whoDid = regexp.MustCompile(`^<@[^<>]+>\s*`)

// saysRows is whether a text says one thing asked in its words.
func (text *told) saysRows(one sought) bool { return slices.ContainsFunc(one.Rows, text.holds) }

// about is whether a text says any word of one thing asked.
func (text *told) about(one sought) bool {
	return slices.ContainsFunc(one.Rows, func(row soughtRow) bool {
		last := len(row.Words) - 1
		for at, word := range row.Words {
			how := endsWord
			if at == last {
				how = row.Ends
			}
			if text.holds(soughtRow{Words: []string{word}, Ends: how}) {
				return true
			}
		}
		return false
	})
}

// unsaid leaves out the lines that say what a search is without in every one:
// on the searcher's screen, or as they are written.
func (query Query) unsaid(where *clauses) {
	without := query.without()
	if len(without.Rows) == 0 {
		return
	}
	left := []string{}
	for _, line := range saidLines {
		if slices.ContainsFunc(append([]string{line.screen(query.Lines)}, line.kept...), func(text string) bool { return reading(withNames(text, "", "")).saysRows(without) }) {
			left = append(left, line.subtype)
		}
	}
	if len(left) > 0 {
		where.add(`m.subtype NOT IN (SELECT value FROM json_each(?))`, textList(left))
	}
}

func withNames(text, old, name string) string {
	return strings.NewReplacer("{old}", old, "{name}", name).Replace(text)
}

// foundLine is a line found, with what the searcher's screen says where that
// is what says all that is asked, "" where its own words do.
type foundLine struct {
	id     int64
	screen string
}

// saidLines finds those lines by all a search asks, the first so many in its
// order; said is each thing it asks as the index is asked for it.
func (query Query) saidLines(ctx context.Context, conn *sql.Conn, said []string, filters *clauses, most int) ([]foundLine, error) {
	asked := []sought{}
	for _, one := range query.asking() {
		asked = append(asked, one.sought())
	}
	saysAll := func(text string) bool {
		read := reading(text)
		return !slices.ContainsFunc(asked, func(one sought) bool { return !read.saysRows(one) })
	}
	matches, subtypes := []string{}, []string{}
	for _, line := range saidLines {
		texts, match := append([]string{line.screen(query.Lines)}, line.kept...), line.match
		if line.subtype != "channel_name" {
			if !slices.ContainsFunc(texts, saysAll) {
				continue
			}
		} else {
			// Found by the names alone, it is found as any message is.
			fixed, some := reading(withNames(strings.Join(texts, "\n"), "", "")), false
			for at, one := range asked {
				if fixed.about(one) {
					some = true
				} else {
					match += " AND (" + said[at] + ")"
				}
			}
			if !some {
				continue
			}
		}
		matches, subtypes = append(matches, "("+match+")"), append(subtypes, line.subtype)
	}
	if len(matches) == 0 {
		return nil, nil
	}
	match := strings.Join(slices.Compact(matches), " OR ")
	if none := query.noneSaid; none != "" {
		match = "(" + match + ") NOT (" + none + ")"
	}
	rows, err := conn.QueryContext(ctx, `SELECT m.id, m.subtype, m.text, iif(json_valid(m.metadata), ifnull(json_extract(m.metadata, '$.old_name'), ''), ''),
		iif(json_valid(m.metadata), json_extract(m.metadata, '$.name'), NULL) FROM messages_fts CROSS JOIN messages AS m ON m.id = messages_fts.rowid
		WHERE messages_fts MATCH ? AND m.subtype IN (SELECT value FROM json_each(?)) AND `+filters.all()+` ORDER BY messages_fts.rowid`+query.order(),
		append([]any{match, textList(subtypes)}, filters.args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []foundLine{}
	for len(found) < most && rows.Next() {
		one, subtype, text, old, name := foundLine{}, "", "", "", sql.NullString{}
		if err := rows.Scan(&one.id, &subtype, &text, &old, &name); err != nil {
			return nil, err
		}
		line := saidLines[slices.IndexFunc(saidLines, func(line saidLine) bool { return line.subtype == subtype })]
		kept := []string{whoDid.ReplaceAllString(text, "")}
		// The screen says the names it is told; a line brought over may have none.
		if name.Valid || subtype != "channel_name" {
			one.screen = withNames(line.screen(query.Lines), old, name.String)
			for _, other := range line.kept[1:] {
				kept = append(kept, withNames(other, old, name.String))
			}
		}
		if one.screen == "" || !saysAll(one.screen) {
			if one.screen = ""; !slices.ContainsFunc(kept, saysAll) {
				continue
			}
		}
		found = append(found, one)
	}
	return found, rows.Err()
}
