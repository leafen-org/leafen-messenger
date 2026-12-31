package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/richtext"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What an installed app's person is asked before it does what can't be
// taken back, lets people in, or says something people outside read: what
// it does, to what and to whom, by the names the person reads on their own
// screens. An agent's key is asked about the same, and about what
// administrators alone do (admin_questions.go), where its connection asks.

// asking is a method's question: what it does, and whether it can't be
// undone.
type asking struct {
	// means is what it does by its meaning, which the screens say in every
	// language (internal/meant): what an installed app may ask for has one.
	// ko and en are the words of what only an agent's person is asked, in
	// their conversation.
	means  meant.Line
	ko, en string
	final  bool
	// once is one a person says yes to for that time alone, never for an
	// hour. An hour's yes is to what the question names (means, or ko and en)
	// by this method, or by the one kind names, which does the same.
	once bool
	kind string
	// always is one asked on any connection, one handed everything too: an
	// agent's only proof of its person (account.Checks.TakeReauth) is their yes.
	always bool
	// outside is one someone in no workspace yet calls too (people.joiner).
	outside bool
	// about names what it is done to, and what more to say of it.
	about func(question *question) error
}

// question is one being worded.
type question struct {
	web  *web
	ctx  context.Context
	me   caller
	call *slackapi.Call
	ko   bool
	// what is what it is done to, by its meaning; to is that as only an
	// agent's person reads it. Neither is set where it isn't said.
	what  *meant.Value
	to    string
	lines []meant.Line
	// final is what makes this one past undoing, where its method isn't
	// always.
	final bool
	// once is what has this one asked each time, whatever its method was said
	// yes to before.
	once bool
	// named is what this one does, where what it sends makes it another thing
	// than its method's name says.
	named *meant.Line
}

func (asked *question) say(ko, en string, values ...any) string {
	if asked.ko {
		return fmt.Sprintf(ko, values...)
	}
	return fmt.Sprintf(en, values...)
}

// own is what is done, in the server's own words.
func (asked *question) own(ko, en string) meant.Line {
	if asked.ko {
		return meant.Own(ko, en, "ko")
	}
	return meant.Own(ko, en, "en")
}

// does names what this request does, in the server's own words, where its
// method does more than one thing: a yes for an hour is to what is named.
func (asked *question) does(ko, en string) {
	line := asked.own(ko, en)
	asked.named = &line
}

// add adds a line in the server's own words, which only an agent's person
// reads; tell one the screens know.
func (asked *question) add(ko, en string, values ...any) {
	asked.tell(meant.Plain(asked.say(ko, en, values...)))
}

func (asked *question) tell(lines ...meant.Line) { asked.lines = append(asked.lines, lines...) }

// errNothingToAsk is a request its question finds nothing in to ask about.
var errNothingToAsk = errors.New("messenger: nothing to ask")

