package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"leafen.org/leafen/internal/searchengine"
)

// Where a searched word ends in what it is looked for in. An index holds what
// stands between two spaces as one word, and Korean joins its particles to the
// word before them, whatever that is written in: "401호가" is 401호 and 가,
// "PR을" PR and 을. So a word asked whole is found alone and with letters of
// such a script (searchengine.PairedScript) after it — "PR" finds "PR을", not
// "PRO", "HQ-2" finds "HQ-2를", not "HQ-21" —, and one that ends in such a
// letter itself as one of those alone is found, whatever follows: "3층" finds
// "3층에서". Whatever looks for a word asks here: the indexes (wordsRead), the
// names a message calls on and the texts read (names), and beside them the
// screen, which lights it (lit.tsx).

// ending is where the last word of what is asked ends.
type ending int

const (
	// endsWord is with a word, or before the letters joined to it.
	endsWord ending = iota
	// endsWhole is with a word alone: a phrase of more words than one.
	endsWhole
	// endsAnywhere is anywhere in a word: one typed with a "*" ("rep*").
	endsAnywhere
)

// at is whether a word of a text is a word asked, up to where it ends.
func (how ending) at(held, word string) bool {
	rest, begins := strings.CutPrefix(held, word)
	switch {
	case !begins || rest == "":
		return begins
	case how == endsWord:
		first, _ := utf8.DecodeRuneInString(rest)
		return searchengine.PairedScript(first) || endsJoined(word)
	}
	return how == endsAnywhere
}

// endsJoined is whether a word ends in a letter of a script joined to what
// follows it.
func endsJoined(word string) bool {
	last, _ := utf8.DecodeLastRuneInString(word)
	return searchengine.PairedScript(last)
}

// phraseEnds is where a phrase in quotes ends: one typed without a space as a
// word does, one of more words whole ("주간 보고" not "주간 보고를").
func phraseEnds(phrase string) ending {
	if len(strings.Fields(phrase)) == 1 {
		return endsWord
	}
	return endsWhole
}

// wordAsked is a folded word an index is asked for: where it ends, and whether
// by its other English forms too.
type wordAsked struct {
	word  string
	ends  ending
	forms bool
}

// started is whether a word is asked by its start.
func (one wordAsked) started() bool { return one.ends == endsAnywhere || endsJoined(one.word) }

// wordOf is a phrase of one word as an index is asked for it, false for one of
// more or of none.
func wordOf(phrase string) (wordAsked, bool) {
	words := searchengine.Words(searchengine.Fold(phrase))
	return wordAsked{word: strings.Join(words, " ")}, len(words) > 0 && phraseEnds(phrase) == endsWord
}

// wordsOf are the phrases of one word among some.
func wordsOf(phrases []string) []wordAsked {
	words := []wordAsked{}
	for _, phrase := range phrases {
		if one, ok := wordOf(phrase); ok {
			words = append(words, one)
		}
	}
	return words
}

// wordsRead is what an index holds of the words a search asks: the longer ones
// each starts, for those asked by their start, and the terms each is asked by
// beside its own.
type wordsRead struct {
	held   searchengine.Held
	beside map[wordAsked][]string
}

// readWords reads them, of an index named table.
func readWords(ctx context.Context, conn *sql.Conn, table string, asked []wordAsked) (wordsRead, error) {
	read, started := wordsRead{beside: map[wordAsked][]string{}}, []string{}
	for _, one := range asked {
		if one.started() {
			started = append(started, one.word)
		}
	}
	err := error(nil)
	if len(started) > 0 {
		if read.held, err = searchengine.ReadHeld(ctx, conn, table, started); err != nil {
			return read, err
		}
	}
	for _, one := range asked {
		if _, known := read.beside[one]; known || searchengine.PairedWord(one.word) {
			continue
		}
		if read.beside[one], err = besideWord(ctx, conn, table, one); err != nil {
			return read, err
		}
	}
	return read, nil
}

// besideWord are the terms a word not of a joined script alone is asked by
// beside its own.
func besideWord(ctx context.Context, conn *sql.Conn, table string, one wordAsked) ([]string, error) {
	if one.started() {
		// As a text or a file's name may be written, Hangul in its letters apart:
		// the index holds a word of more than Hangul as it stands.
		apart := norm.NFD.String(one.word)
		if apart == one.word {
			return nil, nil
		}
		if last, _ := utf8.DecodeLastRuneInString(apart); hangulEnd(last) {
			return []string{quoted(apart) + "*"}, nil
		}
		more, err := joinedAfter(ctx, conn, table, apart)
		return append(more, quoted(apart)), err
	}
	if one.forms && searchengine.NumberWord(one.word) {
		// Held by itself already, a number is found in any word.
		return nil, nil
	}
	terms := []string{}
	for _, form := range append([]string{one.word}, formsOf(one)...) {
		more, err := joinedAfter(ctx, conn, table, form)
		if err != nil {
			return nil, err
		}
		terms = append(terms, more...)
	}
	return terms, nil
}

