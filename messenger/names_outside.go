package messenger

import (
	"context"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// namedOutside says what people of other organizations call someone here: by
// their real name, unless their workspace lets their work details out, the name
// they go by among them (profileOutside). It is what their servers are told
// with what someone does, and what they know them by until they ask further.
func (w *web) namedOutside(ctx context.Context, data *store.Store) func(store.Person) string {
	workspaces, err := data.Workspaces(ctx)
	let := map[string]bool{}
	for _, workspace := range workspaces {
		if set, err := settingsOf(ctx, data, workspace.ID); err == nil && set.ConnectProfile == "standard" {
			let[workspace.ID] = true
		}
	}
	return func(person store.Person) string {
		if person.Kind != "person" || person.RealName == "" || err == nil && len(let) == len(workspaces) {
			return person.Name()
		}
		if person.DisplayName != "" && len(let) > 0 {
			if workspace, ok := w.personWorkspace(ctx, data, person.ID); ok && let[workspace.ID] {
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