var questions = map[string]asking{
	"chat.delete":                     {means: meant.MessengerDeletesMessage, final: true, about: (*question).message},
	"conversations.archive":           {means: meant.MessengerArchivesChannel, about: (*question).channel},
	"conversations.unarchive":         {means: meant.MessengerUnarchivesChannel, about: (*question).channel},
	"conversations.rename":            {means: meant.MessengerRenamesChannel, about: (*question).renamed},
	"conversations.invite":            {means: meant.MessengerAddsToChannel, about: (*question).invited},
	"conversations.retention.set":     {means: meant.MessengerSetsHistory, about: (*question).history},
	"conversations.mpimToPrivate":     {means: meant.MessengerMakesGroupPrivate, about: (*question).renamed},
	"conversations.kick":              {means: meant.MessengerRemovesFromChannel, about: (*question).invited},
	"canvases.access.set":             {means: meant.MessengerSharesCanvas, about: (*question).shared},
	"canvases.access.delete":          {means: meant.MessengerEndsCanvasShare, about: (*question).shared},
	"canvases.delete":                 {means: meant.MessengerDeletesCanvas, final: true, about: (*question).shared},
	"slackLists.access.set":           {means: meant.MessengerSharesList, about: (*question).shared},
	"links.share":                     {means: meant.MessengerSharesLink, about: (*question).linkShared},
	"slackLists.access.delete":        {means: meant.MessengerEndsListShare, about: (*question).shared},
	"slackLists.delete":               {means: meant.MessengerDeletesList, final: true, about: (*question).shared},
	"slackLists.items.delete":         {means: meant.MessengerDeletesListItem, final: true, about: (*question).items},
	"slackLists.items.deleteMultiple": {means: meant.MessengerDeletesListItems, final: true, about: (*question).items},
	"files.delete":                    {means: meant.MessengerDeletesFile, final: true, about: (*question).file},
	"files.sharedPublicURL":           {means: meant.MessengerOpensFile, about: (*question).file},
	"files.sharing.limit":             {means: meant.MessengerLimitsSharing, about: (*question).limited},
	"files.comments.delete":           {means: meant.MessengerDeletesComment, final: true, about: (*question).comment},
	"emoji.add":                       {means: meant.MessengerAddsEmoji, about: (*question).emoji},
	"emoji.remove":                    {means: meant.MessengerDeletesEmoji, final: true, about: (*question).emoji},
	"usergroups.create":               {means: meant.MessengerMakesGroup, about: (*question).group},
	"usergroups.update":               {means: meant.MessengerChangesGroup, about: (*question).group},
	"usergroups.disable":              {means: meant.MessengerTurnsGroupOff, about: (*question).group},
	"usergroups.enable":               {means: meant.MessengerTurnsGroupOn, about: (*question).group},
	"usergroups.users.update":         {means: meant.MessengerSetsGroupMembers, about: (*question).group},
	"users.deletePhoto":               {means: meant.MessengerDeletesPhoto, final: true},
	"users.invites.send":              {means: meant.MessengerInvites, about: (*question).newcomers},
	"users.invites.link":              {means: meant.MessengerInviteLink, about: (*question).inviteLink},
	"users.invites.resend":            {means: meant.MessengerSendsInvitationAgain, about: (*question).invitation},
	"users.invites.extend":            {means: meant.MessengerExtendsInvitation, about: (*question).invitation},
	"users.invites.revoke":            {means: meant.MessengerRevokesInvitation, about: (*question).invitation},
	"users.invites.revokeAll":         {means: meant.MessengerRevokesInvitations, about: (*question).invitations},
	"workflows.delete":                {means: meant.MessengerDeletesWorkflow, final: true, about: (*question).workflow},
	"workflows.publish":               {means: meant.MessengerPublishesWorkflow, about: (*question).workflow},
	"workflows.unpublish":             {means: meant.MessengerUnpublishesWorkflow, about: (*question).workflow},
	"workflows.update":                {means: meant.MessengerPublishesWorkflow, kind: "workflows.publish", about: (*question).start},
}

// AppQuestion words what an installed app asks its person before a request
// AppRule says is asked about (app.Service's AppQuestion).
func (service *Service) AppQuestion(request *http.Request, language string) (account.AppQuestion, error) {
	method, _ := strings.CutPrefix(request.URL.Path, Prefix+"api/")
	asked, known := questions[method]
	if !known {
		asked, known = adminQuestions[method]
	}
	person, signed := account.FromRequest(request)
	if !known || !signed || service.Data() == nil {
		return account.AppQuestion{}, nil
	}
	args, err := slackapi.Args(request)
	if err != nil {
		return account.AppQuestion{}, err
	}
	call := &slackapi.Call{Request: request, Args: args, Method: method, Person: person, Authed: true}
	if refusal := slackapi.RefusedFirst(call); refusal != nil {
		// Refused before it looks at anything: the answer, as the method's.
		return account.AppQuestion{}, account.AppRefusal{Status: http.StatusOK, Body: map[string]any{"ok": false, "error": refusal.Code}}
	}
	ctx := request.Context()
	find := service.web.people.member
	if asked.outside {
		find = service.web.people.joiner
	}
	me, err := find(ctx, call)
	worded := &question{web: service.web, ctx: ctx, me: me, call: call, ko: strings.HasPrefix(language, "ko")}
	if err == nil {
		err = service.web.unasked(ctx, call)
	}
	if err == nil && asked.about != nil {
		err = asked.about(worded)
	}
	if errors.Is(err, errNothingToAsk) {
		return account.AppQuestion{}, account.ErrAppUnasked
	}
	refusal := &slackapi.Error{}
	if errors.As(err, &refusal) || errors.Is(err, store.ErrNotFound) {
		// What it is done to isn't there, or isn't theirs to do: that is the
		// answer, and nobody is asked for a yes that leads nowhere.
		code := "not_found"
		if refusal.Code != "" {
			code = refusal.Code
		}
		return account.AppQuestion{}, account.AppRefusal{Status: http.StatusOK, Body: map[string]any{"ok": false, "error": code}}
	} else if err != nil {
		return account.AppQuestion{}, err
	}
	does := asked.means
	if does.Means == "" {
		does = worded.own(asked.ko, asked.en)
	}
	if worded.named != nil {
		does = *worded.named
	}
	switch {
	case worded.what != nil:
		does = meant.On(does, *worded.what)
	case worded.to != "":
		does = meant.On(does, meant.PlainWords(worded.to))
	}
	kind := asked.kind
	if kind == "" {
		kind = method
	}
	if asked.once || worded.once {
		kind = ""
	}
	question := account.AppQuestion{Final: asked.final || worded.final, Kind: kind, Always: asked.always}
	question.Say(language, does, worded.lines, nil)
	return question, nil
}

