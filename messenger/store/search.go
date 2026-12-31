package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/searchengine"
)

// Search orders.
const (
	// SearchRecent is newest first (oldest first with Oldest).
	SearchRecent = "recent"
	// SearchRelevant ranks the matches the person may see by how well they
	// match, the newest RelevantWindow first, then the window before it, as
	// the server's shared search engine ranks (searchengine.Ranking).
	SearchRelevant = "relevant"
)

// RelevantWindow is how many of the newest matches a relevant search ranks
// (the shared search engine's window).
const RelevantWindow = searchengine.RelevantWindow

// Query is a message search, its words and filters already read from what
// the person typed.
type Query struct {
	// Words must all be in a message, each as a message search finds a word
	// (search_words.go): a word of letters whole or by its English stem, one
	// typed with a "*" by its start, a word of Hangul by its pairs, a Korean word
	// by its morphemes too.
	Words []string
	// Phrases must each stand in a message as written, their words in that
	// order, and one of a word alone as a word does but for its English forms and
	// a number written onto another word (search_words.go).
	Phrases []string
	// Without and WithoutPhrases leave out whatever a search of any of these
	// words, or of these phrases, finds.
	Without, WithoutPhrases []string
	// In keeps to these conversations, From to these senders; Out leaves
	// these conversations out (the searcher's own choice).
	In, From, Out []int64
	// To keeps to what was said to all these people in a direct message,
	// theirs or a group's, by someone else.
	To []int64
	// Clauses are lists of words, one of each in a message.
	Clauses [][]string
	// Called are those a message may call on whose names the searcher sees,
	// people and user groups, and with them the channels they read
	// (channelsCalled): a word or a phrase in one's name finds what calls on
	// them too, and one to leave out leaves it out (search_called.go).
	Called []Called
	// reads are the conversations the searcher reads (SearchPage).
	reads string
	// noneSaid and noneNamed match what is Without in what messages say and in
	// their files' names (leaving), "" for nothing.
	noneSaid, noneNamed string
	// Lines are the words the searcher's screen says some lines in: they are
	// found by those too (search_said_lines.go).
	Lines LineWords
	// First is a conversation whose matches a relevant search puts before
	// the others of its window, 0 for none.
	First int64
	// With keeps to messages with this person: those naming them, those of
	// their direct messages and those of threads they replied in; WithID is
	// their ID.
	With   int64
	WithID string
	// After and Before keep to message times between them, 0 for no bound.
	After, Before int64
	// Said keeps to what messages say: their files' names aren't looked at.
	Said bool
	// Has keeps to messages with all these marks; Threads to threads: their
	// replies and the messages they answer.
	Has     int
	Threads bool
	// Kept is what else it keeps to (search_kept.go).
	Kept
	// Except are what no message found may be (-from:, -in:, -has: …), each
	// what one modifier alone would keep to (search_filters.go).
	Except []Query
	Order  string
	// Oldest turns a recent search's order: the oldest first.
	Oldest bool
	// Count asks how many messages were found in all.
	Count bool
	// Limit is how many a page holds, Offset how many come before it.
	Limit, Offset int
}

// newestFirst and oldestFirst are the ends of an ORDER BY.
const newestFirst, oldestFirst = " DESC", " ASC"

// order is how a query's messages are read: the newest first, or a recent
// search turned.
func (query Query) order() string {
	if query.Oldest && query.Order != SearchRelevant {
		return oldestFirst
	}
	return newestFirst
}

// words are a query's words as its match asks them.
func (query Query) words() []string { return folded(query.Words) }

func folded(given []string) []string {
	words := []string{}
	for _, word := range given {
		words = append(words, strings.Fields(searchengine.Fold(strings.TrimSuffix(word, "*")))...)
	}
	return words
}

// startedWords are the folded words of those typed with a "*" after them
// ("rep*"), found by their start as a wildcard finds them: the last word each
// folds to.
func startedWords(given []string) map[string]bool {
	started := map[string]bool{}
	for _, word := range given {
		if parts := folded([]string{word}); strings.HasSuffix(word, "*") && len(parts) > 0 {
			started[parts[len(parts)-1]] = true
		}
	}
	return started
}

