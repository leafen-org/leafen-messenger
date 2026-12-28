package messenger

import (
	"context"
	"slices"
	"strings"

	"leafen.org/leafen/internal/searchengine"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// calledPerson is someone a search may name — a person of the workspace, or a
// bot that writes in it — and what they are called, as a search compares it:
// the name they show and their full one, and each with its spaces left out.
type calledPerson struct {
	store.Person
	names, joined []string
}

// calledAs is a name as names are compared: folded as a search's words are,
// its runs of spaces one.
func calledAs(name string) string {
	return strings.Join(strings.Fields(searchengine.Fold(name)), " ")
}

// called are those the caller may name in a search, of whom they see: the
// people by their real names, the bots, then whoever came with what was brought
// over or is met in a shared channel — of each of the workspaces they meet
// people in (met), the one the call is in first.
func (p *people) called(ctx context.Context, me caller) ([]calledPerson, error) {
	if len(me.met()) > 1 {
		return p.calledIn(ctx, me)
	}
	read, err := p.namesOf(ctx, me)
	if err != nil {
		return nil, err
	}
	if read.called == nil {
		bots, err := me.data.Bots(ctx, me.workspace)
		if err != nil {
			return nil, err
		}
		brought, err := me.data.BroughtOver(ctx, me.workspace)
		if err != nil {
			return nil, err
		}
		read.called = []calledPerson{}
		listed := map[int64]bool{}
		for _, one := range slices.Concat(read.people, bots, brought) {
			if listed[one.PK] {
				continue
			}
			listed[one.PK] = true
			known := calledPerson{Person: one}
			for _, name := range []string{calledAs(one.Name()), calledAs(one.RealName)} {
				if name != "" && !slices.Contains(known.names, name) {
					known.names, known.joined = append(known.names, name), append(known.joined, strings.ReplaceAll(name, " ", ""))
				}
			}
			read.called = append(read.called, known)
		}
		p.mu.Lock()
		if p.names[me.workspace.ID].at.Equal(read.at) {
			p.names[me.workspace.ID] = read
		}
		p.mu.Unlock()
	}
	seen, err := sightOf(ctx, me)
	if err != nil || seen.guest == 0 {
		return read.called, err
	}
	everyone := make([]store.Person, 0, len(read.called))
	for _, one := range read.called {
		everyone = append(everyone, one.Person)
	}
	kept, err := seen.keep(ctx, everyone)
	if err != nil {
		return nil, err
	}
	shown := map[int64]bool{}
	for _, one := range kept {
		shown[one.PK] = true
	}
	return slices.DeleteFunc(slices.Clone(read.called), func(one calledPerson) bool { return !shown[one.PK] }), nil
}

// calledIn are those called in each workspace the caller meets people in.
func (p *people) calledIn(ctx context.Context, me caller) ([]calledPerson, error) {
	found, listed := []calledPerson{}, map[int64]bool{}
	for _, place := range me.metFirst() {
		everyone, err := p.called(ctx, me.metIn(place))
		if err != nil {
			return nil, err
		}
		for _, one := range everyone {
			if !listed[one.PK] {
				listed[one.PK] = true
				found = append(found, one)
			}
		}
	}
	return found, nil
}

// calledOn are those a message may call on whose names the caller sees, in any
// of the workspaces they are in — its people, then its user groups —, for a
// search to find what calls on them by.
func (p *people) calledOn(ctx context.Context, me caller) ([]store.Called, error) {
	everyone, err := p.called(ctx, me)
	if err != nil {
		return nil, err
	}
	found := []store.Called{}
	for _, one := range everyone {
		if len(one.names) > 0 {
			found = append(found, store.Called{ID: one.ID, Names: one.names})
		}
	}
	orgs := []string{}
	for _, place := range me.places() {
		if !slices.Contains(orgs, place.Org) {
			orgs = append(orgs, place.Org)
		}
	}
	for _, org := range orgs {
		groups, err := me.data.GroupsCalled(ctx, org)
		if err != nil {
			return nil, err
		}
		found = append(found, groups...)
	}
	return found, nil
}

// renamed drops the names read for the searches before: someone's changed.
func (p *people) renamed() {
	p.mu.Lock()
	clear(p.names)
	p.mu.Unlock()
}

// calledWhole are those a name is the whole of, written with its spaces or
// without: those it is letter for letter before those it is but for an accent.
func calledWhole(everyone []calledPerson, name string) []store.Person {
	whole, near := []store.Person{}, []store.Person{}
	wanted := calledAs(strings.TrimPrefix(name, "@"))
	if wanted == "" {
		return whole
	}
	for _, one := range everyone {
		if !slices.Contains(one.names, wanted) && !slices.Contains(one.joined, wanted) {
			continue
		}
		if written := strings.TrimPrefix(name, "@"); strings.EqualFold(one.Name(), written) || strings.EqualFold(one.RealName, written) {
			whole = append(whole, one.Person)
		} else {
			near = append(near, one.Person)
		}
	}
	return append(whole, near...)
}
