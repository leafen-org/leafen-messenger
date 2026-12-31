package messenger

import (
	"context"
	"errors"
	"strings"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What a search's pieces (search_line.go) ask, read for the person searching:
// whom a modifier names, which conversation, which days.

// typed is what a search's words and modifiers say, read (parseQuery), for
// its messages and its files alike.
type typed struct {
	query store.Query
	// none is a modifier that names nothing the person may see: nothing is
	// found.
	none bool
}

// dayOf reads a day, month or year as the times it spans, where the person
// is: a month by its English name is the last one of it, this one among them.
func dayOf(text string, now time.Time) (time.Time, time.Time, bool) {
	loc := now.Location()
	switch strings.ToLower(text) {
	case "today":
		day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
		return day, day.AddDate(0, 0, 1), true
	case "yesterday":
		day := time.Date(now.Year(), now.Month(), now.Day()-1, 0, 0, 0, 0, loc)
		return day, day.AddDate(0, 0, 1), true
	}
	for month := time.January; month <= time.December; month++ {
		if !strings.EqualFold(text, month.String()) {
			continue
		}
		year := now.Year()
		if month > now.Month() {
			year--
		}
		start := time.Date(year, month, 1, 0, 0, 0, 0, loc)
		return start, start.AddDate(0, 1, 0), true
	}
	for _, form := range []struct {
		layout string
		step   func(time.Time) time.Time
	}{
		{"2006-01-02", func(at time.Time) time.Time { return at.AddDate(0, 0, 1) }},
		{"2006-01", func(at time.Time) time.Time { return at.AddDate(0, 1, 0) }},
		{"2006", func(at time.Time) time.Time { return at.AddDate(1, 0, 0) }},
	} {
		if at, err := time.ParseInLocation(form.layout, text, loc); err == nil {
			return at, form.step(at), true
		}
	}
	return time.Time{}, time.Time{}, false
}

// searchedPerson is whom a modifier names: "me", <@ID> as the screens' chips
// write one, or a name — whole, else the start of one person's.
func (w *web) searchedPerson(ctx context.Context, me caller, name string) (store.Person, bool, error) {
	id, chip := strings.CutPrefix(name, "<@")
	name = strings.TrimSuffix(strings.TrimPrefix(id, "@"), ">")
	name, _, _ = strings.Cut(name, "|")
	if name == "me" {
		return store.Person{PK: me.user.PK, ID: me.user.ID}, true, nil
	}
	one, err := me.data.PersonByID(ctx, me.workspace, name)
	if err == nil || chip || !errors.Is(err, store.ErrNotFound) {
		if errors.Is(err, store.ErrNotFound) {
			return one, false, nil
		}
		return one, err == nil, err
	}
	everyone, err := w.people.called(ctx, me)
	if err != nil {
		return store.Person{}, false, err
	}
	if whole := calledWhole(everyone, name); len(whole) > 0 {
		return whole[0], true, nil
	}
	started, begins := []store.Person{}, calledAs(name)
	for _, one := range everyone {
		if begins != "" && strings.HasPrefix(calledAs(one.Name()), begins) {
			started = append(started, one.Person)
		}
	}
	if len(started) == 1 {
		return started[0], true, nil
	}
	return store.Person{}, false, nil
}

// searchedChannel is the conversation a modifier names, of those the caller
// reads: <#ID> as the screens' chips write one, its ID, or a channel's name.
func (w *web) searchedChannel(ctx context.Context, me caller, value string) (int64, bool, error) {
	name := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(value, "<#"), "#"), ">")
	id, _, _ := strings.Cut(name, "|")
	if _, label, ok := strings.Cut(name, "|"); ok {
		name = label
	}
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
	if err == nil {
		return channel.PK, true, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return 0, false, err
	}
	pk, err := me.data.ChannelNamed(ctx, me.workspace.Org, strings.ToLower(name), append([]string{me.workspace.ID}, me.placeIDs()...)...)
	if errors.Is(err, store.ErrNotFound) || (err == nil && pk == 0) {
		return 0, false, nil
	} else if err != nil {
		return 0, false, err
	}
	if channel, err = me.data.ChannelByPK(ctx, me.user.PK, pk); err == nil {
		// One of a name the caller doesn't read is none to them.
		channel, err = me.data.ConversationByID(ctx, me.user.PK, me.workspace, channel.ID)
	}
	if errors.Is(err, store.ErrNotFound) {
		return 0, false, nil
	}
	return channel.PK, err == nil, err
}

