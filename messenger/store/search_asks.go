package store

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	"leafen.org/leafen/internal/searchengine"
)

// asks is what an index is asked for: words, one word of each clause, phrases,
// and what it is without, each word ending as ends says (search_words.go).
type asks struct {
	words            []string
	clauses          [][]string
	phrases, without []string
	ends             func(folded string) ending
}

// asks are a message search's.
func (query Query) asks() asks {
	return asks{words: query.words(), clauses: query.clauses(), phrases: query.Phrases, without: query.Without, ends: query.ends()}
}

func (asks asks) word(folded string) wordAsked {
	how := asks.ends(folded)
	return wordAsked{word: folded, ends: how, forms: how == endsWord}
}

// read reads what an index holds of the words asked.
func (asks asks) read(ctx context.Context, conn *sql.Conn, index string) (wordsRead, error) {
	words := append(wordsOf(asks.phrases), wordsOf(asks.without)...)
	for _, folded := range slices.Concat(append([][]string{asks.words}, asks.clauses...)...) {
		words = append(words, asks.word(folded))
	}
	return readWords(ctx, conn, index, words)
}

// match is the full-text match of them all: every word, in the written columns
// or the search terms; one word of every clause; every phrase in the written
// columns; and none of those it is without. It is "" when it asks for no word
// and no phrase.
func (asks asks) match(read wordsRead, written string) string {
	match := strings.Join(asks.terms(read, written, nil), " AND ")
	if match == "" {
		return ""
	}
	if none := asks.none(read, written, nil); none != "" {
		match = "(" + match + ") NOT (" + none + ")"
	}
	return match
}

// terms is each thing a match asks — a word, one of a clause's, a phrase —, in
// the same order of whichever index it is asked: beside it, of messages,
// whoever of called it names.
func (asks asks) terms(read wordsRead, written string, called []Called) []string {
	terms := []string{}
	term := func(folded string) string {
		return orCalled("{"+written+" search_terms} : "+read.term(asks.word(folded)), calledBy(called, folded, asks.ends(folded)))
	}
	for _, folded := range asks.words {
		terms = append(terms, term(folded))
	}
	for _, clause := range asks.clauses {
		any := []string{}
		for _, folded := range clause {
			any = append(any, "("+term(folded)+")")
		}
		terms = append(terms, "("+strings.Join(any, " OR ")+")")
	}
	for _, phrase := range asks.phrases {
		term, columns := read.phrase(phrase), written
		if term == "" {
			continue
		}
		// One of one word of a joined script is found as the word is.
		if one, single := wordOf(phrase); single && searchengine.PairedWord(one.word) {
			columns += " search_terms"
		}
		terms = append(terms, orCalled("{"+columns+"} : "+term, calledBy(called, phrase, phraseEnds(phrase))))
	}
	return terms
}

// none matches what holds any of the words or phrases a search is without, or
// calls on whoever of called they name, "" for none.
func (asks asks) none(read wordsRead, written string, called []Called) string {
	terms := []string{}
	for _, one := range asks.without {
		if term := read.phrase(one); term != "" {
			terms = append(terms, orCalled("{"+written+" search_terms} : "+term, calledBy(called, one, phraseEnds(one))))
		}
	}
	return strings.Join(terms, " OR ")
}

// leaving reads what a search is without as the indexes of the messages and of
// their files' names are asked for it.
func (query *Query) leaving(ctx context.Context, conn *sql.Conn) error {
	without := asks{without: query.Without}
	if len(query.Without) == 0 {
		return nil
	}
	read, err := without.read(ctx, conn, "messages_fts")
	if err != nil {
		return err
	}
	query.noneSaid = without.none(read, "text", query.Called)
	if query.Said {
		return nil
	}
	if read, err = without.read(ctx, conn, "files_fts"); err == nil {
		query.noneNamed = without.none(read, fileNames, nil)
	}
	return err
}
