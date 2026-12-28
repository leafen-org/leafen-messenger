package messenger

import (
	"context"
	"maps"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/ids"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What a workspace doesn't show of its people's profiles — their email
// addresses, their phone numbers, the parts its administrators turned off —
// isn't told to whoever reads them as a person: on the screens, by a key of
// their own, or by an agent acting as them, which all ask the same methods.
// Someone in several workspaces is shown a person as the one the call names
// (team_id) shows them, where both are in it; a call that names none, and an
// event, is of no workspace — a direct message is of none —, and tells what
// every workspace both are in shows.
//
// One's own profile is told whole, and so are members to those who look after
// them, by methods of their own (admin.*). An app reads by what was granted
// it: whoever let it read addresses (addresses_told.go) said yes to that,
// whatever the profiles show, and the settings' screen says so.

// hidden are the parts of a profile a workspace doesn't show: "email",
// "phone", "pronouns", and those of the settings' profile_hidden.
type hidden map[string]bool

func (set settings) hides() hidden {
	off := hidden{}
	for _, part := range set.ProfileHidden {
		off[part] = true
	}
	for part, shown := range map[string]bool{"email": set.Emails != "none", "phone": set.Phones, "pronouns": set.Pronouns} {
		if !shown {
			off[part] = true
		}
	}
	return off
}

// and is what either of two doesn't show.
func (off hidden) and(other hidden) hidden {
	both := maps.Clone(off)
	maps.Copy(both, other)
	return both
}

// from is a person without what isn't shown of their profile.
func (off hidden) from(person store.Person) store.Person {
	said := &person.Profile
	for part, words := range map[string]*string{"email": &said.Email, "phone": &said.Phone, "pronouns": &said.Pronouns,
		"name_pronunciation": &said.NamePronunciation, "start_date": &said.StartDate} {
		if off[part] {
			*words = ""
		}
	}
	if off["name_recording"] {
		said.NameRecording = store.NameRecording{}
	}
	return person
}

// fieldsOut takes, of what a person's profile says in their organization's own
// fields, those turned off and those of a section that isn't shown.
func (off hidden) fieldsOut(ctx context.Context, me caller, values map[string]store.ProfileValue) error {
	fields, err := me.data.ProfileFields(ctx, me.workspace.Org)
	for _, one := range fields {
		if one.Hidden || off[one.Section] {
			delete(values, one.ID)
		}
	}
	return err
}

// hiddenFrom is what the caller isn't told of some people's profiles, for
// each of them by their number.
func hiddenFrom(ctx context.Context, me caller, call *slackapi.Call, people ...int64) (func(person int64) hidden, error) {
	if call.Token != nil || me.itself || me.bot != "" || me.remote != "" || me.outside || me.data == nil {
		return func(int64) hidden { return nil }, nil
	}
	places := me.met()
	off, alike, err := hiddenIn(ctx, me.data, places)
	if err != nil {
		return nil, err
	}
	var shared map[int64][]string
	if !alike {
		if shared, err = me.data.PlacesAmong(ctx, me.metIDs(), people); err != nil {
			return nil, err
		}
	}
	return func(person int64) hidden {
		switch in := shared[person]; {
		case person == me.user.PK:
			return nil
		case me.named && (alike || slices.Contains(in, me.workspace.ID)):
			return off[me.workspace.ID]
		default:
			return off.all(in)
		}
	}, nil
}

// placesHidden is what each of some workspaces doesn't show, by its ID.
type placesHidden map[string]hidden

// all is what any of some of the workspaces doesn't show; of none of them, any
// at all: whom one shares none with is shown as narrowly.
func (off placesHidden) all(places []string) hidden {
	any := hidden{}
	for id, one := range off {
		if len(places) == 0 || slices.Contains(places, id) {
			any = any.and(one)
		}
	}
	return any
}

// hiddenIn reads what some workspaces don't show, and whether that is the same
// in all of them.
func hiddenIn(ctx context.Context, data *store.Store, places []store.Workspace) (off placesHidden, alike bool, err error) {
	off, alike = placesHidden{}, true
	for _, place := range places {
		set, err := settingsOf(ctx, data, place.ID)
		if err != nil {
			return nil, false, err
		}
		off[place.ID] = set.hides()
		alike = alike && maps.Equal(off[place.ID], off[places[0].ID])
	}
	return off, alike, nil
}

// profilesLive has each of an event's accounts hear someone it carries with
// their profile (user_change and its like) as they are shown them. own is what
// some hear in its place already.
func profilesLive(ctx context.Context, data *store.Store, accounts []string, event realtime.Event, own map[string]realtime.Event) error {
	user, _ := event["user"].(map[string]any)
	id, _ := user["id"].(string)
	profile, _ := user["profile"].(map[string]any)
	if id == "" || !tellsOf(profile) {
		return nil
	}
	places, err := data.Workspaces(ctx)
	if err != nil {
		return err
	}
	off, alike, err := hiddenIn(ctx, data, places)
	if err != nil {
		return err
	}
	var shared map[string][]string
	if !alike {
		if shared, err = data.PlacesShared(ctx, id, accounts); err != nil {
			return err
		}
	}
	// One event for all who are shown them alike.
	said := map[string]realtime.Event{}
	for _, account := range accounts {
		theirs, other := own[account]
		if ids.OfAccount(account) == id || other && theirs == nil {
			continue
		}
		in := shared[account]
		if other {
			own[account] = unshown(theirs, off.all(in))
			continue
		}
		key := ""
		for _, place := range in {
			key += place + " "
		}
		if said[key] == nil {
			said[key] = unshown(event, off.all(in))
		}
		own[account] = said[key]
	}
	return nil
}

// profileParts are where a profile as it is told (userProfileWire) says each
// part that may not be shown.
var profileParts = []string{"email", "phone", "pronouns", "name_pronunciation", "name_recording", "start_date"}

// tellsOf says whether a profile says any of them.
func tellsOf(profile map[string]any) bool {
	return slices.ContainsFunc(profileParts, func(part string) bool { said := profile[part]; return said != nil && said != "" })
}

// unshown is an event of someone without what isn't shown of their profile.
func unshown(event realtime.Event, off hidden) realtime.Event {
	user, _ := event["user"].(map[string]any)
	profile, _ := user["profile"].(map[string]any)
	profile = maps.Clone(profile)
	for _, part := range profileParts {
		if !off[part] {
			continue
		}
		if _, words := profile[part].(string); words {
			profile[part] = ""
		} else {
			delete(profile, part)
		}
	}
	return as(event, map[string]any{"profile": profile})
}