// ends is where each of a message search's folded words ends.
func (query Query) ends() func(folded string) ending {
	started := startedWords(slices.Concat(append([][]string{query.Words, query.Without}, query.Clauses...)...))
	return func(folded string) ending {
		if started[folded] {
			return endsAnywhere
		}
		return endsWord
	}
}

// clauses are a query's clauses as its match asks them, those of no word
// left out.
func (query Query) clauses() [][]string {
	clauses := [][]string{}
	for _, clause := range query.Clauses {
		if words := folded(clause); len(words) > 0 {
			clauses = append(clauses, words)
		}
	}
	return clauses
}

// slackPhrases is how a message search finds a phrase in quotes, as it is
// ranked by: its words whole, in that order, and a phrase of one word of
// Korean, Chinese or Japanese as the word is found ("나무" finds "사과나무를",
// "주간 보고" not "주간 보고를").
const slackPhrases = searchengine.PhraseOneWord

// phrased is whether a phrase asks for any word.
func phrased(phrase string) bool {
	return len(searchengine.Words(searchengine.Fold(phrase))) > 0
}

// SearchPage is a page of a search's messages and how many it found in all:
// More says there are more than Total, which is counted to SearchCountMost;
// Kept are the lines found by the words they keep, not by the screen's
// (LineWords), by their numbers.
type SearchPage struct {
	Messages []Stored
	Kept     map[int64]bool
	Total    int
	More     bool
}

const (
	// SearchCountMost is the most a search counts of what it found.
	SearchCountMost = 1000
	// searchReadMost is how many matches of its words a search reads for its
	// count, however few of them its person may see.
	searchReadMost = 20000
)

// Search finds the messages a person may read that match a query: those of
// the conversations they are in and of the public channels of the
// workspaces they are in. A query of nothing but words to leave out finds
// nothing.
func (store *Store) Search(ctx context.Context, viewer int64, query Query) ([]Stored, error) {
	page, err := store.SearchPage(ctx, viewer, query)
	return page.Messages, err
}

