package messenger

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A search's line in its pieces: words, "phrases", and modifiers with what
// each names. A name is typed as it reads, spaces and all (from:@Kim Jiho,
// in:Kim Jiho, Park Jun): the words after from:, to:, with: and in: are the
// name's too as long as they spell one whole, the longest one there is —
// "from:@Kim Jiho plan" is Kim Jiho saying "plan", though there be a Kim. Every
// search reads its line here: for messages and files (search_read.go), and for
// the direct messages themselves (dms_found.go).

// queryPart is one part of what was typed, as its spaces and quotes part it.
var queryPart = regexp.MustCompile(`-?"[^"]*"|\S+`)

// piece is one thing a line asks.
type piece struct {
	// text is it as typed, without its "-" and its quotes.
	text string
	// out is one with a "-" before it; phrase, one in quotes.
	out, phrase bool
	// modifier is what stands before its colon, in lower case, "" for a word;
	// value what stands after, a name whole.
	modifier, value string
	// place is the conversation an in: of several words names, 0 for one to
	// be found by value.
	place int64
}

// namesSomeone is the modifiers a person is named after.
var namesSomeone = []string{"from", "to", "with"}

// modifiers are all a line may ask by.
var modifiers = append([]string{"in", "before", "after", "on", "during", "has", "hasmy", "is", "type"}, namesSomeone...)

// pieceOf reads one part by itself.
func pieceOf(part string) piece {
	one := piece{text: part}
	if bare, ok := strings.CutPrefix(part, "-"); ok && bare != "" {
		one.text, one.out = bare, true
	}
	if strings.HasPrefix(one.text, `"`) {
		one.text, one.phrase = strings.Trim(one.text, `"`), true
		return one
	}
	if modifier, value, ok := strings.Cut(one.text, ":"); ok && value != "" && slices.Contains(modifiers, strings.ToLower(modifier)) {
		one.modifier, one.value = strings.ToLower(modifier), value
	}
	return one
}

// piecesOf are a line's pieces, for its caller: the names it spells are those
// of whom they see and of the conversations they read.
func (w *web) piecesOf(ctx context.Context, me caller, line string) ([]piece, error) {
	parts, pieces := []piece{}, []piece{}
	for _, part := range queryPart.FindAllString(line, -1) {
		parts = append(parts, pieceOf(part))
	}
	for at := 0; at < len(parts); at++ {
		one := parts[at]
		if one.modifier != "in" && !slices.Contains(namesSomeone, one.modifier) || strings.HasPrefix(one.value, "<") {
			pieces = append(pieces, one)
			continue
		}
		words := strings.Fields(one.value)
		for _, next := range parts[at+1:] {
			if next.modifier != "" || next.phrase || next.out {
				break
			}
			words = append(words, next.text)
		}
		spelled, err := 0, error(nil)
		if one.modifier == "in" {
			spelled, one.place, err = w.placeSpelled(ctx, me, words)
		} else if len(words) > 1 {
			var everyone []calledPerson
			if everyone, err = w.people.called(ctx, me); err == nil {
				spelled = nameSpelled(everyone, words)
			}
		}
		if err != nil {
			return nil, err
		}
		if spelled > 1 {
			one.value = strings.Join(words[:spelled], " ")
			one.text = one.modifier + ":" + one.value
			at += spelled - 1
		}
		pieces = append(pieces, one)
	}
	return pieces, nil
}

// nameSpelled is how many of some words, from the first, are someone's whole
// name: the longest there is, 0 for none.
func nameSpelled(everyone []calledPerson, words []string) int {
	most := 0
	for _, one := range everyone {
		for _, name := range one.names {
			most = max(most, strings.Count(name, " ")+1)
		}
	}
	for count := min(most, len(words)); count > 0; count-- {
		if len(calledWhole(everyone, strings.Join(words[:count], " "))) > 0 {
			return count
		}
	}
	return 0
}

