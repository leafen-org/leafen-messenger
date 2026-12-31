package store

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
)

// How many versions a list keeps: all of the newest, a day of one person's
// editing without a pause; of those before, the last of each hour, about a week
// of them, and then the last of each day. So how a list stood yesterday and last
// month is there however often it is changed.
const (
	newestListVersions = 1700
	hourlyListVersions = 150
	dailyListVersions  = 150
	// thinnedEvery is after how many new ones they are looked through.
	thinnedEvery = 50
)

// mostListVersions is how many that comes to.
const mostListVersions = newestListVersions + hourlyListVersions + dailyListVersions

// thinVersions lets go of a list's earlier versions once it has too many (last
// is the newest's number). While a hold covers the list they all stay, and its
// history reads as if those had gone (ListVersions).
func (w *Writer) thinVersions(file, last int64) error {
	if last <= mostListVersions || last%thinnedEvery != 0 {
		return nil
	}
	var held bool
	if err := w.row(`SELECT EXISTS `+heldLists(`?`), file).Scan(&held); err != nil || held {
		return err
	}
	_, err := w.thin(file)
	return err
}

func (w *Writer) thin(file int64) (int64, error) {
	var last, whole int64
	if err := w.row(newestQuery, file).Scan(&last, &whole); err != nil {
		return 0, err
	}
	going, err := goingOf(whole)(w.tx.QueryContext(w.ctx, versionsQuery, file, last-last%thinnedEvery))
	if err != nil || len(going) == 0 {
		return 0, err
	}
	text, err := json.Marshal(going)
	if err != nil {
		return 0, err
	}
	return w.dropped(`DELETE FROM list_versions WHERE list = ? AND version IN (SELECT value FROM json_each(?))`, file, string(text))
}

// ThinReleased thins the lists a hold kept every version of that no hold covers
// any more, and says how many versions went.
func (w *Writer) ThinReleased(int) (int64, error) {
	many := `SELECT list FROM list_versions GROUP BY list HAVING count(*) > ?1`
	lists, err := w.numbers(many+` EXCEPT SELECT * FROM `+heldLists(many), mostListVersions)
	if err != nil {
		return 0, err
	}
	var went int64
	for _, list := range lists {
		some, err := w.thin(list)
		if err != nil {
			return went, err
		}
		went += some
	}
	return went, nil
}

// outOfHistory are the versions of a list that are kept for a hold alone: those
// its history let go of the last time it was looked through.
func (store *Store) outOfHistory(ctx context.Context, file int64) ([]int64, error) {
	var last, whole int64
	err := store.db.QueryRowContext(ctx, newestQuery, file).Scan(&last, &whole)
	if err != nil || last <= mostListVersions {
		return nil, err
	}
	var many int64
	if err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM list_versions WHERE list = ?`, file).Scan(&many); err != nil || many <= mostListVersions {
		return nil, err
	}
	return goingOf(whole)(store.db.QueryContext(ctx, versionsQuery, file, last-last%thinnedEvery))
}

const (
	// newestQuery is a list's newest version and its last kept whole.
	newestQuery = `SELECT ifnull((SELECT max(version) FROM list_versions WHERE list = ?1), 0), ifnull((SELECT whole FROM lists WHERE file = ?1), 0)`
	// versionsQuery is a list's versions up to one, the newest first.
	versionsQuery = `SELECT version, edited_at, substr(state, 1, 9) FROM list_versions WHERE list = ? AND version <= ? ORDER BY version DESC`
)

// goingOf reads which of a list's versions (versionsQuery) its history lets go
// of: none of few enough. One kept whole stays while another goes by it, and so
// does the last kept whole, which the next go by.
func goingOf(whole int64) func(*sql.Rows, error) ([]int64, error) {
	return func(rows *sql.Rows, err error) ([]int64, error) {
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		versions, goesBy := []keptVersion{}, map[int64]int64{}
		for rows.Next() {
			one, head := keptVersion{}, []byte{}
			if err := rows.Scan(&one.version, &one.at, &head); err != nil {
				return nil, err
			}
			if len(head) == 9 && head[0] == partMark {
				goesBy[one.version] = int64(binary.BigEndian.Uint64(head[1:]))
			}
			versions = append(versions, one)
		}
		if err := rows.Err(); err != nil || len(versions) <= mostListVersions {
			return nil, err
		}
		staying := map[int64]bool{whole: true}
		for _, one := range keptOf(versions) {
			staying[one.version], staying[goesBy[one.version]] = true, true
		}
		going := []int64{}
		for _, one := range versions {
			if !staying[one.version] {
				going = append(going, one.version)
			}
		}
		return going, nil
	}
}

// keptVersion is a version by when it was last edited.
type keptVersion struct{ version, at int64 }

// keptOf are those of a list's versions, the newest first, that are kept.
func keptOf(versions []keptVersion) []keptVersion {
	kept, earlier := versions[:newestListVersions:newestListVersions], versions[newestListVersions:]
	for _, tier := range []struct{ seconds, most int64 }{{3600, hourlyListVersions}, {24 * 3600, dailyListVersions}} {
		var many int64
		for len(earlier) > 0 && many < tier.most {
			if one := earlier[0]; one.at/tier.seconds != kept[len(kept)-1].at/tier.seconds {
				kept, many = append(kept, one), many+1
			}
			earlier = earlier[1:]
		}
	}
	return kept
}
