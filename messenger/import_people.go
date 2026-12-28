package messenger

import (
	"context"
	"errors"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Those brought over who have no account here, and who they turn out to be.

// importsPeople are those brought over who have no account here: what they
// wrote can be given to who they are, once they have come.
func (w *web) importsPeople(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.ownerOf(ctx, call)
	if err != nil {
		return nil, err
	}
	people, wrote, err := me.data.Unclaimed(ctx, me.workspace)
	if err != nil {
		return nil, err
	}
	here, err := me.data.People(ctx, me.workspace)
	if err != nil {
		return nil, err
	}
	alike, objects := store.AlikeAmong(whoMayBe(here)), []map[string]any{}
	for at, person := range people {
		// maybe are those here they may be, by their name or address.
		objects = append(objects, map[string]any{"id": person.ID, "name": person.Name(), "email": person.Profile.Email, "messages": wrote[at],
			"maybe": peopleIDs(alike.To(person.Profile.Email, person.RealName, person.DisplayName))})
	}
	return slackapi.Result{"people": objects}, nil
}

// whoMayBe are those of a workspace's people someone brought over may be:
// its members and guests, those invited too; no bot, and nobody who left.
func whoMayBe(here []store.Person) []store.Person {
	return slices.DeleteFunc(slices.Clone(here), func(one store.Person) bool { return one.Role == "" || one.Deactivated || one.Kind == "bot" })
}

func peopleIDs(people []store.Person) []string {
	ids := make([]string, 0, len(people))
	for _, person := range people {
		ids = append(ids, person.ID)
	}
	return ids
}

func (w *web) importsClaim(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.ownerOf(ctx, call)
	if err != nil {
		return nil, err
	}
	imported, err := me.data.PersonByID(ctx, me.workspace, arg(call, "imported"))
	if err != nil || imported.Kind != "imported" {
		return nil, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
	}
	person, err := me.data.PersonByID(ctx, me.workspace, arg(call, "user"))
	if err != nil || person.Role == "" {
		return nil, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
	}
	if err := w.claimInTurns(ctx, me.data, me.user.PK, store.User{PK: imported.PK, ID: imported.ID}, store.User{PK: person.PK, ID: person.ID}); err != nil {
		return nil, err
	}
	w.sendToWorkspace(ctx, me, workspaceChanged(workspaceChangedEventWire{}))
	return slackapi.Result{}, nil
}
