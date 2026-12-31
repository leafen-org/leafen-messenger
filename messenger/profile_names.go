package messenger

import (
	"slices"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What a workspace's administrators call the parts every profile has (관리 ›
// 프로필 › 편집): a section by a name of their own, and the job title and how a
// name is said by a name, the words in their empty field and whether search
// finds people by them. A part they gave nothing is as the screens name it.

// profileNameable are the parts that may be given a name — of one that isn't
// any more, the one it was given stays —, and those of them that are fields.
var (
	profileNameable    = []string{"org", "about", "other", "title", "name_pronunciation"}
	profileNamedFields = []string{"title", "name_pronunciation"}
)

// settleProfileNames refuses names a part may not have, and keeps none of a
// part given nothing.
func (set *settings) settleProfileNames(was settings) error {
	if set.ProfileNames == nil {
		set.ProfileNames = map[string]profileNamedWire{}
	}
	for part, one := range set.ProfileNames {
		one.Label, one.Hint = strings.TrimSpace(one.Label), strings.TrimSpace(one.Hint)
		if !slices.Contains(profileNamedFields, part) {
			one.Hint, one.IsSearchable = "", nil
		}
		set.ProfileNames[part] = one
		if _, kept := was.ProfileNames[part]; !kept && !slices.Contains(profileNameable, part) ||
			utf8.RuneCountInString(one.Label) > 50 || utf8.RuneCountInString(one.Hint) > 150 {
			return slackapi.Refuse("invalid_arguments")
		}
		// People are found by their title: that is taken from no search any more.
		if part == "title" && was.searches(part) && !set.searches(part) {
			return slackapi.Refuse("invalid_arguments")
		}
		if one.Label == "" && one.Hint == "" && one.IsSearchable == nil {
			delete(set.ProfileNames, part)
		}
	}
	return nil
}

// searches says whether search finds people by a field everyone has: by both
// as it begins, and by how their name is said until it is taken from it. A
// title was taken from it once, where it is still said to be.
func (set settings) searches(field string) bool {
	if one := set.ProfileNames[field]; one.IsSearchable != nil {
		return *one.IsSearchable
	}
	return true
}

// foundBy is a person as search finds them: without a title that isn't
// searched, and with how their name is said where that is.
func (set settings) foundBy(person store.Person) (store.Person, string) {
	if !set.searches("title") {
		person.Profile.Title = ""
	}
	if !set.searches("name_pronunciation") || slices.Contains(set.ProfileHidden, "name_pronunciation") {
		return person, ""
	}
	return person, person.Profile.NamePronunciation
}