// placeSpelled is how many of some words, from the first, name a conversation
// the caller reads, and which: a channel or a group direct message by its
// name, a group one by its people's, or a direct message by whom it is with
// (alone, by an "@" before it) — the longest there is, 0 for none.
func (w *web) placeSpelled(ctx context.Context, me caller, words []string) (int, int64, error) {
	if strings.EqualFold(words[0], "activity") {
		return 0, 0, nil
	}
	spelled, place := 0, int64(0)
	if !strings.HasPrefix(words[0], "@") {
		channel, found, err := w.searchedChannel(ctx, me, words[0])
		if err != nil || found && len(words) == 1 {
			return 1, channel, err
		}
		if found {
			spelled, place = 1, channel
		}
		// One of several words: a code channel, or a group its people named.
		runs := []string{}
		for count := 1; count <= min(len(words), mostPlaceWords); count++ {
			runs = append(runs, strings.TrimPrefix(strings.Join(words[:count], " "), "#"))
		}
		named, err := me.data.PlacesNamed(ctx, me.user.PK, me.workspace.Org, runs)
		if err != nil {
			return 0, 0, err
		}
		for at, run := range runs {
			if one, ok := named[strings.ToLower(run)]; ok && at+1 > spelled {
				spelled, place = at+1, one
			}
		}
		if strings.HasPrefix(words[0], "#") {
			return spelled, place, nil
		}
	}
	everyone, err := w.people.called(ctx, me)
	if err != nil {
		return 0, 0, err
	}
	count, people := peopleSpelled(everyone, words)
	if count == 0 {
		if count = nameSpelled(everyone, words); count > 0 {
			people = [][]store.Person{calledWhole(everyone, strings.Join(words[:count], " "))}
		}
	}
	if count <= spelled {
		return spelled, place, nil
	}
	talk, err := w.talkOf(ctx, me, people)
	if talk == 0 && spelled > 0 {
		return spelled, place, err
	}
	// Someone never spoken with is named all the same: nothing is found.
	return count, talk, err
}

// mostPlaceWords is how many words a conversation's name is looked for in: a
// channel's holds at most 80 letters.
const mostPlaceWords = 40

// peopleSpelled is how many of some words, from the first, are people's whole
// names one after another, a comma after each but the last ("Kim Jiho, Park
// Jun"), and who goes by each; 0 for fewer than two of them.
func peopleSpelled(everyone []calledPerson, words []string) (int, [][]store.Person) {
	spelled, people := 0, [][]store.Person{}
	for rest := words; len(rest) > 0; {
		listed := false
		// The next name, up to its comma: a name may hold one itself.
		for at := range rest {
			name, more := strings.CutSuffix(strings.Join(rest[:at+1], " "), ",")
			if !more || at+1 == len(rest) {
				continue
			}
			if whole := calledWhole(everyone, name); len(whole) > 0 {
				spelled, people, rest, listed = spelled+at+1, append(people, whole), rest[at+1:], true
				break
			}
		}
		if listed {
			continue
		}
		last := nameSpelled(everyone, rest)
		if last == 0 || len(people) == 0 {
			return 0, nil
		}
		return spelled + last, append(people, calledWhole(everyone, strings.Join(rest[:last], " ")))
	}
	return 0, nil
}

// mostNamesakes is how many ways a list of names is read, where several people
// go by one.
const mostNamesakes = 32

// talkOf is the caller's direct message with some people, each one of those
// who go by a name; 0 for none.
func (w *web) talkOf(ctx context.Context, me caller, named [][]store.Person) (int64, error) {
	sets := [][]int64{{me.user.PK}}
	for _, namesakes := range named {
		more := [][]int64{}
		for _, set := range sets {
			for _, one := range namesakes {
				if len(more) < mostNamesakes {
					more = append(more, append(slices.Clone(set), one.PK))
				}
			}
		}
		sets = more
	}
	for _, set := range sets {
		id, err := "", error(nil)
		if len(named) == 1 {
			id, err = me.data.DirectMessage(ctx, me.workspace.Org, set[0], set[1])
		} else {
			id, err = me.data.GroupMessage(ctx, me.workspace.Org, set)
		}
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return 0, err
		}
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		return channel.PK, err
	}
	return 0, nil
}