// SearchPage is Search with how many it found, when the query counts them.
func (store *Store) SearchPage(ctx context.Context, viewer int64, query Query) (SearchPage, error) {
	worded := len(query.words())+len(query.clauses()) > 0 || slices.ContainsFunc(query.Phrases, phrased)
	filtered := len(query.In) > 0 || len(query.From) > 0 || len(query.To) > 0 || query.With != 0 || query.After > 0 || query.Before > 0 || query.Has != 0 || query.Threads || query.Kept.any()
	if (!worded && !filtered) || query.Limit <= 0 {
		return SearchPage{Messages: []Stored{}}, nil
	}
	conversations, err := store.readable(ctx, viewer)
	if err != nil {
		return SearchPage{}, err
	}
	query.reads = numberList(conversations)
	channels, err := store.channelsCalled(ctx, query.reads, query)
	if err != nil {
		return SearchPage{}, err
	}
	query.Called = slices.Concat(query.Called, channels)
	if len(query.In) > 0 {
		conversations = slices.DeleteFunc(conversations, func(one int64) bool { return !slices.Contains(query.In, one) })
	}
	if len(query.Out) > 0 && len(query.In) == 0 {
		conversations = slices.DeleteFunc(conversations, func(one int64) bool { return slices.Contains(query.Out, one) })
	}
	if query.narrowed() {
		if conversations, err = store.narrow(ctx, viewer, conversations, query.Kept); err != nil {
			return SearchPage{}, err
		}
	}
	if conversations, err = store.placesExcept(ctx, viewer, conversations, query.Except); err != nil {
		return SearchPage{}, err
	}
	if len(conversations) == 0 {
		return SearchPage{Messages: []Stored{}}, nil
	}
	query.viewer = viewer
	// The words' starts are read and asked on one connection, whose
	// temporary schema holds the index's vocabulary (searchengine.ReadHeld).
	conn, err := store.db.Conn(ctx)
	if err != nil {
		return SearchPage{}, err
	}
	defer conn.Close()
	if err := query.leaving(ctx, conn); err != nil {
		return SearchPage{}, err
	}
	if !worded {
		return store.browse(ctx, conn, query, conversations)
	}
	asked := func(index, written string, called []Called) ([]string, error) {
		asks := query.asks()
		read, err := asks.read(ctx, conn, index)
		return asks.terms(read, written, called), err
	}
	said, err := asked("messages_fts", "text", query.Called)
	if err != nil {
		return SearchPage{}, err
	}
	match, all := strings.Join(said, " AND "), ""
	if none := query.noneSaid; none != "" {
		match, all = "("+match+") NOT ("+none+")", "("+match+") AND ("+none+")"
	}
	filters := query.filters()
	places := numberList(conversations)
	filters.add(`m.conversation IN (SELECT value FROM json_each(?))`, places)
	store.unnamed(filters, query)
	query.unsaid(filters)
	saying := query.linesHold(filters)
	query.told(saying, query.asking())
	found := finding{conn: conn, order: query.order(), named: []int64{}, args: append([]any{match}, saying.args...),
		from: ` FROM messages_fts CROSS JOIN messages AS m ON m.id = messages_fts.rowid WHERE messages_fts MATCH ? AND ` + saying.all()}
	// Beside those the words' index finds, as many as the page needs, some more
	// for files shared again, later than they came; or as many windows as it is
	// in, no fewer than a search counts.
	most, beside := query.Offset+query.Limit+sharedAgainMost, map[int64]string{}
	if query.Count || query.Order == SearchRelevant {
		most = max((query.Offset+query.Limit+RelevantWindow-1)/RelevantWindow*RelevantWindow, SearchCountMost+1)
	}
	if !query.Said {
		names, err := asked("files_fts", fileNames, nil)
		if err != nil {
			return SearchPage{}, err
		}
		if beside, err = store.named(ctx, conn, query, names, said, filters, places, most); err != nil {
			return SearchPage{}, err
		}
	}
	if all != "" {
		// Looked for among as many as a count reads, for a page alone a window.
		among := RelevantWindow
		if query.Count {
			among = searchReadMost
		}
		only, args := query.onlyUntold()
		kept, err := readSet(ctx, conn, `SELECT m.id FROM (SELECT rowid FROM messages_fts WHERE messages_fts MATCH ? ORDER BY rowid`+query.order()+` LIMIT `+strconv.Itoa(among)+`) AS hit
			CROSS JOIN messages AS m ON m.id = hit.rowid WHERE `+only+` AND `+saying.all()+` LIMIT `+strconv.Itoa(most), slices.Concat([]any{all}, args, saying.args)...)
		if err != nil {
			return SearchPage{}, err
		}
		for id := range kept {
			beside[id] += ""
		}
	}
	lines, err := query.saidLines(ctx, conn, said, filters, most)
	if err != nil {
		return SearchPage{}, err
	}
	page := SearchPage{Messages: []Stored{}, Kept: map[int64]bool{}}
	for _, one := range lines {
		beside[one.id] += one.screen
		page.Kept[one.id] = one.screen == ""
	}
	found.nameThem(beside)
	if query.Order == SearchRelevant {
		page.Messages, err = relevant(ctx, query, &found)
	} else {
		page.Messages, err = found.read(ctx, query.Limit, query.Offset)
	}
	if err != nil || !query.Count {
		return page, err
	}
	// Those found beside the words' index, and the others.
	if page.Total = len(found.named); page.Total > SearchCountMost {
		page.Total, page.More = SearchCountMost, true
		return page, nil
	}
	if err := conn.QueryRowContext(ctx, `SELECT count(*) + ? FROM (SELECT 1 FROM (SELECT rowid FROM messages_fts WHERE messages_fts MATCH ?
		ORDER BY rowid DESC LIMIT `+strconv.Itoa(searchReadMost)+`) AS hit CROSS JOIN messages AS m ON m.id = hit.rowid WHERE `+saying.all()+
		` AND m.id NOT IN (SELECT value FROM json_each(?)) LIMIT `+strconv.Itoa(SearchCountMost+1)+`)`,
		append(append([]any{page.Total}, found.args...), numberList(found.named))...).Scan(&page.Total); err != nil {
		return SearchPage{}, err
	}
	if page.Total > SearchCountMost {
		page.Total, page.More = SearchCountMost, true
		return page, nil
	}
	// Fewer than that among the newest matches: all of them, unless there
	// are matches older than those read.
	err = conn.QueryRowContext(ctx, `SELECT count(*) > `+strconv.Itoa(searchReadMost)+` FROM (SELECT 1 FROM messages_fts WHERE messages_fts MATCH ?
		LIMIT `+strconv.Itoa(searchReadMost+1)+`)`, match).Scan(&page.More)
	page.Total = max(page.Total, query.Offset+len(page.Messages))
	return page, err
}

