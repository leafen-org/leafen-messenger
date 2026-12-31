package store

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"leafen.org/leafen/internal/searchengine"
)

// A message calls on someone by their ID ("<@ID>"), and is read with their
// name there, and names a user group ("<!subteam^ID>") and a channel ("<#ID>")
// the same way: so a search of a name finds it by the IDs of those the name is
// of. They are looked up as a search asks, never kept in the index: whoever
// is renamed is found by what they are called now, in what was said before and
// in what was brought over alike. A channel's name is one of those its searcher
// reads (channelsCalled), so no word finds a message by the name of another.

// Called is someone, a user group or a channel a message calls on, and the
// names they are read by: folded as a search's words are, with one space
// between their words.
type Called struct {
	ID    string
	Names []string
}

// calledMost is how many people a word finds messages by, and how many groups
// and channels: a word in the names of more — a title everyone's name ends
// with, one letter — is asked of those it is the whole name of, then of the
// others in the order given.
const calledMost = 200

// calledBy are the IDs of those a word or a phrase of a search names: its
// words stand in a name in that order, as they stand in what a message says —
// a word of letters whole, the last up to where it ends (search_words.go), and
// one of a paired script anywhere in a word, a name's spaces left out.
func calledBy(everyone []Called, asked string, how ending) []string {
	return calledWhere(everyone, asked, func(name string, words []string) bool {
		return names(name, words, how) || len(words) == 1 && numberedName(name, words[0], how)
	})
}

// calledByPhrase are the IDs of those a phrase names, as it names what is said.
func calledByPhrase(everyone []Called, phrase string) []string {
	return calledWhere(everyone, phrase, func(name string, words []string) bool { return names(name, words, phraseEnds(phrase)) })
}

// numberedName is whether a word stands in a name from a number written onto the
// word before it (numberedIn).
func numberedName(name, word string, how ending) bool {
	if first, _ := utf8.DecodeRuneInString(word); !unicode.IsDigit(first) || !strings.Contains(name, word) {
		return false
	}
	for _, held := range searchengine.Words(name) {
		for rest := range numberedIn(held) {
			if how.at(rest, word) {
				return true
			}
		}
	}
	return false
}

func calledWhere(everyone []Called, asked string, holds func(name string, words []string) bool) []string {
	words := searchengine.Words(searchengine.Fold(asked))
	if len(words) == 0 {
		return nil
	}
	whole, some := []string{}, []string{}
	for _, one := range everyone {
		switch {
		case slices.Contains(one.Names, strings.Join(words, " ")):
			whole = append(whole, one.ID)
		case slices.ContainsFunc(one.Names, func(name string) bool { return holds(name, words) }):
			some = append(some, one.ID)
		}
	}
	// Each kind by itself, as the first letter of an ID says it: the people of
	// a word leave room for its channels.
	found, of := []string{}, map[byte]int{}
	for _, id := range append(whole, some...) {
		if of[id[0]]++; of[id[0]] <= calledMost {
			found = append(found, id)
		}
	}
	return found
}

// calledName is the name of a group or a channel as a search's words are
// looked for in it: "design-team" is "design team".
func calledName(name string) string {
	return strings.Join(searchengine.Words(searchengine.Fold(name)), " ")
}

// GroupsCalled are an organization's user groups as a message calls on them:
// by their handle, and found by their name too. One disabled still reads by its
// handle where it was called on, and a company's hidden one by that alone.
func (store *Store) GroupsCalled(ctx context.Context, org string) ([]Called, error) {
	return store.calledRead(ctx, `SELECT g.id, g.handle, CASE WHEN `+companyHidden+` THEN '' ELSE g.name END FROM usergroups AS g
		WHERE g.org = ? AND (g.company_group IS NULL OR g.handle != '') ORDER BY g.name, g.id`, org)
}

// channelsCalled are the channels among some conversations a search's words
// may name: those with one of the words in their name — the first letter of one
// not of the Latin alphabet, which may stand across a name's marks —, or a
// letter the database can't fold as a search does.
func (store *Store) channelsCalled(ctx context.Context, conversations string, query Query) ([]Called, error) {
	holding, args := []string{`c.name GLOB '*[^ -~가-힣]*'`}, []any{}
	for _, asked := range slices.Concat(append([][]string{query.Words, query.Phrases, query.Without, query.WithoutPhrases}, query.Clauses...)...) {
		for _, word := range searchengine.Words(searchengine.Fold(asked)) {
			if first := []rune(word)[0]; first >= utf8.RuneSelf {
				word = string(first)
			}
			if !slices.Contains(args, any(word)) {
				holding, args = append(holding, `instr(lower(c.name), ?) > 0`), append(args, word)
			}
		}
	}
	if len(args) == 0 {
		return nil, nil
	}
	// The names are looked through before who reads them.
	return store.calledRead(ctx, `SELECT c.id, c.name, '' FROM conversations AS c WHERE c.name IS NOT NULL AND (`+strings.Join(holding, " OR ")+`)
		AND +c.pk IN (SELECT value FROM json_each(?)) ORDER BY c.name, c.pk`, append(args, conversations)...)
}

// calledRead reads IDs, each with two names, "" for none.
func (store *Store) calledRead(ctx context.Context, query string, args ...any) ([]Called, error) {
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []Called{}
	for rows.Next() {
		var id, name, other string
		if err := rows.Scan(&id, &name, &other); err != nil {
			return nil, err
		}
		one := Called{ID: id}
		for _, name := range []string{calledName(name), calledName(other)} {
			if name != "" && !slices.Contains(one.Names, name) {
				one.Names = append(one.Names, name)
			}
		}
		if len(one.Names) > 0 {
			found = append(found, one)
		}
	}
	return found, rows.Err()
}

// names is whether words stand in a name (calledBy).
func names(name string, words []string, how ending) bool {
	if len(words) == 1 && searchengine.PairedWord(words[0]) {
		if len(searchengine.Clusters(words[0])) > 1 {
			return strings.Contains(strings.ReplaceAll(name, " ", ""), words[0])
		}
		how = endsAnywhere
	}
	if !strings.Contains(name, words[0]) {
		return false
	}
	held := searchengine.Words(name)
	last := len(words) - 1
	for at := 0; at+last < len(held); at++ {
		if slices.Equal(held[at:at+last], words[:last]) && how.at(held[at+last], words[last]) {
			return true
		}
	}
	return false
}

// calledTerm is the match of what calls on any of those given, "" for none.
func calledTerm(ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	return `{text} : ("` + strings.Join(ids, `" OR "`) + `")`
}

// orCalled is a term of the messages' index, or a call on any of those given.
func orCalled(term string, ids []string) string {
	if called := calledTerm(ids); called != "" {
		return "((" + term + ") OR (" + called + "))"
	}
	return term
}

var callsOn = regexp.MustCompile(`<(?:[@#]|!subteam\^)([A-Z0-9]+)[>|]`)

// namesCalled gathers what found messages are ranked by besides their words:
// the names of those they call on, beside those of their files (names).
func namesCalled(everyone []Called) func(found []Stored, names map[int64]string) map[int64]string {
	by := map[string]string{}
	return func(found []Stored, names map[int64]string) map[int64]string {
		if len(everyone) == 0 {
			return names
		}
		if len(by) == 0 {
			for _, one := range everyone {
				by[one.ID] = strings.Join(one.Names, "\n")
			}
		}
		all := map[int64]string{}
		for _, message := range found {
			said := names[message.ID]
			for _, call := range callsOn.FindAllStringSubmatch(message.Text, -1) {
				said += "\n" + by[call[1]]
			}
			all[message.ID] = said
		}
		return all
	}
}
