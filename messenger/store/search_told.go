package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"modernc.org/sqlite"

	"leafen.org/leafen/internal/searchengine"
)

// A message may have a channel's name beside its ID ("<#ID|name>", as an app
// wrote it or an export brought it), and whoever reads the message needn't read
// that channel: there they are told no name. The index holds the name among the
// message's words, so a message that has one is found, counted and left out by
// what its searcher is told of it alone: no word says, by an answer or by a
// number, what a channel they don't read is called.

// ChannelNamed is a channel's mention with its name in it.
var ChannelNamed = regexp.MustCompile(`<#([A-Z0-9]+)\|[^<>]+>`)

// sought is one thing a search asks as it is looked for in a text: words in a
// row, any of Rows, or a call on any of Calls.
type sought struct {
	Rows  []soughtRow `json:"rows"`
	Calls []string    `json:"calls"`
}

// soughtRow are words that stand in a row, and where the last ends; Quoted are
// a phrase's, which stand as written.
type soughtRow struct {
	Words  []string `json:"words"`
	Ends   ending   `json:"ends"`
	Quoted bool     `json:"quoted,omitempty"`
}

func (one *sought) row(asked string, how ending) {
	words := searchengine.Words(searchengine.Fold(asked))
	if len(words) == 0 {
		return
	}
	one.Rows = append(one.Rows, soughtRow{Words: words, Ends: how})
	if len(words) == 1 && how == endsWord {
		for _, form := range searchengine.EnglishStemWholeForms(words[0]) {
			one.Rows = append(one.Rows, soughtRow{Words: []string{form}})
		}
	}
}

func (one *sought) quote(phrase string) {
	if words := searchengine.Words(searchengine.Fold(phrase)); len(words) > 0 {
		one.Rows = append(one.Rows, soughtRow{Words: words, Ends: phraseEnds(phrase), Quoted: len(words) > 1 || !searchengine.PairedWord(words[0])})
	}
}

// sought is an asking as it is looked for in a text.
func (one asking) sought() sought {
	found := sought{Calls: one.called}
	for _, word := range one.words {
		found.row(word, one.ends(word))
	}
	found.quote(one.phrase)
	return found
}

// told is a message's text as it is looked through: folded, its words, and
// what the index holds beside them, each read once it is needed.
type told struct {
	text, folded, joined string
	words, grams         string
}

// reading is a text to look through.
func reading(text string) *told {
	folded := foldedText(text)
	return &told{text: text, folded: folded, joined: strings.ReplaceAll(folded, " ", "")}
}

func (text *told) holds(row soughtRow) bool {
	// What the index holds is parts of the text, some with its spaces left out.
	if word := row.Words[0]; !strings.Contains(text.folded, word) && !strings.Contains(text.joined, word) {
		return false
	}
	if text.words == "" {
		text.words = strings.Join(searchengine.Words(text.folded), " ")
	}
	if names(text.words, row.Words, row.Ends) {
		return true
	}
	if row.Quoted {
		return false
	}
	if text.grams == "" {
		text.grams = searchTerms(text.text)
	}
	return names(text.grams, row.Words, row.Ends)
}

// foldedText is searchengine.Fold, at once where a text's letters are those of
// ASCII and Hangul: it only makes them small.
func foldedText(text string) string {
	for _, r := range text {
		if r >= utf8.RuneSelf && (r < '가' || r > '힣') {
			return searchengine.Fold(text)
		}
	}
	return strings.ToLower(text)
}

// saysAll is whether a text says each of what is asked with the names of some
// channels left out of it.
func saysAll(text string, untold func(channel string) bool, asked []sought) bool {
	text = ChannelNamed.ReplaceAllStringFunc(text, func(mention string) string {
		channel, _, _ := strings.Cut(strings.TrimPrefix(mention, "<#"), "|")
		if untold(channel) {
			return "<#" + channel + ">"
		}
		return mention
	})
	read := reading(text)
	return !slices.ContainsFunc(asked, func(one sought) bool {
		return !slices.ContainsFunc(one.Rows, read.holds) &&
			!slices.ContainsFunc(one.Calls, func(id string) bool { return strings.Contains(text, id+">") || strings.Contains(text, id+"|") })
	})
}

// askedLast is what a search asks as it was read last: the same for each
// message of a search.
var askedLast atomic.Pointer[askedRead]

type askedRead struct {
	list  string
	asked []sought
}

