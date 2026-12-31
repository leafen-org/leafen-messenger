package store

import (
	"database/sql"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"leafen.org/leafen/internal/searchengine"
)

// What the indexes hold of a text beside the text itself. An index reads the
// words of a message, or of a file's name, by itself, as they stand: in small
// letters and without the accents of Latin letters, but no more. A search
// folds the words it asks (searchengine.Fold), and folds more: full-width
// letters and digits, half-width kana, ß, ø, й, the marks of Greek, Hebrew and
// Arabic. So beside the engine's own terms (searchengine.Grams), what is kept
// for a text (search_terms) is each of its words the index reads otherwise
// than a search does, folded, and the lines they stand in, for a phrase in
// quotes; and what follows a number written onto the word before it.

// asWritten starts a word of a line kept folded, in its order there, so that a
// phrase in quotes is found in what was written and not among the terms beside
// it: a private-use character, which no word a person types starts, apart from
// the engine's own (searchengine.WholeMark, MorphemeMark).
const asWritten = '\uE0F0'

// numberedMost is how many characters are kept of a word from a number inside
// it: one of numbers and letters by turns has as many of them as it is long.
const numberedMost = 32

// searchTerms is what an index holds beside a text it holds as it stands.
func searchTerms(text string) string {
	terms := &strings.Builder{}
	terms.WriteString(searchengine.Grams(searchengine.Fold(text)))
	writeOwnTerms(terms, text)
	return strings.TrimSpace(terms.String())
}

// textTerms is what an index holds of a text it holds nothing else of, as a
// canvas's words, beside its title.
func textTerms(text string) string {
	folded := searchengine.Fold(text)
	terms := &strings.Builder{}
	terms.WriteString(searchengine.Grams(folded))
	for line := range strings.SplitSeq(folded, "\n") {
		writeLine(terms, line, func(string) bool { return true })
		writeNumbered(terms, line)
	}
	return strings.TrimSpace(terms.String())
}

func writeOwnTerms(terms *strings.Builder, text string) {
	apart, numbered := apartIn(text)
	if !apart && !numbered {
		return
	}
	for line := range strings.SplitSeq(text, "\n") {
		folded := ""
		if apart {
			otherwise := map[string]bool{}
			for part := range strings.FieldsFuncSeq(line, unicode.IsSpace) {
				if !readAlike(part) {
					for _, word := range searchengine.Words(searchengine.Fold(part)) {
						otherwise[word] = true
					}
				}
			}
			if folded = searchengine.Fold(line); len(otherwise) > 0 {
				writeLine(terms, folded, func(word string) bool { return otherwise[word] })
			}
		} else {
			folded = strings.ToLower(line)
		}
		writeNumbered(terms, folded)
	}
}

// apartIn is whether a text has any letter an index may read otherwise than a
// search, and any number that may be written onto a word: most have neither.
func apartIn(text string) (apart, numbered bool) {
	joined := false
	for _, r := range text {
		switch {
		case r < utf8.RuneSelf:
			numbered = numbered || joined && r >= '0' && r <= '9'
			joined = false
		case hangulSyllable(r):
			joined = true
		default:
			return true, true
		}
	}
	return false, numbered
}

func hangulSyllable(r rune) bool { return r >= '가' && r <= '힣' }

// readAlike is whether an index reads the words of a part of a text as a search
// folds them.
func readAlike(part string) bool {
	if !norm.NFC.IsNormalString(part) {
		return false
	}
	for _, r := range part {
		if r >= utf8.RuneSelf && !hangulSyllable(r) && !accented(r) && !letterAlike(r) && !spacing(r) {
			return false
		}
	}
	return true
}

// letterAlike is a letter, digit or mark an index reads as a search folds it. It
// makes the letters of later Unicode small no more.
func letterAlike(r rune) bool {
	if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) || r > lastSmall && unicode.IsUpper(r) {
		return false
	}
	one := string(r)
	return searchengine.Fold(one) == strings.ToLower(one)
}

