package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/servicelinks"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/trial"
)

// Links to the server's other services' things — a page, a database, a
// drive's file or folder — put in a message, read through the server's one
// set of links between services (internal/servicelinks): the thing stays
// in its service, once, and each person sees the link's card as that
// service lets them (links.cards) — what it is where they can open it,
// that they can't where they can't, that it was deleted where it was.
// Whoever put the link in a conversation hears who in it can't open it
// (links.reach) and may give them access within their own rights, by the
// holding service's sharing rules (links.share), asked as they share it.
// Someone still without access asks the thing's owner on the holding service's
// own screen. A link kept by itself, in a conversation's folder, is offered the
// name its page gives itself, and one being written has the card its message
// will (links.preview). These are the messenger's own
// methods, for its screens; the Web API has none. Each asks as the caller is — the person, their agent or an
// app acting as them —, which the holding service judges as it judges their own
// requests to it.

// UseServiceLinks hands the messenger a set of links between services in
// place of the server's own (servicelinks.Server), as its tests do.
func (service *Service) UseServiceLinks(set *servicelinks.Set) {
	service.mu.Lock()
	defer service.mu.Unlock()
	service.links = set
}

func (service *Service) serviceLinks() *servicelinks.Set {
	service.mu.RLock()
	defer service.mu.RUnlock()
	if service.links != nil {
		return service.links
	}
	return servicelinks.Server()
}

// ownLink says whether a link names a thing of one of the server's
// services, whose card the screens draw for each reader: no preview is read
// of it as of a page on the web.
func (service *Service) ownLink(ctx context.Context, link string) bool {
	_, ours, err := service.serviceLinks().Reach(ctx, account.Identity{}, link, nil)
	return ours && err == nil
}

// maxCardLinks is how many links one links.cards reads.
const maxCardLinks = 100

func (w *web) registerLinks(api *slackapi.API) {
	api.Handle(linksCardsMethod, reading(w.linksCards))
	api.Handle(linksPreviewMethod, reading(w.linksPreview))
	api.Handle(linksReachMethod, reading(w.linksReach))
	api.Handle(linksShareMethod, changing(w.linksShare))
	w.registerAccessAsks(api)
}

// linksCards are the cards of the links asked about, for the caller: one
// for each that names a thing of the server's, in their order.
func (w *web) linksCards(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	links := listArg(call, "links")
	if len(links) == 0 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if len(links) > maxCardLinks {
		return nil, slackapi.Refuse("too_many_links")
	}
	cards, err := w.service.serviceLinks().Cards(ctx, me.account, links)
	if err != nil {
		return nil, err
	}
	shown := make([]linkCardWire, 0, len(cards))
	for _, card := range cards {
		shown = append(shown, cardObject(card))
	}
	return slackapi.Answer(linksCardsAnswer{Cards: shown}), nil
}

// linksPreview is what a page on the web calls itself, and its site's icon, and
// what the card of a message with its link would say of it, read under the rules a message's link previews are (unfurl.go): public
// addresses only, the person's reads a few at a time, no website the workspace
// blocked, and nothing of the server's own, whose cards say each reader what
// they are. A page that couldn't be read has nothing to say.
func (w *web) linksPreview(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	link := arg(call, "link")
	if !strings.HasPrefix(link, "https://") && !strings.HasPrefix(link, "http://") {
		return nil, slackapi.Refuse("invalid_link")
	}
	blocked, err := w.previewsBlocked(ctx, me, nil)
	if err != nil {
		return nil, err
	}
	answer := linksPreviewAnswer{}
	read := w.service.linkPreviews()
	if read == nil || w.unread(ctx, blocked, link) {
		return slackapi.Answer(answer), nil
	}
	reader := me.linksReader()
	page := w.previews.reading(w.now, func(ctx context.Context, link string) (LinkPreview, error) { return read(ctx, reader, link) })
	if preview, err := page(ctx, link); err == nil {
		answer.Title, answer.Icon = preview.Title, preview.IconURL
		if preview.hasCard() {
			answer.Site, answer.Text = preview.siteOf(link), preview.Description
		}
	}
	return slackapi.Answer(answer), nil
}

// cardObject is a link's card as the screens read it.
// What describes it is written, "" and false too, where the reader can open
// it, and none of it where they can't.
func cardObject(card servicelinks.Card) linkCardWire {
	shown := linkCardWire{URL: card.Address, Service: card.Service, CanOpen: card.CanOpen, Gone: card.Gone}
	if !card.CanOpen {
		return shown
	}
	role := string(card.Role)
	shown.Kind, shown.ID, shown.Role, shown.CanShare = &card.Kind, &card.ID, &role, &card.CanShare
	shown.Title, shown.Icon, shown.Thumbnail, shown.MimeType, shown.Owner = &card.Title, &card.Icon, &card.Thumbnail, &card.MimeType, &card.Owner
	if !card.Modified.IsZero() {
		shown.Modified = card.Modified.Unix()
	}
	return shown
}

// reach is who of a conversation's people can't open what a link names:
// the people (their user and account IDs, the caller aside), those of them
// who can't, and the caller's own card of it.
type reach struct {
	users, accounts []string
	cant            []int
	card            servicelinks.Card
}

