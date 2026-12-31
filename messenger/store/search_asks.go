package store

import (
	"context"
	"database/sql"
	"slices"
	"strings"
)

// asks is what an index is asked for: words, one word of each clause, phrases,
// and the words and phrases it is without, each word ending as ends says
// (search_words.go).
type asks struct {
	words                            []string
	clauses                          [][]string
	phrases, without, withoutPhrases []string
	ends                             func(folded string) ending
}

// asks are a message search's.
func (query Query) asks() asks {
	return asks{words: query.words(), clauses: query.clauses(), phrases: query.Phrases, ends: query.ends()}
}

func (asks asks) word(folded string) wordAsked {
	how := asks.ends(folded)
	return wordAsked{word: folded, ends: how, forms: how == endsWord}
}

// read reads what an index holds of the words asked.
func (asks asks) read(ctx context.Context, conn *sql.Conn, index string) (wordsRead, error) {
	words := append(wordsOf(asks.phrases), wordsOf(asks.withoutPhrases)...)
	for _, folded := range slices.Concat(append([][]string{asks.words, asks.without}, asks.clauses...)...) {
		words = append(words, asks.word(folded))
	}
	return readWords(ctx, conn, index, words)
}

// match is the full-text match of them all: every word, one word of every
// clause, every phrase, and none of those it is without. It is "" when it asks
// for no word and no phrase.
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
	terms := asks.eachWord(read, written, called, asks.words)
	for _, clause := range asks.clauses {
		terms = append(terms, "(("+strings.Join(asks.eachWord(read, written, called, clause), ") OR (")+"))")
	}
	return append(terms, asks.eachPhrase(read, written, called, asks.phrases)...)
}

// none matches what a search of any of the words or phrases a search is without
// finds, "" for none.
func (asks asks) none(read wordsRead, written string, called []Called) string {
	return strings.Join(append(asks.eachWord(read, written, called, asks.without), asks.eachPhrase(read, written, called, asks.withoutPhrases)...), " OR ")
}

// eachWord is each of some folded words as an index is asked for it: in the
// written columns or the search terms.
func (asks asks) eachWord(read wordsRead, written string, called []Called, words []string) []string {
	terms := []string{}
	for _, folded := range words {
		terms = append(terms, orCalled("{"+written+" search_terms} : "+read.term(asks.word(folded)), calledBy(called, folded, asks.ends(folded))))
	}
	return terms
}

func (asks asks) eachPhrase(read wordsRead, written string, called []Called, phrases []string) []string {
	terms := []string{}
	for _, phrase := range phrases {
		if term := read.phrase(phrase, written); term != "" {
			terms = append(terms, orCalled(term, calledByPhrase(called, phrase)))
		}
	}
	return terms
}

// leaving reads what a search is without as the indexes of the messages and of
// their files' names are asked for it.
func (query *Query) leaving(ctx context.Context, conn *sql.Conn) error {
	without := asks{without: folded(query.Without), withoutPhrases: query.WithoutPhrases, ends: query.ends()}
	if len(without.without)+len(without.withoutPhrases) == 0 {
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
