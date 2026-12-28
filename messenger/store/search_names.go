package store

import (
	"context"
	"database/sql"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// The names of the files on a message are words of it: one posted with no
// words is found by what its files are called, and one with some by both
// together. They are read where the files are kept (files_fts), as a search
// asks, so a file renamed, deleted or hidden counts as it is now, and what was
// posted before is found as what is posted next.

const fileNames = "name title"

// namesFor says that the file at f, on a message a search's person reads, says
// its name to them: one deleted, hidden by a rule or cut off does to nobody, a canvas
// or a list to those who may read it (fileReadable). Any other file is read by
// whoever reads the message it is on.
func (store *Store) namesFor(viewer int64) string {
	return `f.deleted_at IS NULL AND f.hidden = 0 AND NOT ` + cutOff + ` AND (f.filetype NOT IN ` + givenKinds + ` OR ` + store.fileReadable(strconv.FormatInt(viewer, 10)) + `)`
}

// unnamed leaves out the messages at m with a file whose name holds what a
// search is without. The files called so are read once for all, as an index
// asked of each message's begins anew each time.
func (store *Store) unnamed(where *clauses, query Query) {
	if none := query.noneNamed; none != "" {
		where.add(`(m.marks & `+strconv.Itoa(MarkFile)+` = 0 OR NOT EXISTS (SELECT 1 FROM file_shares AS s CROSS JOIN files AS f ON f.pk = s.file
			WHERE s.conversation = m.conversation AND s.ts = m.ts AND +f.pk IN (SELECT rowid FROM files_fts WHERE files_fts MATCH ?) AND `+store.namesFor(query.viewer)+`))`, none)
	}
}

// eitherMost is how many messages a search looks through for those with some of
// its words in what they say and the others in their files' names.
const eitherMost = RelevantWindow

// sharedAgainMost is how many more messages than its page a search reads by
// their files' names: they are read as the files came, and one of a file shared
// again later stands before some of those.
const sharedAgainMost = 200

// filed is a file on a message, by their numbers, with its name and title.
type filed struct {
	message, file int64
	names         string
}

// readFiled reads the files a query picks, m.id, f.pk, f.name, f.title: those
// of the first so many messages.
func readFiled(ctx context.Context, conn *sql.Conn, most int, query string, args ...any) ([]filed, error) {
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found, on := []filed{}, map[int64]bool{}
	for rows.Next() {
		one, title := filed{}, ""
		if err := rows.Scan(&one.message, &one.file, &one.names, &title); err != nil {
			return nil, err
		}
		if on[one.message] = true; len(on) > most {
			break
		}
		if title != one.names {
			one.names += "\n" + title
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// named finds the messages holding what is asked in the names of their files:
// all of it (names) in one's, or each in theirs or in what they say (said, the
// same asked of it). It answers the names, by the message's number. The files
// are read the newest first, as they came, and only as many as most: a search
// of a word in many names costs what its page does.
func (store *Store) named(ctx context.Context, conn *sql.Conn, query Query, names, said []string, where *clauses, conversations string, most int) (map[int64]string, error) {
	filters := &clauses{parts: slices.Clone(where.parts), args: slices.Clone(where.args)}
	if none := query.noneSaid; none != "" {
		only, args := query.onlyUntold()
		filters.add(`(+m.id NOT IN (SELECT rowid FROM messages_fts WHERE messages_fts MATCH ?) OR `+only+`)`, append([]any{none}, args...)...)
	}
	holding := func(match string, most int) ([]filed, error) {
		return readFiled(ctx, conn, most, `SELECT m.id, f.pk, f.name, f.title FROM files_fts CROSS JOIN file_shares AS s ON s.file = files_fts.rowid
			CROSS JOIN messages AS m ON m.conversation = s.conversation AND m.ts = s.ts CROSS JOIN files AS f ON f.pk = s.file
			WHERE files_fts MATCH ? AND s.conversation IN (SELECT value FROM json_each(?)) AND `+filters.all()+` AND `+store.namesFor(query.viewer)+`
			ORDER BY files_fts.rowid`+query.order(), append([]any{match, conversations}, filters.args...)...)
	}
	found := map[int64]string{}
	add := func(one filed) {
		if !strings.Contains(found[one.message], one.names) {
			found[one.message] += one.names + "\n"
		}
	}
	whole, err := holding(allOf(names, " AND "), most)
	for _, one := range whole {
		add(one)
	}
	if err != nil || len(names) < 2 {
		return found, err
	}
	// Some in the names and the others said: looked for among those with any
	// in the names, or any said, whichever are few enough to be read whole.
	few := func(index, match string) (bool, error) {
		few := false
		err := conn.QueryRowContext(ctx, `SELECT count(*) < `+strconv.Itoa(eitherMost)+` FROM (SELECT 1 FROM `+index+` WHERE `+index+` MATCH ? LIMIT `+strconv.Itoa(eitherMost)+`)`, match).Scan(&few)
		return few, err
	}
	anyNamed, anySaid := allOf(names, " OR "), allOf(said, " OR ")
	byName, err := few("files_fts", anyNamed)
	if err == nil && !byName {
		bySaying, readErr := few("messages_fts", anySaid)
		byName, err = !bySaying, readErr
	}
	if err != nil {
		return nil, err
	}
	left := map[int64]bool{}
	if byName {
		some, err := holding(anyNamed, eitherMost)
		if err != nil {
			return nil, err
		}
		for _, one := range some {
			left[one.message] = true
		}
	} else if left, err = readSet(ctx, conn, `SELECT m.id FROM messages_fts CROSS JOIN messages AS m ON m.id = messages_fts.rowid
		WHERE messages_fts MATCH ? AND m.marks & `+strconv.Itoa(MarkFile)+` != 0 AND `+filters.all(), append([]any{anySaid}, filters.args...)...); err != nil {
		return nil, err
	}
	if len(left) == 0 {
		return found, nil
	}
	on, err := readFiled(ctx, conn, len(left), `SELECT m.id, f.pk, f.name, f.title FROM json_each(?) AS one CROSS JOIN messages AS m ON m.id = one.value
		CROSS JOIN file_shares AS s ON s.conversation = m.conversation AND s.ts = m.ts CROSS JOIN files AS f ON f.pk = s.file WHERE `+store.namesFor(query.viewer),
		numberList(slices.Collect(maps.Keys(left))))
	if err != nil {
		return nil, err
	}
	files := map[int64]bool{}
	for _, one := range on {
		files[one.file] = true
	}
	things := query.asking()
	for at := range names {
		called, err := among(ctx, conn, "files_fts", files, names[at])
		if err != nil {
			return nil, err
		}
		others := maps.Clone(left)
		for _, one := range on {
			if called[one.file] {
				delete(others, one.message)
			}
		}
		saying, err := among(ctx, conn, "messages_fts", others, said[at])
		if err == nil {
			err = query.tellNothing(ctx, conn, saying, things[at])
		}
		if err != nil {
			return nil, err
		}
		for id := range others {
			if !saying[id] {
				delete(left, id)
			}
		}
	}
	for _, one := range on {
		if left[one.message] {
			add(one)
		}
	}
	return found, nil
}

// allOf joins what is asked, each by itself.
func allOf(asked []string, by string) string { return "(" + strings.Join(asked, ")"+by+"(") + ")" }

// among are those of some rows of an index that hold what is asked: asked of
// all between the first and the last of them at once, as an index asked of each
// begins anew each time.
func among(ctx context.Context, conn *sql.Conn, index string, of map[int64]bool, asked string) (map[int64]bool, error) {
	if len(of) == 0 {
		return map[int64]bool{}, nil
	}
	rows := slices.Collect(maps.Keys(of))
	return readSet(ctx, conn, `SELECT rowid FROM `+index+` WHERE `+index+` MATCH ? AND rowid BETWEEN ? AND ? AND +rowid IN (SELECT value FROM json_each(?))`,
		asked, slices.Min(rows), slices.Max(rows), numberList(rows))
}

// readSet reads numbers.
func readSet(ctx context.Context, conn *sql.Conn, query string, args ...any) (map[int64]bool, error) {
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[int64]bool{}
	for rows.Next() {
		var one int64
		if err := rows.Scan(&one); err != nil {
			return nil, err
		}
		found[one] = true
	}
	return found, rows.Err()
}

// finding is what a search of words finds: the messages saying them (from,
// with its args), and those found beside them, by their files' names for most.
type finding struct {
	conn  *sql.Conn
	from  string
	args  []any
	order string
	names map[int64]string
	// named are the numbers of those in names, in the order they are read.
	named []int64
}

func (found *finding) nameThem(names map[int64]string) {
	found.names, found.named = names, slices.AppendSeq([]int64{}, maps.Keys(names))
	found.sort(found.named)
}

func (found *finding) sort(ids []int64) {
	slices.Sort(ids)
	if found.order == newestFirst {
		slices.Reverse(ids)
	}
}

// read reads some of them, from the one at offset, in their order.
func (found *finding) read(ctx context.Context, limit, offset int) ([]Stored, error) {
	if len(found.named) == 0 {
		return readStored(ctx, found.conn, `SELECT `+storedColumns+found.from+` ORDER BY messages_fts.rowid`+found.order+` LIMIT ? OFFSET ?`,
			append(slices.Clone(found.args), limit, offset)...)
	}
	rows, err := found.conn.QueryContext(ctx, `SELECT m.id`+found.from+` ORDER BY messages_fts.rowid`+found.order+` LIMIT ?`,
		append(slices.Clone(found.args), offset+limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := slices.Clone(found.named[:min(offset+limit, len(found.named))])
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	found.sort(ids)
	ids = slices.Compact(ids)
	return readNumbered(ctx, found.conn, ids[min(offset, len(ids)):min(offset+limit, len(ids))])
}

// readNumbered reads messages by their numbers, in the order given.
func readNumbered(ctx context.Context, conn *sql.Conn, ids []int64) ([]Stored, error) {
	return readStored(ctx, conn, `SELECT `+storedColumns+` FROM json_each(?) AS wanted CROSS JOIN messages AS m ON m.id = wanted.value ORDER BY wanted.key`,
		numberList(ids))
}
