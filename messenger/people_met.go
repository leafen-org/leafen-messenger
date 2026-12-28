package messenger

import (
	"context"
	"maps"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Whom a caller meets, in several workspaces as they and the caller may be:
// someone is there for them as long as one workspace is still both of theirs,
// whichever others either left. What a person is shown, written to or found as
// asks here (person, people, and an event of someone by metLive); what is one
// workspace's own — a role in it, its member list, its groups — asks that
// workspace (store.PersonByID).

// met are the workspaces a caller meets people in: theirs, or those an app's
// token over the whole organization reaches.
func (me caller) met() []store.Workspace {
	if len(me.reached) > 0 {
		return me.reached
	}
	return me.places()
}

// metIn is the caller in one of those alone, for what is read of one
// workspace at a time.
func (me caller) metIn(place store.Workspace) caller {
	me.workspace, me.workspaces = place, []store.Workspace{place}
	if len(me.reached) > 0 {
		me.reached = me.workspaces
	}
	return me
}

// metFirst are those workspaces, the one the call is in first.
func (me caller) metFirst() []store.Workspace {
	first, rest := []store.Workspace{}, []store.Workspace{}
	for _, place := range me.met() {
		if place.ID == me.workspace.ID {
			first = append(first, place)
		} else {
			rest = append(rest, place)
		}
	}
	return append(first, rest...)
}

// metIDs are the IDs of those workspaces.
func (me caller) metIDs() []string {
	ids := []string{}
	for _, place := range me.met() {
		ids = append(ids, place.ID)
	}
	return ids
}

// person is someone by their ID as the caller has them.
func (me caller) person(ctx context.Context, id string) (store.Person, error) {
	return me.data.PersonMet(ctx, me.workspace, me.metIDs(), id)
}

// people are those of some numbers as the caller has them.
func (me caller) people(ctx context.Context, pks []int64) (map[int64]store.Person, error) {
	return me.data.PeopleMet(ctx, me.workspace, me.metIDs(), pks)
}

// onceEach are people of several workspaces, each once: as the first of them
// that has them still, else the first.
func onceEach(people []store.Person) []store.Person {
	at, once := make(map[int64]int, len(people)), make([]store.Person, 0, len(people))
	for _, person := range people {
		if was, met := at[person.PK]; !met {
			at[person.PK] = len(once)
			once = append(once, person)
		} else if once[was].Deactivated {
			once[was] = person
		}
	}
	return once
}

// apart says whether a person calling shares nothing with someone any more —
// the one workspace they both were in left by either of them, and no channel
// the whole organization has both in —: what was said between them is read.
func apart(ctx context.Context, me caller, person store.Person) (bool, error) {
	if person.Role != "" || person.Kind != "person" || person.Invited || person.PK == me.user.PK ||
		me.app != "" || me.bot != "" || me.itself || me.remote != "" || me.outside {
		return false, nil
	}
	mates, err := me.data.ChannelMates(ctx, me.user.PK, []int64{person.PK})
	return err == nil && !mates[person.PK], err
}

// standing are the fields of a person as events and answers carry them
// (userRecord) that a workspace has its own of.
var standing = []string{"deleted", "is_admin", "is_owner", "is_primary_owner", "is_restricted", "is_ultra_restricted"}

// metLive has each of an event's accounts hear someone it carries whole — their
// profile, status, role or huddle changed, or they left — as they have them:
// gone for whoever shares no workspace with them any more, and not for one
// who shares another. own is what some hear in its place already.
func metLive(ctx context.Context, data *store.Store, accounts []string, event realtime.Event, own map[string]realtime.Event) error {
	user, _ := event["user"].(map[string]any)
	id, _ := user["id"].(string)
	if _, whole := user["deleted"]; !whole || id == "" {
		return nil
	}
	if some, err := data.LeftSome(ctx, id); err != nil || !some {
		return err
	}
	met, err := data.MetBy(ctx, id, accounts)
	if err != nil {
		return err
	}
	// One of each, however many hear it.
	had := map[string]map[string]any{}
	said := map[string]realtime.Event{}
	for _, account := range accounts {
		place, known := met[account]
		theirs, other := own[account]
		if !known || other && theirs == nil {
			continue
		}
		if had[place.ID] == nil {
			person, err := data.PersonByID(ctx, place, id)
			if err != nil {
				return err
			}
			record := slackapi.Fields(userRecord(place, person))
			had[place.ID] = map[string]any{}
			for _, field := range standing {
				had[place.ID][field] = record[field]
			}
		}
		if other {
			own[account] = as(theirs, had[place.ID])
			continue
		}
		if said[place.ID] == nil {
			said[place.ID] = as(event, had[place.ID])
		}
		own[account] = said[place.ID]
	}
	return nil
}

// as is an event of someone with what a workspace has of them.
func as(event realtime.Event, has map[string]any) realtime.Event {
	user, _ := event["user"].(map[string]any)
	user, event = maps.Clone(user), maps.Clone(event)
	maps.Copy(user, has)
	event["user"] = user
	return event
}