// relevant reads a relevant search's page: its newest matches a window at a
// time (RelevantWindow), each ranked — the first window's best match first,
// the next window's after the first's last — as the shared engine's index
// reads one.
func relevant(ctx context.Context, query Query, all *finding) ([]Stored, error) {
	found, called := []Stored{}, namesCalled(query.Called)
	for window := query.Offset / RelevantWindow; len(found) < query.Limit; window++ {
		read, err := all.read(ctx, RelevantWindow, window*RelevantWindow)
		if err != nil {
			return nil, err
		}
		skip := max(query.Offset-window*RelevantWindow, 0)
		words := slices.Concat(append([][]string{query.Words}, query.Clauses...)...)
		ranked := rank(read, called(read, all.names), words, query.Phrases, query.First, skip+query.Limit-len(found))
		found = append(found, ranked[min(skip, len(ranked)):]...)
		if len(read) < RelevantWindow {
			break
		}
	}
	return found, nil
}

func readStored(ctx context.Context, conn *sql.Conn, query string, args ...any) ([]Stored, error) {
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []Stored{}
	for rows.Next() {
		message, err := scanStored(rows)
		if err != nil {
			return nil, err
		}
		found = append(found, message)
	}
	return found, rows.Err()
}

// HoldsHangul says whether any of the newest messages are written in Hangul.
func (store *Store) HoldsHangul(ctx context.Context) (bool, error) {
	holds := false
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM (SELECT text FROM messages ORDER BY id DESC LIMIT 500) WHERE text GLOB '*[가-힣]*')`).Scan(&holds)
	return holds, err
}

// clauses are conditions and their arguments, in the order they stand.
type clauses struct {
	parts []string
	args  []any
}

func (where *clauses) add(part string, args ...any) {
	where.parts, where.args = append(where.parts, part), append(where.args, args...)
}

func (where *clauses) all() string { return strings.Join(where.parts, " AND ") }

func numberList(numbers []int64) string {
	list, _ := json.Marshal(numbers)
	return string(list)
}

// rank orders found messages, newest first, by how well they match the
// words and phrases, as the server's shared search engine ranks
// (searchengine.Ranking: BM25 within the window) — those of the conversation
// first before the others —, and keeps the first limit.
func rank(found []Stored, names map[int64]string, words, phrases []string, first int64, limit int) []Stored {
	ranking := searchengine.NewRanking(searchengine.Query{Words: words, Phrases: phrases, PhraseRule: slackPhrases})
	for _, message := range found {
		// A channel's name counts by what it is called now (namesCalled).
		text := ChannelNamed.ReplaceAllString(message.Text, "<#$1>")
		ranking.Add(searchengine.Field{Text: searchengine.Fold(text), Weight: 1}, searchengine.Field{Text: searchengine.Fold(names[message.ID]), Weight: 1})
	}
	ranked := make([]Stored, 0, min(limit, len(found)))
	order := ranking.Order()
	if first != 0 {
		slices.SortStableFunc(order, func(a, b int) int {
			here := func(at int) int {
				if found[at].Conversation == first {
					return 0
				}
				return 1
			}
			return here(a) - here(b)
		})
	}
	for _, index := range order {
		if len(ranked) == limit {
			break
		}
		ranked = append(ranked, found[index])
	}
	return ranked
}

// readable are the conversations a person may read messages of: those they
// are in, the public channels of the workspaces they are a member (not a
// guest) of, and the public channels of their organizations that every
// workspace has.
func (store *Store) readable(ctx context.Context, viewer int64) ([]int64, error) {
	rows, err := store.db.QueryContext(ctx, store.readableSetHere("?1"), viewer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	readable := []int64{}
	for rows.Next() {
		var conversation int64
		if err := rows.Scan(&conversation); err != nil {
			return nil, err
		}
		readable = append(readable, conversation)
	}
	return readable, rows.Err()
}
