package store

import (
	"encoding/json"
	"slices"
	"strings"

	"leafen.org/leafen/internal/searchengine"
)

// The lines the messenger writes of a conversation — its topic was set, it was
// renamed, archived, put in another workspace — keep their words in English,
// for apps; every screen says them in its reader's language. So a search finds
// one by what people put in it — the topic, a name —, never by those English
// words, which nobody reads there; and one that holds nothing of anyone's by
// no word at all. A channel archived, brought back and renamed are found by
// their words as well, by a way of their own (search_said_lines.go).

const (
	// wordlessLines hold nothing anyone wrote.
	wordlessLines = `('channel_join', 'channel_leave', 'joiner_notification_for_inviter', 'channel_archive', 'channel_unarchive',
		'channel_convert_to_private', 'channel_convert_to_public', 'channel_posting_permissions', 'huddle_thread')`
	// wordedLines hold what someone wrote among the messenger's words.
	wordedLines = `('channel_topic', 'channel_purpose', 'channel_name', 'mpim_name', 'channel_teams', 'bot_add', 'slack_bridge')`
)

// lineSaid are the messenger's own words in those lines, the longer before
// those they hold.
var lineSaid = []string{
	"set the channel topic: ", "set the channel description: ", "set the channel purpose: ",
	"cleared the channel topic", "cleared the channel description", "cleared channel topic", "cleared channel purpose",
	"renamed the channel from ", "changed the name of this conversation to ", "took away the name of this conversation, ",
	"added an integration to this channel: ",
	" any member of those workspaces can now find and join this channel.", " any member of that workspace can now find and join this channel.",
	" only members there can now find and join this channel.", " can now find and join this channel.", " any member of ", " available to all of ", "has added ", "has made ",
	"has removed ", " from all other ", " it is now in ", " it is no longer in ", ", another ", ", other ", " workspaces.", " workspace.", " to ",
}

// bridgeSaid are the words of a line of a channel joined to one elsewhere,
// whose name alone is anyone's.
const bridgeSaid = `this channel is now joined to on slack what said in one shows the other no longer reaches here goes there once it does again was meanwhile couldn t be read messages message from were put at time they came late and`

// lineWords are the words of them all.
var lineWords = func() map[string]bool {
	words := map[string]bool{}
	for _, word := range searchengine.Words(strings.Join(lineSaid, " ") + " " + bridgeSaid) {
		words[word] = true
	}
	return words
}()

// lineHolds is what someone wrote in a line at m, in small letters with a
// space at both ends: what is kept beside its words, or the line without the
// messenger's.
var lineHolds = func() string {
	kept := `iif(json_valid(m.metadata), trim(ifnull(json_extract(m.metadata, '$.topic'), '') || ' ' || ifnull(json_extract(m.metadata, '$.purpose'), '') || ' ' ||
		ifnull(json_extract(m.metadata, '$.old_name'), '') || ' ' || ifnull(json_extract(m.metadata, '$.name'), '')), '')`
	said := `lower(m.text)`
	for _, words := range lineSaid {
		said = `replace(` + said + `, '` + words + `', ' ')`
	}
	return `' ' || CASE WHEN m.subtype = 'slack_bridge' THEN lower(ifnull(iif(json_valid(m.metadata), json_extract(json_extract(m.metadata, '$.event'), '$.event_payload.channel'), ''), ''))
		WHEN ` + kept + ` != '' THEN lower(` + kept + `) ELSE ` + said + ` END || ' '`
}()

// asking is one thing a search asks of what a message says: any of some words,
// each ending as ends says, or a phrase, and those it names.
type asking struct {
	words  []string
	ends   func(folded string) ending
	phrase string
	called []string
}

// asking are the things a search asks, each by itself.
func (query Query) asking() []asking {
	asked, ends := []asking{}, query.ends()
	add := func(words []string) {
		one := asking{words: words, ends: ends}
		for _, word := range words {
			one.called = append(one.called, calledBy(query.Called, word, ends(word))...)
		}
		asked = append(asked, one)
	}
	for _, word := range query.words() {
		add([]string{word})
	}
	for _, clause := range query.clauses() {
		add(clause)
	}
	for _, phrase := range query.Phrases {
		if phrased(phrase) {
			asked = append(asked, asking{phrase: phrase, called: calledByPhrase(query.Called, phrase)})
		}
	}
	return asked
}

// linesHold are a search's conditions with the lines its words find kept to
// those holding them in what someone wrote.
func (query Query) linesHold(filters *clauses) *clauses {
	where := &clauses{parts: slices.Clone(filters.parts), args: slices.Clone(filters.args)}
	where.add(`m.subtype NOT IN ` + wordlessLines)
	parts, args := []string{}, []any{}
	for _, one := range query.asking() {
		patterns, own := one.patterns()
		held := `EXISTS (SELECT 1 FROM json_each(?) AS one WHERE (` + lineHolds + `) GLOB one.value)`
		switch {
		case own:
			parts, args = append(parts, held), append(args, textList(patterns))
		case len(one.called) > 0:
			// A line brought over begins with a call on whoever did it.
			first := []string{}
			for _, id := range one.called {
				first = append(first, "<@"+id+"[>|]*")
			}
			parts = append(parts, `(NOT EXISTS (SELECT 1 FROM json_each(?) AS one WHERE m.text GLOB one.value) OR `+held+`)`)
			args = append(args, textList(first), textList(patterns))
		}
	}
	if len(parts) > 0 {
		where.add(`(m.subtype NOT IN `+wordedLines+` OR (`+strings.Join(parts, " AND ")+`))`, args...)
	}
	return where
}

// patterns are what a line holds where it holds what is asked, and whether the
// messenger's own words might be what was found.
func (one asking) patterns() (patterns []string, own bool) {
	const edge = "[^a-z0-9]"
	for _, word := range one.words {
		words := searchengine.Words(word)
		if len(words) == 0 {
			continue
		}
		started, forms := one.ends(word) == endsAnywhere, []string{strings.Join(words, edge)}
		if len(words) == 1 && !started {
			forms = append(forms, searchengine.EnglishStemWholeForms(words[0])...)
		}
		for _, form := range forms {
			switch {
			case searchengine.PairedWord(form):
				patterns = append(patterns, "*"+form+"*")
			case started || endsJoined(form):
				patterns = append(patterns, "*"+edge+form+"*")
			default:
				patterns = append(patterns, "*"+edge+form+edge+"*")
			}
		}
		own = own || slices.ContainsFunc(words, func(part string) bool { return lineWords[part] }) || slices.ContainsFunc(forms, func(form string) bool { return lineWords[form] })
		if started && !own {
			for held := range lineWords {
				own = own || strings.HasPrefix(held, words[len(words)-1])
			}
		}
	}
	if words := searchengine.Words(searchengine.Fold(one.phrase)); len(words) > 0 {
		patterns = append(patterns, "*"+edge+strings.Join(words, edge)+edge+"*")
		own = slices.ContainsFunc(words, func(part string) bool { return lineWords[part] })
	}
	for _, id := range one.called {
		patterns = append(patterns, "*"+strings.ToLower(id)+"[>|]*")
	}
	return patterns, own
}

func textList(texts []string) string {
	list, _ := json.Marshal(texts)
	return string(list)
}