// AgentAsks says which requests a connection's key makes wait for its
// person's yes (app.Service's AgentAsks): what an installed app asks about,
// and what administrators alone do that can't be taken back, lets people in
// or out, opens something to them or changes what keeps them safe — every
// change of administrators', about apps and of what is shared with other
// organizations but those admin_unasked.go, app_unasked.go and
// connect_questions.go say why it doesn't ask about, so one forgotten asks.
func AgentAsks(request *http.Request) bool {
	method, ok := strings.CutPrefix(request.URL.Path, Prefix+"api/")
	return ok && asksAgents(method)
}

func asksAgents(method string) bool {
	_, asks := questions[method]
	_, administers := adminQuestions[method]
	return asks || administers || slackapi.MethodChanges(method) &&
		(strings.HasPrefix(method, "admin.") && adminUnasked[method] == "" || aboutApps(method) && appUnasked[method] == "" ||
			connects(method) && connectUnasked[method] == "")
}

// short is text on one line, no longer than one reads.
func short(text string, most int) string { return meant.OneLine(text, most) }

// every is names on one line, none left out: a yes is to all of them.
func every(names []string) string { return meant.OneLine(strings.Join(names, ", "), math.MaxInt) }

func quoted(name string) string { return "‘" + short(name, 80) + "’" }

// on is what a question is about.
func (asked *question) on(what meant.Value) { asked.what = &what }

// titled is a thing by its name.
func titled(name string) meant.Value { return meant.Quoted(meant.Text(name, 80)) }

// place names a conversation as its person reads it.
func (asked *question) place(named string) (meant.Value, error) {
	if strings.HasPrefix(named, "#") {
		return meant.Text(named, 80), nil
	}
	if strings.HasPrefix(named, "U") || strings.HasPrefix(named, "W") {
		person, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, named)
		if err != nil {
			return meant.Value{}, err
		}
		with, err := asked.calledIn(person)
		if err != nil {
			return meant.Value{}, err
		}
		return meant.Said(meant.MessengerDirectMessages(with[0])), nil
	}
	channel, err := asked.me.data.ConversationByID(asked.ctx, asked.me.user.PK, asked.me.workspace, named)
	if err != nil {
		return meant.Value{}, err
	}
	if channel.Kind == "public" || channel.Kind == "private" {
		return meant.Text("#"+channel.Name, 81), nil
	}
	ids, err := asked.me.data.MemberIDs(asked.ctx, channel.PK)
	if err != nil {
		return meant.Value{}, err
	}
	others := []store.Person{}
	for _, id := range ids {
		if id == asked.me.user.ID {
			continue
		}
		person, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, id)
		if err != nil {
			return meant.Value{}, err
		}
		others = append(others, person)
	}
	with, err := asked.calledIn(others...)
	return meant.Said(meant.MessengerDirectMessages(meant.List(with))), err
}

func (asked *question) channel() error {
	place, err := asked.place(arg(asked.call, "channel"))
	asked.on(place)
	return err
}

func (asked *question) message() error {
	channel, message, err := asked.web.message(asked.ctx, asked.me, asked.call, "ts")
	if err == nil {
		err = asked.web.deletable(asked.ctx, asked.me, channel, message)
	}
	if err != nil {
		return err
	}
	if message.User != asked.me.user.PK {
		people, err := asked.me.data.PeopleByPK(asked.ctx, asked.me.workspace, []int64{message.User})
		if err != nil {
			return err
		}
		by, err := asked.calledIn(people[message.User])
		if err != nil {
			return err
		}
		asked.tell(meant.MessengerWrittenBy(by[0]))
	}
	words := message.Text
	if words == "" {
		words = richtext.Words(message.Blocks)
	}
	if words == "" {
		// None of its own: what it holds says which it is, a message sent on or an app's card, and its files.
		held, files := map[string]any{}, []map[string]any{}
		if message.Attachments != "" {
			held["attachments"] = json.RawMessage(message.Attachments)
		}
		called := []string{}
		for _, file := range message.Files {
			files = append(files, map[string]any{"id": file.ID})
			if !file.Deleted && !file.Hidden && !file.CutOff {
				called = append(called, cmp.Or(file.Title, file.Name))
			}
		}
		held["files"] = files
		words = strings.TrimSpace(cardsSaid(asked.ctx, asked.me, held, true) + " " + strings.Join(called, ", "))
	}
	if words != "" {
		asked.tell(meant.Only(meant.Quoted(meant.Text(words, 200))))
	}
	return asked.channel()
}

