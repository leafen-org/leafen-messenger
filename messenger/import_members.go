package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/slackexport"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// broughtThere are the members an export says a conversation has, as they are
// here: people of the workspace, names alone, and — of a direct message alone
// — whoever has left; by their numbers, who each is in the export.
type broughtThere struct {
	store.BroughtMembers
	left   []store.User
	source map[int64]string
}

func broughtMembers(ctx context.Context, data *store.Store, one store.Import, workspace store.Workspace, from slackexport.Conversation, carry *carrier) (broughtThere, error) {
	there := broughtThere{BroughtMembers: store.BroughtMembers{Workspace: workspace.ID, Job: one.ID, By: one.CreatedBy, At: time.Unix(from.Created, 0)}, source: map[int64]string{}}
	channel := from.Kind == "public" || from.Kind == "private"
	for _, id := range from.Members {
		user, ok := carry.users[id]
		if !ok {
			continue
		}
		there.source[user.PK] = id
		people, err := data.PeopleByPK(ctx, workspace, []int64{user.PK})
		if err != nil {
			return there, err
		}
		switch person := people[user.PK]; {
		case person.Deactivated:
			// Matched before they left, or though they have: no channel lets
			// them in, and what comes doesn't stop at them.
			there.left = append(there.left, user)
		case person.Role == "single_channel_guest" && channel:
			// In one channel: the first of the export, where they are in none.
			elsewhere, err := data.InOtherChannel(ctx, user.PK, workspace.ID, 0)
			if err != nil {
				return there, err
			}
			if !elsewhere {
				there.Here = append(there.Here, user)
			}
		case person.Role != "":
			there.Here = append(there.Here, user)
		case person.Kind == "imported":
			there.Names = append(there.Names, user)
		default:
			there.left = append(there.left, user)
		}
	}
	return there, nil
}

// earlierImport is an import of the same workspace's export that came before,
// or this one as it stood when it was stopped.
type earlierImport struct {
	id       string
	people   map[string]int
	channels map[string]importChannel
	as       []importPerson
}

func earlierImports(ctx context.Context, data *store.Store, one store.Import) ([]earlierImport, error) {
	imports, err := data.Imports(ctx, one.Org)
	list := []earlierImport{}
	for _, before := range imports {
		plan := importPlan{}
		if before.SourceTeam != one.SourceTeam || json.Unmarshal([]byte(before.Progress), &plan) != nil || plan.Removed != 0 {
			continue
		}
		earlier := earlierImport{id: before.ID, people: listedAt(plan), channels: map[string]importChannel{}, as: plan.People}
		for _, channel := range plan.Channels {
			earlier.channels[channel.ID] = channel
		}
		list = append(list, earlier)
	}
	return list, err
}

// had says whether an import had someone of the export in a channel here
// already: one it did who isn't in it now left it here, or was taken out. One
// from before imports kept whom they had (Listed) had those of the people
// here in the channels it made itself.
func (earlier earlierImport) had(person, channel, into, madeBy string) bool {
	at, ok := earlier.people[person]
	went, came := earlier.channels[channel]
	if !ok || !came || went.Into != into {
		return false
	}
	if went.Listed != nil {
		return at/8 < len(went.Listed) && went.Listed[at/8]&(1<<(at%8)) != 0
	}
	return madeBy == earlier.id && earlier.as[at].As != ""
}

// listedAt is where each of an export's people is in its plan.
func listedAt(plan importPlan) map[string]int {
	people := map[string]int{}
	for at, person := range plan.People {
		people[person.ID] = at
	}
	return people
}

// but are the members an earlier import didn't have already.
func (there broughtThere) but(had func(source string) bool) store.BroughtMembers {
	fresh := there.BroughtMembers
	gone := func(user store.User) bool { return had(there.source[user.PK]) }
	fresh.Here, fresh.Names = slices.DeleteFunc(slices.Clone(fresh.Here), gone), slices.DeleteFunc(slices.Clone(fresh.Names), gone)
	return fresh
}

// listed has a channel of the plan keep who the export says is in it.
func (channel *importChannel) listed(members []string, people map[string]int) {
	channel.Listed = make([]byte, (len(people)+7)/8)
	for _, id := range members {
		if at, ok := people[id]; ok {
			channel.Listed[at/8] |= 1 << (at % 8)
		}
	}
}

// members are who a conversation made of the export has: a channel anyone
// reads counts those here alone, and no channel has who has left.
func (there broughtThere) members(kind string) []int64 {
	members := []int64{}
	add := func(users []store.User) {
		for _, user := range users {
			members = append(members, user.PK)
		}
	}
	add(there.Here)
	if kind != "public" {
		add(there.Names)
	}
	if kind == "im" || kind == "mpim" {
		add(there.left)
	}
	return members
}