func formsOf(one wordAsked) []string {
	if !one.forms {
		return nil
	}
	return searchengine.EnglishStemWholeForms(one.word)
}

// hangulEnd is a letter that ends a syllable of Hangul written in its letters.
func hangulEnd(r rune) bool { return r >= 0x11A8 && r <= 0x11FF }

func quoted(word string) string { return `"` + strings.ReplaceAll(word, `"`, `""`) + `"` }

// joinedWords reads, of an index's words that start with a word, those that go
// on in a letter from the first joined script's on (Thai), some of them;
// joinedLetters the letters they go on in, a word read for each.
const (
	joinedWords = `WITH RECURSIVE next(term, n) AS (
	SELECT (SELECT term FROM temp."%[1]s" WHERE term >= ?1 || char(3584) AND term <= ?1 || char(1114111) LIMIT 1), 1
	UNION ALL
	SELECT (SELECT term FROM temp."%[1]s" WHERE term >= next.term || char(1) AND term <= ?1 || char(1114111) LIMIT 1), n + 1
	FROM next WHERE next.term IS NOT NULL AND n <= ?2
)
SELECT substr(term, length(?1) + 1) FROM next WHERE term IS NOT NULL`
	joinedLetters = `WITH RECURSIVE next(term) AS (
	SELECT (SELECT term FROM temp."%[1]s" WHERE term >= ?1 || char(3584) AND term <= ?1 || char(1114111) LIMIT 1)
	UNION ALL
	SELECT (SELECT term FROM temp."%[1]s" WHERE term >= ?1 || char(unicode(substr(next.term, length(?1) + 1)) + 1) AND term <= ?1 || char(1114111) LIMIT 1)
	FROM next WHERE next.term IS NOT NULL
)
SELECT substr(term, length(?1) + 1, 1) FROM next WHERE term IS NOT NULL`
)

// joinedAfter are the terms of what an index holds with letters of a joined
// script after a word: each such word whole, read only as far as a search goes
// (searchengine.HeldMost), or, where they are many, the word with each letter
// they go on in, by its start.
func joinedAfter(ctx context.Context, conn *sql.Conn, table, word string) ([]string, error) {
	words := searchengine.Words(word)
	if len(words) == 0 || !strings.HasSuffix(word, words[len(words)-1]) {
		return nil, nil
	}
	last, vocabulary, by := words[len(words)-1], table+"_joined", ""
	if _, err := conn.ExecContext(ctx, fmt.Sprintf(`CREATE VIRTUAL TABLE IF NOT EXISTS temp."%s" USING fts5vocab(main, "%s", 'instance')`, vocabulary, table)); err != nil {
		return nil, err
	}
	found, err := readTexts(ctx, conn, fmt.Sprintf(joinedWords, vocabulary), last, searchengine.HeldMost)
	if err == nil && len(found) > searchengine.HeldMost {
		by = "*"
		found, err = readTexts(ctx, conn, fmt.Sprintf(joinedLetters, vocabulary), last)
	}
	terms := []string{}
	for _, rest := range found {
		if first, _ := utf8.DecodeRuneInString(rest); searchengine.PairedScript(first) && !hangulEnd(first) {
			terms = append(terms, quoted(word+rest)+by)
		}
	}
	return terms, err
}

// readTexts reads texts.
func readTexts(ctx context.Context, conn *sql.Conn, query string, args ...any) ([]string, error) {
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []string{}
	for rows.Next() {
		one := ""
		if err := rows.Scan(&one); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// term is a word as an index is asked for it.
func (read wordsRead) term(one wordAsked) string {
	terms := make([]string, 0, 1+len(read.beside[one]))
	switch {
	case one.started():
		terms = append(terms, read.held.Term(strings.ReplaceAll(one.word, `"`, `""`)))
	case one.forms:
		terms = append(terms, searchengine.WholeTerm(strings.ReplaceAll(one.word, `"`, `""`)))
	default:
		terms = append(terms, quoted(one.word))
	}
	if terms = append(terms, read.beside[one]...); len(terms) == 1 {
		return terms[0]
	}
	return "(" + strings.Join(terms, " OR ") + ")"
}

// phrase is a phrase as an index is asked for it, "" for one of no words.
func (read wordsRead) phrase(phrase string) string {
	one, single := wordOf(phrase)
	switch {
	case one.word == "":
		return ""
	case single:
		return read.term(one)
	}
	return quoted(one.word)
}