func (asked *question) renamed() error {
	asked.tell(meant.Field(meant.MessengerLabelNewName, meant.Text("#"+arg(asked.call, "name"), 81)))
	return asked.channel()
}

// whom are those a call names, by name; someone there isn't, by the ID they are
// named by.
func (asked *question) whom(field string) ([]meant.Value, error) {
	ids, err := names(asked.call, field)
	if err != nil {
		return nil, err
	}
	people, nobody := []store.Person{}, []meant.Value{}
	for _, id := range ids {
		person, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, id)
		if errors.Is(err, store.ErrNotFound) {
			nobody = append(nobody, meant.Text(id, 80))
			continue
		} else if err != nil {
			return nil, err
		}
		people = append(people, person)
	}
	called, err := asked.calledIn(people...)
	if err != nil {
		return nil, err
	}
	return append(called, nobody...), asked.withPlaces(people, called)
}

// withPlaces puts beside each app's bot of those called where the app runs,
// whole: whoever lets it in where people talk or write lets what is there go to
// that address.
func (asked *question) withPlaces(people []store.Person, called []meant.Value) error {
	if !slices.ContainsFunc(people, func(person store.Person) bool { return person.Kind == "bot" }) {
		return nil
	}
	installed, err := asked.web.apps.installed(asked.ctx)
	for _, one := range installed {
		at := slices.IndexFunc(people, func(person store.Person) bool { return person.PK == one.bot.PK })
		if at < 0 {
			continue
		}
		places := []string{}
		for _, place := range one.runsAt(cmpOr(one.manifest.Settings.Events.URL, one.manifest.Settings.Interactivity.URL)) {
			if place.ID != one.app.ID {
				places = append(places, place.ID)
			}
		}
		if len(places) > 0 {
			called[at] = meant.Whole(short(people[at].Name(), 40) + " (" + strings.Join(places, ", ") + ")")
		}
	}
	return err
}

// people is whom as a line in the server's own words tells them, "" for none.
func (asked *question) people(field string) (string, error) {
	named, err := asked.whom(field)
	if err != nil || len(named) == 0 {
		return "", err
	}
	return meant.List(named).In(map[bool]string{true: "ko", false: "en"}[asked.ko]), nil
}

func (asked *question) invited() error {
	field := "users"
	if asked.call.Method == "conversations.kick" {
		field = "user"
	}
	people, err := asked.whom(field)
	if err != nil {
		return err
	}
	if field == "users" {
		asked.tell(meant.Field(meant.MessengerLabelAdded, meant.List(people)), meant.MessengerReadsEarlier)
	} else {
		asked.tell(meant.Field(meant.MessengerLabelRemoved, meant.List(people)))
	}
	return asked.channel()
}

func (asked *question) file() error {
	file, err := asked.web.file(asked.ctx, asked.me, asked.call)
	asked.on(titled(file.Title))
	return err
}

func (asked *question) comment() error {
	_, file, comment, err := asked.web.ownComment(asked.ctx, asked.call, true)
	if err != nil {
		return err
	}
	asked.on(titled(file.Title))
	said := comment.Text
	if said == "" {
		// Files alone are named.
		held, err := asked.me.data.CommentFiles(asked.ctx, []string{comment.ID})
		if err != nil {
			return err
		}
		names := []string{}
		for _, one := range held[comment.ID] {
			names = append(names, one.Name)
		}
		said = strings.Join(names, ", ")
	}
	asked.tell(meant.Only(meant.Quoted(meant.Text(said, 200))))
	return nil
}

func (asked *question) emoji() error {
	asked.on(meant.Text(":"+short(strings.Trim(arg(asked.call, "name"), ":"), 80)+":", 83))
	return nil
}

