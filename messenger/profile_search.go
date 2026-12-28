package messenger

import (
	"context"
	"maps"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Fields an organization's administrators show in search (관리 › 프로필 ›
// 편집 › 검색에 표시) find people by what their profiles say there, as their
// names do: the people the screens list carry those values (users.list's
// profile.fields), so the directory, the suggestions as a mention is written
// and the quick search find them, and an agent's search of people (users.list's
// query) asks them too. A field turned off, or of a section turned off
// (settings' profile_hidden), finds no one.

// searchedFields are, for each person of the caller's organization, what
// their profile says in the fields shown in search, by field; none where
// they couldn't be read, the people listed as ever.
func (w *web) searchedFields(ctx context.Context, me caller, call *slackapi.Call) map[int64]map[string]store.ProfileValue {
	values, err := me.data.SearchableValues(ctx, me.workspace.Org)
	if err != nil || len(values) == 0 {
		return nil
	}
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil
	}
	hides, err := hiddenFrom(ctx, me, call, slices.Collect(maps.Keys(values))...)
	if err != nil {
		return nil
	}
	fields := map[int64]map[string]store.ProfileValue{}
	for user, said := range values {
		off := hides(user)
		if off == nil {
			off = set.hides()
		}
		for _, one := range said {
			if off[one.Section] {
				continue
			}
			if fields[user] == nil {
				fields[user] = map[string]store.ProfileValue{}
			}
			fields[user][one.Field] = one.ProfileValue
		}
	}
	return fields
}

// searchedWords are what a person's fields shown in search say.
func searchedWords(fields map[string]store.ProfileValue) []string {
	words := []string{}
	for _, one := range fields {
		words = append(words, one.Value, one.Alt)
	}
	return words
}

// withSearched has a person as the screens list them carry what their
// fields shown in search say ({} for nothing), as a profile's fields are.
func withSearched(member userWire, said map[string]store.ProfileValue) userWire {
	member.Profile.Fields = profileFieldsSaid(said)
	return member
}