func soughtRead(list string) ([]sought, error) {
	if last := askedLast.Load(); last != nil && last.list == list {
		return last.asked, nil
	}
	read := askedRead{list: strings.Clone(list)}
	if err := json.Unmarshal([]byte(list), &read.asked); err != nil {
		return nil, err
	}
	askedLast.Store(&read)
	return read.asked, nil
}

// leafen_messenger_named are the IDs of the channels a message's text has the
// names of. leafen_messenger_says is whether the text says each of what it was
// found by without the names of the channels given — as it does where there are
// none —, or, for NULL, without any channel's.
func init() {
	sqlite.MustRegisterDeterministicScalarFunction("leafen_messenger_named", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		text, _ := args[0].(string)
		ids := []string{}
		for _, one := range ChannelNamed.FindAllStringSubmatch(text, -1) {
			ids = append(ids, one[1])
		}
		return textList(ids), nil
	})
	sqlite.MustRegisterDeterministicScalarFunction("leafen_messenger_says", 3, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		text, _ := args[0].(string)
		list, _ := args[1].(string)
		asked, err := soughtRead(list)
		if err != nil {
			return nil, err
		}
		names, some := args[2].(string)
		if !some {
			return saysAll(text, func(string) bool { return true }, asked), nil
		}
		untold := []string{}
		if err := json.Unmarshal([]byte(names), &untold); err != nil {
			return nil, err
		}
		return len(untold) == 0 || saysAll(text, func(channel string) bool { return slices.Contains(untold, channel) }, asked), nil
	})
}

const (
	// namesChannel is that the message at m has the name of a channel.
	namesChannel = `m.text GLOB '*<#[A-Z0-9]*|[^>]*'`
	// readChannel is that a channel named (one) is one the searcher reads.
	readChannel = `EXISTS (SELECT 1 FROM conversations AS c WHERE c.id = one.value AND +c.pk IN (SELECT value FROM json_each(?)))`
	// saysTold is that the message at m, which has one, says what is asked to
	// the searcher: with no channel's name in it, or with those they read.
	saysTold = `(leafen_messenger_says(m.text, ?, NULL) OR (EXISTS (SELECT 1 FROM json_each(leafen_messenger_named(m.text)) AS one WHERE ` + readChannel + `)
		AND leafen_messenger_says(m.text, ?, (SELECT json_group_array(one.value) FROM json_each(leafen_messenger_named(m.text)) AS one WHERE NOT ` + readChannel + `))))`
)

// saysArgs are the arguments of saysTold.
func (query Query) saysArgs(asked ...sought) []any {
	list, _ := json.Marshal(asked)
	return []any{string(list), query.reads, string(list), query.reads}
}

// told keeps the messages found by what a search asks to those that say it to
// its searcher.
func (query Query) told(where *clauses, asked []asking) {
	things := []sought{}
	for _, one := range asked {
		things = append(things, one.sought())
	}
	where.add(`(NOT (`+namesChannel+`) OR `+saysTold+`)`, query.saysArgs(things...)...)
}

// without is what a search is without, any of it.
func (query Query) without() sought {
	either, ends := sought{}, query.ends()
	for _, word := range folded(query.Without) {
		either.row(word, ends(word))
		either.Calls = append(either.Calls, calledBy(query.Called, word, ends(word))...)
	}
	for _, phrase := range query.WithoutPhrases {
		either.quote(phrase)
		either.Calls = append(either.Calls, calledByPhrase(query.Called, phrase)...)
	}
	return either
}

// onlyUntold is that a message at m holding what a search is without holds it
// in such a name alone: to its searcher it doesn't, and isn't left out.
func (query Query) onlyUntold() (string, []any) {
	return `(` + namesChannel + ` AND NOT ` + saysTold + `)`, query.saysArgs(query.without())
}

// tellNothing drops from messages holding one thing asked those that don't say
// it to the searcher.
func (query Query) tellNothing(ctx context.Context, conn *sql.Conn, found map[int64]bool, one asking) error {
	if len(found) == 0 {
		return nil
	}
	untold, err := readSet(ctx, conn, `SELECT m.id FROM json_each(?) AS found CROSS JOIN messages AS m ON m.id = found.value WHERE `+namesChannel+` AND NOT `+saysTold,
		append([]any{numberList(slices.Collect(maps.Keys(found)))}, query.saysArgs(one.sought())...)...)
	for id := range untold {
		delete(found, id)
	}
	return err
}