func (asked *question) group() error {
	// What its method reads, whatever else the call names: a name changes with
	// update alone, and who is in it with create and users.update.
	method := asked.call.Method
	if method == usergroupsCreateMethod {
		asked.on(titled(arg(asked.call, "name")))
		asked.newHandle(store.Usergroup{})
	} else {
		group, err := asked.web.usergroupNamed(asked.ctx, asked.me, asked.call)
		if err != nil {
			return err
		}
		asked.on(meant.Text("@"+group.Handle, 81))
		if name := arg(asked.call, "name"); method == usergroupsUpdateMethod && name != "" && name != group.Name {
			asked.tell(meant.Field(meant.MessengerLabelNewName, meant.Text(name, 80)))
		}
		if method == usergroupsUpdateMethod {
			asked.newHandle(group)
		}
	}
	if method == usergroupsCreateMethod || method == usergroupsUsersUpdateMethod {
		people, err := asked.whom("users")
		if err != nil {
			return err
		}
		if len(people) > 0 {
			asked.tell(meant.Field(meant.MessengerLabelMembers, meant.List(people)))
		}
	}
	if method != usergroupsCreateMethod && method != usergroupsUpdateMethod {
		return nil
	}
	// The channels its people are put in.
	places := []meant.Value{}
	for _, id := range listed(asked.call, "channels") {
		place, err := asked.place(id)
		if err != nil {
			return found(err, "channel_not_found")
		}
		places = append(places, place)
	}
	if len(places) > 0 {
		asked.tell(meant.Field(meant.CardChannels, meant.List(places)))
	}
	return nil
}

// namedALine is how many names a question's line has: more go on in the next.
const namedALine = 20

func (asked *question) newcomers() error {
	// Accounts of the server named by their IDs: some are invited at their
	// addresses, the others come in with nothing for them to take up.
	addresses, picked, err := asked.web.whoIsInvited(asked.ctx, asked.me, asked.call)
	if err != nil {
		return err
	}
	members, err := asked.me.data.People(asked.ctx, asked.me.workspace)
	if err != nil {
		return err
	}
	// Those it lets in, who aren't all it names: the answer says why of each it
	// doesn't.
	emails, put := []string{}, []ServerPerson{}
	for _, one := range addresses {
		if address, why := mailable(one, members); why == "" {
			emails = append(emails, address)
		}
	}
	for _, one := range picked {
		if _, why, err := asked.web.addable(asked.ctx, one, members); err != nil {
			return err
		} else if why == "" {
			put = append(put, one)
		}
	}
	asked.on(titled(asked.me.workspace.Name))
	if len(emails) > 0 {
		asked.tell(meant.Field(meant.MessengerLabelInvited, meant.Wholes(emails)))
	}
	// They are in at once, with nobody else to say yes: every one is named,
	// however many, where a line only counts those past its first few.
	for some := range slices.Chunk(put, namedALine) {
		added := make([]string, 0, len(some))
		for _, one := range some {
			added = append(added, one.Name)
		}
		asked.tell(meant.Field(meant.MessengerLabelAdded, meant.Names(added)))
	}
	kind, channels, err := asked.web.invitedInto(asked.ctx, asked.me, asked.call)
	if err != nil {
		return err
	}
	if err := asked.comingInto(kind, channels, arg(asked.call, "message")); err != nil {
		return err
	}
	person, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, asked.me.user.ID)
	if err != nil {
		return err
	}
	waits, err := invitesWait(asked.ctx, asked.me, person.Role, arg(asked.call, "type"))
	if waits {
		asked.tell(meant.MessengerAdministratorsDecide)
	}
	return err
}

// comingInto tells what whoever is let in comes into — a guest those channels
// alone, a member every public one to read and those they are added to, a
// private one among them — and the words they are sent with it. Every channel
// is named, however many.
func (asked *question) comingInto(role string, channels []int64, words string) error {
	called := meant.MessengerLabelGuestsOf
	if !isGuest(role) {
		called = meant.CardChannels
		asked.tell(meant.MessengerComeAsMembers)
	}
	for some := range slices.Chunk(channels, namedALine) {
		places := make([]meant.Value, 0, len(some))
		for _, pk := range some {
			// One deleted since it was asked for nobody comes into.
			channel, err := asked.me.data.ChannelByPK(asked.ctx, asked.me.user.PK, pk)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return err
			}
			if err == nil {
				places = append(places, meant.Text("#"+channel.Name, 81))
			}
		}
		if len(places) > 0 {
			asked.tell(meant.Field(called, meant.List(places)))
		}
	}
	if words = strings.TrimSpace(words); words != "" {
		asked.tell(meant.Field(meant.PagesFieldInviteMessage, meant.Text(words, mostInviteWords)))
	}
	return nil
}

func (asked *question) workspace() error {
	asked.on(titled(asked.me.workspace.Name))
	return nil
}

func (asked *question) inviteLink() error {
	asked.on(titled(asked.me.workspace.Name))
	asked.tell(meant.MessengerAnyoneJoins)
	return nil
}
