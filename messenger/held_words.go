package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/blockkit"
)

// What a message holds besides its text, for whoever reads it as words: an
// agent told of one by its text alone is told of an empty one where it is only a
// file or a card, and not why it was found.

// fileCalled is what a file is called: its name, and its title where that is
// another, since it is found by either. It is "" for one the reader isn't to
// know the name of: taken down, hidden, or not theirs to look among.
func fileCalled(file map[string]any) string {
	name, title := mcpArg(file, "name"), mcpArg(file, "title")
	if name == "" || title == "" || title == name {
		return cmp.Or(name, title)
	}
	return name + " (titled “" + title + "”)"
}

// unnamedFiles says how many files are there whose names aren't said.
func unnamedFiles(count int) string {
	if count == 1 {
		return "1 file whose name can't be shown"
	}
	return fmt.Sprintf("%d files whose names can't be shown", count)
}

// unnamedAll are as many files, of which nothing is said.
func unnamedAll(files []map[string]any) []map[string]any {
	unnamed := make([]map[string]any, len(files))
	for at := range unnamed {
		unnamed[at] = map[string]any{}
	}
	return unnamed
}

// filesInLine are a message's files by name, in brackets, where one line holds
// all that is said of it: "(file: plan.pdf)", "(files: plan.pdf, map.png)".
func filesInLine(files []map[string]any) string {
	named, unnamed := []string{}, 0
	for _, file := range files {
		if called := fileCalled(file); called != "" {
			named = append(named, called)
		} else {
			unnamed++
		}
	}
	kind := "file"
	if len(named) > 1 {
		kind = "files"
	}
	switch {
	case len(named) == 0 && unnamed == 0:
		return ""
	case len(named) == 0:
		return "(" + unnamedFiles(unnamed) + ")"
	case unnamed > 0:
		return "(" + kind + ": " + strings.Join(named, ", ") + "; and " + unnamedFiles(unnamed) + ")"
	}
	return "(" + kind + ": " + strings.Join(named, ", ") + ")"
}

// saidCard is what a card says, of what it holds.
type saidCard struct {
	Fallback, Pretext, Title, Text, Footer string
	AuthorName                             string `json:"author_name"`
	ImageURL                               string `json:"image_url"`
	IsShare                                bool   `json:"is_share"`
	IsContact                              bool   `json:"is_contact"`
	Section                                any    `json:"shared_section"`
	Fields                                 []struct{ Title, Value string }
	Blocks                                 json.RawMessage
	Files                                  []map[string]any
	FromURL                                string `json:"from_url"`
	IsMessage                              bool   `json:"is_msg_unfurl"`
	Attachments                            []saidCard
}

// own are a card's words but of the cards in it. One the messenger made — a
// message sent on, someone's contact, a section — says what it is by its
// fallback, and which files it has beside the message's own (had); an app's by
// its own words, and by what stands for them where it has none.
func (card saidCard) own(named bool, had map[string]bool) string {
	if (card.IsShare || card.IsContact || card.Section != nil) && card.Fallback != "" {
		files := slices.DeleteFunc(card.Files, func(file map[string]any) bool { return had[mcpArg(file, "id")] })
		if !named {
			files = unnamedAll(files)
		}
		return strings.TrimSpace(strings.TrimSpace(card.Fallback) + " " + filesInLine(files))
	}
	words := []string{card.Pretext, card.Title, card.Text}
	for _, field := range card.Fields {
		words = append(words, strings.Trim(field.Title+": "+field.Value, ": "))
	}
	if blocks, err := blockkit.Read(card.Blocks); err == nil {
		words = append(words, blockkit.Words(blocks))
	}
	return cmp.Or(joinedLines(words), strings.TrimSpace(card.Fallback), joinedLines([]string{card.AuthorName, card.Footer}), card.ImageURL)
}

// joinedLines are some words, each on its line, but of what has none.
func joinedLines(words []string) string {
	return strings.Join(slices.DeleteFunc(words, func(one string) bool { return strings.TrimSpace(one) == "" }), "\n")
}

// cardsWords are the words of cards beside a text, each with those of the cards
// in it, as an app's alert sent on has: but of one that only says the text again
// and of the previews of links, which no one said.
func cardsWords(cards []saidCard, text string, named bool, had map[string]bool, depth int) string {
	said := []string{}
	for _, card := range cards {
		if depth == deepestCard || card.FromURL != "" && !card.IsMessage {
			continue
		}
		words := card.own(named, had)
		words = joinedLines([]string{words, cardsWords(card.Attachments, words, named, had, depth+1)})
		if !strings.Contains(text, words) {
			said = append(said, words)
		}
	}
	return strings.Join(said, "\n")
}

// withCards has a message, as an agent reads it (briefed), say what its cards do
// (cards).
func withCards(ctx context.Context, me caller, message map[string]any, named bool) {
	message["cards"] = cardsSaid(ctx, me, message, named)
}

// cardsSaid are the words of a message's cards (attachments), with the files that
// a message sent on had and the reader reads, where the message has them not as
// its own: by name, or, where the reader isn't to know files' names, how many.
func cardsSaid(ctx context.Context, me caller, message map[string]any, named bool) string {
	raw, err := json.Marshal(message["attachments"])
	if message["attachments"] == nil || err != nil {
		return ""
	}
	kept, err := readableCards(ctx, me, me.user.PK, string(raw))
	if err != nil {
		return ""
	}
	cards, odd := []saidCard{}, &json.UnmarshalTypeError{}
	// What another server sent of another kind than its place takes goes unsaid, not all with it.
	if err := json.Unmarshal([]byte(kept), &cards); err != nil && !errors.As(err, &odd) {
		return ""
	}
	had := map[string]bool{}
	files, own := message["files"].([]map[string]any)
	if !own {
		files = objects(message["files"])
	}
	for _, file := range files {
		had[mcpArg(file, "id")] = true
	}
	return cardsWords(cards, mcpArg(message, "text"), named, had, 0)
}