// lastSmall is the last capital letter before those an index may not make small.
const lastSmall = '\u0526'

// spacing is whether a character that is no letter, digit or mark stands between
// words to an index too: the punctuation of most scripts does, and a sign or an
// emoji it doesn't know is part of the word beside it ("₽100").
func spacing(r rune) bool {
	return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) && unicode.Is(spacingSigns, r)
}

var spacingSigns = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0x00A0, Hi: 0x00B1, Stride: 1}, {Lo: 0x00B4, Hi: 0x00B8, Stride: 1}, {Lo: 0x00BB, Hi: 0x00BB, Stride: 1}, {Lo: 0x00BF, Hi: 0x00BF, Stride: 1},
		{Lo: 0x2000, Hi: 0x2063, Stride: 1}, {Lo: 0x20A0, Hi: 0x20A7, Stride: 1}, {Lo: 0x20A9, Hi: 0x20B9, Stride: 1}, {Lo: 0x2190, Hi: 0x21FF, Stride: 1},
		{Lo: 0x2500, Hi: 0x26FF, Stride: 1}, {Lo: 0x3000, Hi: 0x3004, Stride: 1}, {Lo: 0x3008, Hi: 0x3020, Stride: 1}, {Lo: 0xFF01, Hi: 0xFF65, Stride: 1},
	},
	LatinOffset: 4,
}

// accented is a Latin letter with nothing but accents on it, which an index
// reads as that letter: é, ế, not ø or ß.
func accented(r rune) bool {
	first, size := utf8.DecodeRuneInString(norm.NFD.String(string(r)))
	if first >= utf8.RuneSelf || !unicode.IsLetter(first) {
		return false
	}
	for _, mark := range norm.NFD.String(string(r))[size:] {
		if !unicode.Is(unicode.Mn, mark) {
			return false
		}
	}
	return true
}

// writeLine writes the words of a folded line in their order, for phrases, and
// those a search may ask for by themselves: of a joined script alone they stand
// among the engine's pairs.
func writeLine(terms *strings.Builder, line string, asked func(word string) bool) {
	words := searchengine.Words(line)
	for _, word := range words {
		terms.WriteByte(' ')
		terms.WriteRune(asWritten)
		terms.WriteString(word)
	}
	for _, word := range words {
		if asked(word) && !searchengine.PairedWord(word) {
			terms.WriteByte(' ')
			terms.WriteString(word)
		}
	}
}

// writeNumbered writes the words of a folded line from each number written onto
// letters of a joined script: "7일까지" of "12월7일까지", "401호" of "제401호".
func writeNumbered(terms *strings.Builder, line string) {
	for _, word := range searchengine.Words(line) {
		for rest := range numberedIn(word) {
			terms.WriteByte(' ')
			terms.WriteString(rest)
		}
	}
}

// numberedIn goes through what a word is from each number inside it that
// follows a letter of a joined script, but a number alone, which the engine
// keeps itself.
func numberedIn(word string) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		joined := false
		for at, r := range word {
			if unicode.IsDigit(r) && joined {
				rest, count := word[at:], 0
				for end := range rest {
					if count++; count > numberedMost {
						rest = rest[:end]
						break
					}
				}
				if !searchengine.NumberWord(rest) && !yield(rest) {
					return
				}
			}
			joined = searchengine.PairedScript(r) || joined && unicode.IsMark(r)
		}
	}
}

// canvasTerms is what an index holds of a canvas beside its title: its words
// stand in no column of their own.
func canvasTerms(title, words string) string {
	return strings.TrimSpace(searchTerms(title) + " " + textTerms(words))
}

// fileTerms is what an index holds of a file beside its names, a canvas's words
// with them.
func (w *Writer) fileTerms(file int64, names string) (string, error) {
	words := ""
	if err := w.row(`SELECT words FROM canvases WHERE file = ?`, file).Scan(&words); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	return canvasTerms(names, words), nil
}
