package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/canvasdoc"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Where a request an agent makes would write is outside the server when
// people from elsewhere read along: a channel shared with another
// organization, one a bridge carries to another messenger, and one with
// guests in it, a direct message with one too. So is a canvas, a list or a
// file such people open, what they are shown of a person or a workspace
// (outside_readers.go), and what a link gives of a channel as it is now
// (outside_given.go). An agent that read what came from outside asks its
// person before it writes there (app.Service's AgentSends). And a link in what
// it writes is an address the server reads for its preview, whoever reads the
// conversation.

// markedLinks are the web addresses words have between < and >, whole, with
// words of their own after a | or none.
var markedLinks = regexp.MustCompile(`(?i)<(https?://[^|>\n]+)(?:\|[^>]*)?>`)

// addressAlone is a value that is an address and nothing else, and
// addressNames name what a request gives one by and no words: all of it is
// asked, a space in it too.
var (
	addressAlone = regexp.MustCompile(`(?i)^https?://\S+$`)
	addressNames = regexp.MustCompile(`(?i)(ur[il]|link|href|src)s?$`)
)

// wordArguments are the names requests give what they write by, whose links
// are read for their previews alone.
var wordArguments = []string{"text", "markdown_text", "initial_comment", "topic", "purpose"}

// longestArgument is how much of a name in what a request gives is looked at,
// its end: none that is read is as long, and one as long as the request would
// be looked through again for each value under it.
const longestArgument = 64

// shownAddresses name what a block, an attachment or a card has a screen ask
// for by itself, as it is shown.
var shownAddresses = regexp.MustCompile(`(image|thumb|icon|video|photo|logo|avatar|picture|poster)`)

// wordless are the methods that change a conversation, a canvas, a list or a
// file and put no one's words or files in it, and those that change only what
// their caller sees. Any other that changes one is taken to.
var wordless = map[string]bool{
	"conversations.mark": true, "conversations.markAll": true, "conversations.join": true, "conversations.leave": true, "conversations.close": true,
	"conversations.open": true, "conversations.archive": true, "conversations.unarchive": true, "conversations.kick": true,
	"conversations.tabs.remove": true, "conversations.tabs.reorder": true, "conversations.tabs.setHidden": true, "conversations.tabs.setPostUpdates": true,
	"conversations.retention.set": true, "chat.delete": true, "chat.delete.files": true, "chat.deleteAttachment": true, "chat.deleteScheduledMessage": true,
	"reactions.add": true, "reactions.remove": true, "pins.add": true, "pins.remove": true, "stars.add": true, "stars.remove": true,
	"bookmarks.remove": true, "bookmarks.move": true, "bookmarks.folders.remove": true, "files.delete": true, "files.getUploadURLExternal": true,
	"files.comments.delete": true, "files.comments.resolve": true, "files.comments.scheduled.delete": true, "files.reactions.add": true, "files.reactions.remove": true,
	"canvases.delete": true, "canvases.access.delete": true, "canvases.setTemplate": true, "slackLists.delete": true, "slackLists.access.delete": true,
	"slackLists.items.delete": true, "slackLists.items.deleteMultiple": true, "slackLists.items.archive": true, "slackLists.items.move": true, "slackLists.download.start": true,
	"activity.mark": true, "subscriptions.thread.add": true, "subscriptions.thread.mark": true, "subscriptions.thread.remove": true, "subscriptions.listRecord.set": true,
	"drafts.create": true, "drafts.update": true, "drafts.delete": true, "reminders.add": true, "reminders.complete": true, "reminders.delete": true,
	"users.prefs.set": true, "users.prefs.setNotifications": true, "users.channelSections.create": true, "users.channelSections.update": true,
	"users.channelSections.delete": true, "users.channelSections.move": true, "users.channelSections.channels.bulkUpdate": true, "users.channelSections.addShared": true,
	"huddles.leave": true, "huddles.setTheme": true,
}

// wordyWith are the wordless methods that say something where others read once
// they are given this: a reminder for a whole channel is said in it.
var wordyWith = map[string]string{remindersAddMethod: "channel"}

// conversationArguments are the names requests give conversations by that they
// write in; peopleArguments those one method gives people by whom it sends
// words to, shows what was said before or lets in where others are, and
// takenFrom those it takes a message by, to write elsewhere.
var (
	conversationArguments = []string{"channel", "channel_id", "channels", "channel_ids", "conversation", "conversations", "share_channel"}
	peopleArguments       = map[string]string{
		"users.channelSections.share": "users", "conversations.addToDirect": "users", "conversations.startOver": "users",
		"workflows.triggers.permissions.add": "user_ids", "workflows.triggers.permissions.set": "user_ids",
		"functions.distributions.permissions.add": "user_ids", "functions.distributions.permissions.set": "user_ids",
	}
	takenFrom = map[string]string{"chat.shareMessage": "channel"}
)

