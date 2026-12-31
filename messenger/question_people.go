package messenger

import (
	"cmp"
	"slices"
	"strings"

	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// called are what a question calls people: the name each goes by, cut to so
// many letters, and, where someone else its person sees goes by it too, what
// tells the two apart — the first that is theirs alone of what the screens
// say in their lists (peopleNames.ts): their name in full, their address
// where the workspace shows it, their title, and their ID. One with no name yet
// goes by their ID.
func (asked *question) called(most int, people ...store.Person) ([]string, error) {
	names, called := []string{}, make([]string, len(people))
	for at, person := range people {
		called[at] = short(cmp.Or(person.Name(), person.ID), most)
		if person.Kind != "bot" && person.Name() != "" {
			names = append(names, person.Name())
		}
	}
	alike, err := asked.me.data.GoingBy(asked.ctx, asked.me.workspace, names)
	if err != nil || len(alike) < 2 && len(people) == 1 {
		return called, err
	}
	if alike, err = keptFor(asked.ctx, asked.me, alike); err != nil {
		return nil, err
	}
	off, err := hiddenFrom(asked.ctx, asked.me, asked.call, numbersOf(append(slices.Clone(alike), people...))...)
	if err != nil {
		return nil, err
	}
	// Those of each name at hand: a file may name an organization's thousands.
	byName := map[string][]*store.Person{}
	for at := range alike {
		name := alike[at].Name()
		byName[name] = append(byName[name], &alike[at])
	}
	for at, person := range people {
		others, theirs := 0, map[string]bool{person.Name(): true}
		for _, one := range byName[person.Name()] {
			if one.PK == person.PK {
				continue
			}
			others++
			for _, word := range toldOf(off(one.PK).from(*one)) {
				theirs[word] = true
			}
		}
		if others == 0 || person.Kind == "bot" {
			continue
		}
		apart := person.ID
		for _, word := range toldOf(off(person.PK).from(person)) {
			if !theirs[word] {
				apart = short(word, 80)
				break
			}
		}
		called[at] += " (" + apart + ")"
	}
	return called, nil
}

// calledIn are called as the places of a line, for a list of them.
func (asked *question) calledIn(people ...store.Person) ([]meant.Value, error) {
	called, err := asked.called(40, people...)
	values := make([]meant.Value, 0, len(called))
	for _, one := range called {
		values = append(values, meant.Text(one, mostCalled))
	}
	return values, err
}

// mostCalled is how long a name with what tells it apart is at most.
const mostCalled = 170

// toward has a question be about people.
func (asked *question) toward(people ...store.Person) error {
	called, err := asked.called(80, people...)
	for at, one := range called {
		called[at] = "‘" + one + "’"
	}
	asked.to = every(called)
	return err
}

// toldOf are the words of someone, as they are shown, that may tell them from
// another of their name.
func toldOf(person store.Person) []string {
	words := []string{person.RealName, person.Profile.Email, person.Profile.Title}
	return slices.DeleteFunc(words, func(word string) bool { return strings.TrimSpace(word) == "" })
}
