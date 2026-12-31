package messenger

import (
	"context"
	"maps"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// shownOutside is what each workspace here lets other organizations see of its
// people: whether their work details (told), and what of those it doesn't show
// its own either (off). They know someone here as one, whichever channel they
// meet them in: as all the workspaces they are in let.
type shownOutside struct {
	data *store.Store
	told map[string]bool
	off  placesHidden
}

func outsideShown(ctx context.Context, data *store.Store) (shownOutside, error) {
	shown := shownOutside{data: data, told: map[string]bool{}, off: placesHidden{}}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return shown, err
	}
	for _, workspace := range workspaces {
		set, err := settingsOf(ctx, data, workspace.ID)
		if err != nil {
			return shown, err
		}
		shown.told[workspace.ID], shown.off[workspace.ID] = set.ConnectProfile == "standard", set.hides()
	}
	return shown, nil
}

// of says whether someone's work details are let out, and what of them isn't.
func (shown shownOutside) of(ctx context.Context, person int64) (told bool, off hidden, err error) {
	let := slices.Collect(maps.Values(shown.told))
	if !slices.Contains(let, true) {
		return false, nil, nil
	}
	in, err := shown.data.PlacesAmong(ctx, slices.Collect(maps.Keys(shown.told)), []int64{person})
	if err != nil || len(in[person]) == 0 {
		return false, nil, err
	}
	for _, place := range in[person] {
		if !shown.told[place] {
			return false, nil, nil
		}
	}
	return true, shown.off.all(in[person]), nil
}

// namedOutside says what people of other organizations call someone here: by
// their real name, unless their workspaces let their work details out, the name
// they go by among them (profileOutside). It is what their servers are told
// with what someone does, and what they know them by until they ask further.
func (w *web) namedOutside(ctx context.Context, data *store.Store) func(store.Person) string {
	shown, err := outsideShown(ctx, data)
	return func(person store.Person) string {
		if person.Kind != "person" || person.RealName == "" {
			return person.Name()
		}
		if person.DisplayName != "" && err == nil {
			if told, _, err := shown.of(ctx, person.PK); err == nil && told {
				return person.Name()
			}
		}
		return person.RealName
	}
}

// namesOutside are the names people of other organizations know some by, by their IDs.
func (w *web) namesOutside(ctx context.Context, data *store.Store, ids []string) (map[string]string, error) {
	return data.NamesOf(ctx, ids, w.namedOutside(ctx, data))
}

// callerName is what other organizations call the caller.
func (w *web) callerName(ctx context.Context, me caller) string {
	if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{me.user.PK}); err == nil {
		return w.namedOutside(ctx, me.data)(people[me.user.PK])
	}
	return me.account.Name
}