// AgentSends says which conversations with people from outside a request
// would write in, itself or by the workflows it sets off, and which addresses
// it has the server ask.
func (service *Service) AgentSends(request *http.Request, language string) ([]account.OutsidePlace, error) {
	method, ok := strings.CutPrefix(request.URL.Path, Prefix+"api/")
	person, signed := account.FromRequest(request)
	if !ok || !signed || service.Data() == nil || method != linksPreviewMethod && !slackapi.MethodChanges(method) {
		return nil, nil
	}
	quiet := wordless[method]
	if quiet && startsBy(method) == "" && wordyWith[method] == "" {
		return nil, nil
	}
	args, err := slackapi.Args(request)
	if err != nil {
		// What doesn't read is the method's to refuse.
		return nil, nil
	}
	call := &slackapi.Call{Request: request, Args: args, Method: method, Person: person, Authed: true}
	if more := wordyWith[method]; more != "" && arg(call, more) != "" {
		quiet = false
	}
	ctx := request.Context()
	places := []account.OutsidePlace{}
	if !quiet {
		places = service.web.linkPlaces(ctx, call)
	}
	me, err := service.web.people.member(ctx, call)
	refusal := &slackapi.Error{}
	if errors.As(err, &refusal) || errors.Is(err, store.ErrNotFound) {
		return places, nil
	} else if err != nil {
		return nil, err
	}
	asked := &question{web: service.web, ctx: ctx, me: me, call: call, ko: strings.HasPrefix(language, "ko")}
	begun := []started{}
	if !quiet || method == reactionsAddMethod {
		told, by, err := asked.told()
		if err != nil {
			return nil, err
		}
		places, begun = append(places, told...), by
	}
	if !quiet {
		if places, err = asked.placesWritten(places); err != nil {
			return nil, err
		}
	}
	return asked.workflowsSetOff(places, begun...)
}

// placesWritten adds to places those with people from outside a call itself
// writes in, or changes what they are shown of.
func (asked *question) placesWritten(places []account.OutsidePlace) ([]account.OutsidePlace, error) {
	refusal := &slackapi.Error{}
	meant, err := asked.web.conversationsMeant(asked.ctx, asked.me, asked.call)
	if err != nil {
		return nil, err
	}
	for _, one := range append(conversationsNamed(asked.call), meant...) {
		id, outside, err := asked.web.readFromOutside(asked.ctx, asked.me, one)
		if errors.As(err, &refusal) || errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		if !outside {
			continue
		}
		called := one
		if place, err := asked.place(one); err == nil {
			called = place.In(asked.language())
		}
		places = append(places, account.OutsidePlace{ID: id, Name: called})
	}
	shown, err := asked.shownOutside()
	if err != nil {
		return nil, err
	}
	given, err := asked.givenByLinks()
	return slices.Concat(places, shown, given), err
}

// conversationsNamed are the conversations a call names to write in, and the
// people it writes to, as it names them.
func conversationsNamed(call *slackapi.Call) []string {
	named := []string{}
	for _, argument := range append(slices.Clone(conversationArguments), peopleArguments[call.Method]) {
		if takenFrom[call.Method] == argument {
			continue
		}
		given := arg(call, argument)
		if several, listed := call.Args[argument].([]any); listed {
			for _, one := range several {
				if text, ok := one.(string); ok {
					given += "," + text
				}
			}
		}
		for _, one := range strings.FieldsFunc(given, func(r rune) bool { return strings.ContainsRune(`,[]" `, r) }) {
			if !slices.Contains(named, one) {
				named = append(named, one)
			}
		}
	}
	return named
}

// conversationsMeant are the conversations a call writes in that it names by
// something else, and the people it shows them to: a huddle's own, by its room,
// and those an import goes into, as it was looked over or the call says.
func (w *web) conversationsMeant(ctx context.Context, me caller, call *slackapi.Call) ([]string, error) {
	named, refusal := []string{}, &slackapi.Error{}
	switch call.Method {
	case "huddles.setTopic", "huddles.invite":
		_, channel, _, err := w.huddleOf(ctx, call, true)
		if errors.As(err, &refusal) {
			// What names none is the method's to refuse.
			return nil, nil
		}
		return []string{channel.ID}, err
	case "imports.start":
		_, _, plan, err := w.importNamed(ctx, call)
		people, channels := map[string]string{}, map[string]string{}
		if err == nil {
			_, err = structured(call, "people", &people)
		}
		if err == nil {
			_, err = structured(call, "channels", &channels)
		}
		if errors.As(err, &refusal) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		for _, one := range plan.Channels {
			if into := cmpOr(channels[one.ID], one.Into); into != "new" && into != "skip" {
				named = append(named, into)
			}
		}
		// Whoever was in a conversation there is in the new one it is brought as.
		for _, one := range plan.People {
			if as, given := people[one.ID]; given {
				one.As = as
			}
			if one.As != "" {
				named = append(named, one.As)
			}
		}
	}
	return named, nil
}