func (w *web) reachOf(ctx context.Context, me caller, conversation int64, link string) (reach, error) {
	set := w.service.serviceLinks()
	cards, err := set.Cards(ctx, me.account, []string{link})
	if err != nil {
		return reach{}, err
	}
	if len(cards) == 0 {
		return reach{}, slackapi.Refuse("link_not_found")
	}
	users, accounts, err := me.data.MemberPeople(ctx, conversation)
	if err != nil {
		return reach{}, err
	}
	found := reach{card: cards[0]}
	for at, account := range accounts {
		if account != me.account.UserID {
			found.users, found.accounts = append(found.users, users[at]), append(found.accounts, account)
		}
	}
	cant, _, err := set.Reach(ctx, me.account, link, found.accounts)
	if refusal := (servicelinks.Refusal{}); errors.As(err, &refusal) {
		return reach{}, slackapi.Refuse(string(refusal.Reason))
	}
	if err != nil {
		return reach{}, err
	}
	for at, account := range found.accounts {
		if slices.Contains(cant, account) {
			found.cant = append(found.cant, at)
		}
	}
	return found, nil
}

// linksReach is who of a conversation's people can't open what a link put
// in it names, which of them would come in as guests, and whether the caller
// may give them access, and as what.
func (w *web) linksReach(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	found, err := w.reachOf(ctx, me, channel.PK, arg(call, "link"))
	if err != nil {
		return nil, err
	}
	guests, err := w.comeAsGuests(ctx, me, arg(call, "link"), found)
	if err != nil {
		return nil, err
	}
	cant := []string{}
	for _, at := range found.cant {
		cant = append(cant, found.users[at])
	}
	return slackapi.Answer(linksReachAnswer{Cant: cant, Guests: guests, Card: cardObject(found.card)}), nil
}

// comeAsGuests is those who can't open what a link names, by their user IDs,
// whom access to it brings in as guests of its organization: said to whoever
// gives it before they do.
func (w *web) comeAsGuests(ctx context.Context, me caller, link string, found reach) ([]string, error) {
	accounts := []string{}
	for _, at := range found.cant {
		accounts = append(accounts, found.accounts[at])
	}
	come, err := w.service.serviceLinks().Guests(ctx, me.account, link, accounts)
	if refusal := (servicelinks.Refusal{}); errors.As(err, &refusal) {
		return nil, slackapi.Refuse(string(refusal.Reason))
	}
	if err != nil {
		return nil, err
	}
	guests := []string{}
	for _, at := range found.cant {
		if slices.Contains(come, found.accounts[at]) {
			guests = append(guests, found.users[at])
		}
	}
	return guests, nil
}

// linksShare gives those of a conversation's people who can't open what a
// link names access to it (the users asked, or all of them), as the role
// asked, from the caller, by the holding service's rules: whom it gave
// access to and whom it couldn't, each with why.
func (w *web) linksShare(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	role := servicelinks.Role(arg(call, "role"))
	if role.Rank() == 0 {
		return nil, slackapi.Refuse("invalid_role")
	}
	link := arg(call, "link")
	found, err := w.reachOf(ctx, me, channel.PK, link)
	if err != nil {
		return nil, err
	}
	asked := listArg(call, "users")
	people, users := []string{}, map[string]string{}
	for _, at := range found.cant {
		if len(asked) == 0 || slices.Contains(asked, found.users[at]) {
			people = append(people, found.accounts[at])
			users[found.accounts[at]] = found.users[at]
		}
	}
	given, refused := []string{}, map[string]linkRefusalWire{}
	if len(people) == 0 {
		return slackapi.Answer(linksShareAnswer{Given: given, Refused: refused}), nil
	}
	// An app's or an agent's is asked of its person once it was tried: a share
	// that isn't theirs to give is refused unasked, as the holding service would.
	if trial.Only(ctx) && !found.card.CanShare {
		return nil, slackapi.Refuse(string(servicelinks.NotPermitted))
	}
	if err := trial.Acts(ctx); err != nil {
		return nil, err
	}
	shared, _, err := w.service.serviceLinks().Share(ctx, servicelinks.Share{
		Actor: me.account, Address: link, People: people, Role: role, Notify: flag(call, "notify"), Said: servicelinks.SaidOf(me.account),
	})
	if refusal := (servicelinks.Refusal{}); errors.As(err, &refusal) {
		return nil, slackapi.Refuse(string(refusal.Reason))
	}
	if err != nil {
		return nil, err
	}
	for _, account := range shared.Given {
		if user, ok := users[account]; ok {
			given = append(given, user)
		}
	}
	// Those given it read its card again where they have it open, now.
	if len(shared.Given) > 0 {
		w.live.Send(shared.Given, realtime.Event(slackapi.Fields(linkAccessGivenEventWire{Type: linkAccessGivenEvent, Link: link})))
	}
	for account, refusal := range shared.Refused {
		if user, ok := users[account]; ok {
			refused[user] = linkRefusalWire{Reason: string(refusal.Reason), Code: refusal.Code, Message: refusal.Message}
		}
	}
	return slackapi.Answer(linksShareAnswer{Given: given, Refused: refused}), nil
}

// listArg is an argument that lists words: a JSON array, as the screens
// send it, or words between commas.
func listArg(call *slackapi.Call, name string) []string {
	found := []string{}
	add := func(word string) {
		if word = strings.TrimSpace(word); word != "" && !slices.Contains(found, word) {
			found = append(found, word)
		}
	}
	switch value := call.Args[name].(type) {
	case []any:
		for _, one := range value {
			if word, ok := one.(string); ok {
				add(word)
			}
		}
		return found
	}
	words := arg(call, name)
	var listed []string
	if strings.HasPrefix(words, "[") && json.Unmarshal([]byte(words), &listed) == nil {
		for _, word := range listed {
			add(word)
		}
		return found
	}
	for _, word := range strings.Split(words, ",") {
		add(word)
	}
	return found
}