// parseQuery reads what a person typed into a search for them.
func (w *web) parseQuery(ctx context.Context, me caller, text string) (typed, error) {
	read := typed{}
	prefs, err := me.data.Prefs(ctx, me.user.PK)
	if err != nil {
		return read, err
	}
	// The channels the person leaves out of their searches (환경설정 › 고급).
	for _, id := range strings.Split(prefs["search_exclude"], ",") {
		if id == "" {
			continue
		}
		if channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id); err == nil {
			read.query.Out = append(read.query.Out, channel.PK)
		}
	}
	// Days are the person's own.
	now := w.now()
	now = now.In(personZone(prefs, now.Location()))
	pieces, err := w.piecesOf(ctx, me, text)
	if err != nil {
		return read, err
	}
	for _, one := range pieces {
		switch {
		case one.phrase && strings.TrimSpace(one.text) == "":
		case one.out:
			except := typed{}
			known, err := w.readModifier(ctx, me, &except, one, now)
			switch {
			case err != nil:
				return read, err
			case !known && one.phrase:
				read.query.WithoutPhrases = append(read.query.WithoutPhrases, one.text)
			case !known:
				read.query.Without = append(read.query.Without, one.text)
			// What names nothing the person sees leaves nothing out.
			case !except.none:
				read.query.Except = append(read.query.Except, except.query)
			}
		case one.phrase:
			read.query.Phrases = append(read.query.Phrases, one.text)
		default:
			known, err := w.readModifier(ctx, me, &read, one, now)
			if err != nil {
				return read, err
			}
			// One that says nothing known is a word like any other.
			if !known {
				read.query.Words = append(read.query.Words, one.text)
			}
		}
	}
	read.query.Called, err = w.people.calledOn(ctx, me)
	return read, err
}

// readModifier keeps a search to what one modifier names; false where it says
// nothing known.
func (w *web) readModifier(ctx context.Context, me caller, read *typed, one piece, now time.Time) (bool, error) {
	query := &read.query
	switch one.modifier {
	case "in":
		if strings.EqualFold(one.value, "activity") {
			query.Noticed = true
			return true, nil
		}
		inside, err := w.searchedPlaces(ctx, me, one)
		query.In = append(query.In, inside...)
		read.none = read.none || len(inside) == 0
		return true, err
	case "from", "to", "with":
		who, ok, err := w.searchedPerson(ctx, me, one.value)
		if err != nil || !ok {
			read.none = true
			return true, err
		}
		switch one.modifier {
		case "from":
			query.From = append(query.From, who.PK)
		case "to":
			query.To = append(query.To, who.PK)
		default:
			query.With, query.WithID = who.PK, who.ID
		}
		return true, nil
	case "before", "after", "on", "during":
		start, end, ok := dayOf(one.value, now)
		switch {
		case !ok:
		case one.modifier == "before":
			query.Before = start.UnixMicro()
		case one.modifier == "after":
			query.After = end.UnixMicro() - 1
		default:
			query.After, query.Before = start.UnixMicro()-1, end.UnixMicro()
		}
		return ok, nil
	case "has", "hasmy", "is", "type":
		return read.keepsTo(one.modifier, strings.ToLower(one.value)), nil
	}
	return false, nil
}

// searchedPlaces are the conversations an in: names: a direct message with
// someone (in:@person), those of a section of the caller's sidebar, or a
// channel; none for one that isn't there for them.
func (w *web) searchedPlaces(ctx context.Context, me caller, one piece) ([]int64, error) {
	if one.place != 0 {
		return []int64{one.place}, nil
	}
	if id, ok := sectionAsked(one.value); ok {
		return w.searchedSection(ctx, me, id)
	}
	place, found := int64(0), false
	if strings.HasPrefix(one.value, "@") || strings.HasPrefix(one.value, "<@") {
		who, ok, err := w.searchedPerson(ctx, me, one.value)
		if err != nil || !ok {
			return nil, err
		}
		if place, err = w.talkOf(ctx, me, [][]store.Person{{who}}); err != nil {
			return nil, err
		}
		found = place != 0
	} else {
		var err error
		if place, found, err = w.searchedChannel(ctx, me, one.value); err != nil {
			return nil, err
		}
	}
	if !found {
		return nil, nil
	}
	return []int64{place}, nil
}