// readFromOutside says whether people from outside read a conversation a
// caller names by its ID or a channel's name, or a person a direct message
// goes to is one, with what it is told apart by.
func (w *web) readFromOutside(ctx context.Context, me caller, named string) (string, bool, error) {
	if strings.HasPrefix(named, "U") || strings.HasPrefix(named, "W") {
		person, err := me.data.PersonByID(ctx, me.workspace, named)
		if err != nil {
			return "", false, err
		}
		if person.Kind == "remote" {
			return named, true, nil
		}
		guests, err := me.data.GuestsAmong(ctx, []string{person.AccountID})
		return named, len(guests) > 0, err
	}
	channel, err := w.conversationCalled(ctx, me, named)
	if err != nil {
		return "", false, err
	}
	outside, err := me.data.ReadOutside(ctx, channel.PK)
	return channel.ID, outside, err
}

// conversationCalled is the conversation a caller names by its ID or a
// channel's name.
func (w *web) conversationCalled(ctx context.Context, me caller, named string) (store.Channel, error) {
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, named)
	if err != nil && strings.HasPrefix(named, "#") {
		return w.placeNamed(ctx, me, named, err)
	}
	return channel, err
}

// addressesWritten are the web addresses in a value a request gives by name,
// each as far as what reads it goes: were a question to name less of one, its
// yes would stand for whatever is written after. A value that is an address is
// one whole; in words they are what is made one of as it is said (linkedText),
// and in code or in a mark's midst, which other readers of the words read
// otherwise, what would be.
func addressesWritten(name, value string) []string {
	alone := strings.TrimSpace(value)
	if addressAlone.MatchString(alone) && !slices.Contains(wordArguments, name) || addressNames.MatchString(name) && isWebAddress(alone) {
		return []string{alone}
	}
	found, known := []string{}, map[string]bool{}
	marked := func(words string) {
		for _, link := range markedLinks.FindAllStringSubmatch(words, -1) {
			if !known[link[1]] {
				found, known[link[1]] = append(found, link[1]), true
			}
		}
	}
	marked(linkedText(value))
	marked(value)
	for _, typed := range typedAddress.FindAllString(markedLinks.ReplaceAllString(value, " "), -1) {
		marked(typedLinkOf(typed))
	}
	return found
}

// isWebAddress says whether a value starts as an address on the web does.
func isWebAddress(value string) bool {
	start := strings.ToLower(value)
	return strings.HasPrefix(start, "http://") || strings.HasPrefix(start, "https://")
}

// linkPlaces are the addresses a call has the server ask, or a screen by
// itself: a link in what it writes, for its preview, and one it gives anywhere
// else — an app's manifest says where events, buttons and commands are sent,
// an icon where it is read from. A message that asks for no previews has only
// what it shows, and a canvas, whose links wait to be pressed, one with a
// picture or a card in it: Markdown may say its address lines away. The pictures
// are found as what shows them does too, however their address is written.
func (w *web) linkPlaces(ctx context.Context, call *slackapi.Call) []account.OutsidePlace {
	quiet := strings.HasPrefix(call.Method, "chat.") && arg(call, "unfurl_links") == "false" && arg(call, "unfurl_media") == "false"
	places, found := []account.OutsidePlace{}, map[string]bool{}
	add := func(links ...string) {
		for _, link := range links {
			if !found[link] {
				found[link] = true
				places = append(places, account.OutsidePlace{ID: link, Name: link, Address: true})
			}
		}
	}
	var walk func(name string, value any)
	walk = func(name string, value any) {
		switch held := value.(type) {
		case string:
			var inner any
			if text := strings.TrimSpace(held); (strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[")) && json.Unmarshal([]byte(text), &inner) == nil {
				walk(name, inner)
				// Words are said as they are, whatever else they read as.
				if slices.Contains(wordArguments, name) {
					add(addressesWritten(name, held)...)
				}
			} else if name == "markdown" && !strings.Contains(held, "![") {
				return
			} else if !quiet || shownAddresses.MatchString(name) {
				add(addressesWritten(name, held)...)
			}
		case []any:
			for _, one := range held {
				walk(name, one)
			}
		case map[string]any:
			for _, key := range slices.Sorted(maps.Keys(held)) {
				walk(key[max(0, len(key)-longestArgument):], held[key])
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(call.Args)) {
		if name == "token" {
			continue
		}
		if quiet && slices.Contains(wordArguments, name) {
			continue
		}
		walk(name, call.Args[name])
	}
	shown := canvasdoc.Places{}
	if origin, err := w.api.Origin(call); err == nil {
		shown = placesOf(origin)
	}
	for _, address := range picturesOf(call.Args, shown) {
		if from := w.pictureFrom(ctx, address); from != "" {
			add(from)
		}
	}
	return places
}
