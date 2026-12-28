package messenger

import (
	"context"
	"slices"
	"strings"

	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/richtext"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What was to go at a time and couldn't — a message, a comment on a canvas or a
// list, a conversation's reminder — is told to whoever set it, by the messenger
// itself in their own direct messages: where it was going, why it didn't, how
// it begins, and where it is now. Nobody watches for it as its time comes, so
// one that just isn't there was taken for one that went.

// unsent is what couldn't go: whose it was, the line that says so and why, how
// it begins ("" for nothing to quote), and where it is kept, with the button
// that opens that, for one kept.
type unsent struct {
	user         int64
	line, why    meant.Line
	begins       string
	kept, opens  meant.Line
	page         string
	conversation store.Channel
}

// tellUnsent tells it. Someone whose account is gone, or an app's bot, reads no
// direct messages of their own.
func (w *web) tellUnsent(ctx context.Context, data *store.Store, one unsent) {
	places, err := data.MemberOf(ctx, one.user)
	if err != nil || len(places) == 0 {
		return
	}
	// In the workspace it was going to, where it is one of theirs.
	place := places[0]
	for _, theirs := range places {
		if slices.Contains(one.conversation.Workspaces, theirs.ID) {
			place = theirs
			break
		}
	}
	people, err := data.PeopleByPK(ctx, place, []int64{one.user})
	person := people[one.user]
	if err != nil || person.AccountID == "" || person.Deactivated {
		return
	}
	language := w.writtenFor(ctx, person.AccountID)
	elements := []any{askedSection(one.line, language, "place", "title"), askedSection(one.why, language)}
	if one.begins != "" {
		elements = append(elements, map[string]any{"type": "rich_text_quote", "elements": []any{textElement(one.begins)}})
	}
	blocks := []any{map[string]any{"type": "rich_text", "elements": elements}}
	if one.page != "" {
		link := w.origin() + "/messenger/client/" + place.ID + "/" + one.page
		blocks = append(blocks, map[string]any{"type": "rich_text", "elements": []any{askedSection(one.kept, language)}},
			map[string]any{"type": "actions", "elements": []any{askedButton(one.opens, language, "", "", link)}})
	}
	me := caller{data: data, user: store.User{PK: person.PK, ID: person.ID}, workspace: place}
	w.tellSlackbot(ctx, me, writtenLine(one.line, language)+" "+writtenLine(one.why, language), blocks)
}

// tellUnsentMessage tells of a scheduled message back in its person's drafts,
// after one they had there already or by itself.
func (w *web) tellUnsentMessage(ctx context.Context, data *store.Store, item store.Scheduled, why string, joined bool) {
	channel, err := data.ChannelByPK(ctx, item.User, item.Conversation)
	if err != nil {
		return
	}
	one := unsent{user: item.User, conversation: channel, why: whyUnsent(why), begins: w.unsentBegins(ctx, data, channel, item.User, item.Text, item.Blocks),
		kept: meant.CardKeptAsDraft, opens: meant.CardOpensDrafts, page: "drafts"}
	if joined {
		one.kept = meant.CardKeptAfterDraft
	}
	if one.begins == "" {
		names := []string{}
		for _, file := range item.Files {
			names = append(names, cmpOr(file.Title, file.Name))
		}
		one.begins = asLine(strings.Join(names, ", "))
	}
	place, people := w.unsentPlace(ctx, data, channel, item.User)
	if erased, err := data.Erased(ctx, channel.PK); err == nil && erased {
		place, one.why = meant.Said(meant.CardDeletedChannel), meant.CardWhyDeleted
	}
	switch {
	case people:
		one.line = meant.CardUnsentTo(place)
	case item.ThreadTS != 0:
		one.line = meant.CardUnsentReply(place)
	default:
		one.line = meant.CardUnsentMessage(place)
	}
	w.tellUnsent(ctx, data, one)
}

// tellUnsentReminder tells of a conversation's reminder let go of unsaid.
func (w *web) tellUnsentReminder(ctx context.Context, data *store.Store, one store.ChannelReminder, channel store.Channel) {
	if channel.PK == 0 {
		return
	}
	why := "restricted"
	if channel.Archived {
		why = "is_archived"
	}
	told := unsent{user: one.User, conversation: channel, why: whyUnsent(why), begins: w.unsentBegins(ctx, data, channel, one.User, one.Text, "")}
	place, people := w.unsentPlace(ctx, data, channel, one.User)
	if erased, err := data.Erased(ctx, channel.PK); err == nil && erased {
		place, told.why = meant.Said(meant.CardDeletedChannel), meant.CardWhyDeleted
	}
	told.line = meant.CardUnsentReminder(place)
	if people {
		told.line = meant.CardUnsentReminderTo(place)
	}
	w.tellUnsent(ctx, data, told)
}

// tellUnsentComment tells of a scheduled comment that stays where those are,
// refused; what it was on is named to one who still opens it.
func (w *web) tellUnsentComment(ctx context.Context, data *store.Store, one store.ScheduledComment, why string) {
	place := store.Channel{Org: one.FileOrg, Workspaces: []string{one.Workspace}}
	me, _, here, err := w.asScheduledStill(ctx, data, place, one.User)
	if err != nil || !here {
		return
	}
	title := meant.Said(meant.CardUntitled)
	if _, file, err := w.commentedByID(ctx, me, one.FileID); err == nil && file.Title != "" {
		title = meant.Name(file.Title)
	}
	reason := meant.CardWhyMayNotComment
	if why == "thread_not_found" || why == "comment_not_found" {
		reason = meant.CardWhyThreadGone
	}
	w.tellUnsent(ctx, data, unsent{user: one.User, conversation: place, line: meant.CardUnsentComment(title), why: reason,
		begins: w.unsentBegins(ctx, data, place, one.User, one.Text, one.Blocks), kept: meant.CardKeptScheduled, opens: meant.CardOpensScheduled, page: "scheduled"})
}

// unsentPlace is where one was going as its line names it: a channel by its
// name — one they don't see any more as a channel, or a private one, and no
// more: it may go by another name since —, or the people of a direct message,
// people saying so.
func (w *web) unsentPlace(ctx context.Context, data *store.Store, channel store.Channel, user int64) (place meant.Value, people bool) {
	switch channel.Kind {
	case "public", "private":
		if _, err := data.ConversationByID(ctx, user, store.Workspace{Org: channel.Org}, channel.ID); err == nil {
			return meant.Name("#" + channel.Name), false
		}
		if channel.Kind == "private" {
			return meant.Said(meant.CardPrivateChannel), false
		}
		return meant.Said(meant.CardSomeChannel), false
	}
	whom := channel.Others
	if len(whom) == 0 {
		whom = []int64{user}
	}
	known, err := data.PeopleByPK(ctx, store.Workspace{Org: channel.Org}, whom)
	values := []meant.Value{}
	for _, pk := range whom {
		if person, there := known[pk]; err == nil && there {
			values = append(values, meant.User(person.ID))
		}
	}
	if len(values) == 0 {
		return meant.Said(meant.CardSomeone), true
	}
	return meant.List(values), true
}

// unsentBegins is how what couldn't go begins, in plain words, as its person
// reads whom it names.
func (w *web) unsentBegins(ctx context.Context, data *store.Store, channel store.Channel, user int64, text, blocks string) string {
	begins := []rune(w.service.line(ctx, data, channel.Org, richtext.Said(text, blocks), reader{user: user}))
	if len(begins) > mostBegins {
		return strings.TrimSpace(string(begins[:mostBegins])) + "…"
	}
	return string(begins)
}

// mostBegins is how much of what couldn't go its line quotes.
const mostBegins = 120

// whyUnsent is a refusal as its line says it.
func whyUnsent(code string) meant.Line {
	switch code {
	case "is_archived":
		return meant.CardWhyArchived
	case "not_in_channel":
		return meant.CardWhyLeft
	case "thread_not_found":
		return meant.CardWhyThreadGone
	case "remote_unreachable":
		return meant.CardWhyServerAway
	case "message_caught":
		return meant.CardWhyCaught
	case "restricted_action_non_threadable_channel":
		return meant.CardWhyMayNotReply
	}
	if strings.HasPrefix(code, "restricted_action") {
		return meant.CardWhyMayNotPost
	}
	return meant.CardWhyShut
}
