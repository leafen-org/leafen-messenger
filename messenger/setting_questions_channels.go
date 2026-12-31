package messenger

import (
	"encoding/json"
	"slices"
	"strings"

	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What an agent asks before it changes a channel's own settings, or a rule of
// what isn't to be let out: in the words of the window each is set in, as the
// workspace's are (setting_questions.go).

func (asked *question) channelPrefs() error {
	me, channel, err := asked.web.manageable(asked.ctx, asked.call)
	if err != nil {
		return err
	}
	given := map[string]json.RawMessage{}
	if ok, err := structured(asked.call, "prefs", &given); err != nil || !ok {
		return slackapi.Refuse("invalid_arguments")
	}
	was, err := me.data.RulesOfChannel(asked.ctx, channel.PK)
	if err != nil {
		return err
	}
	set, err := channelRulesGiven(was, given)
	if err != nil {
		return err
	}
	if err := asked.anyChannels(); err != nil {
		return err
	}
	same := []meant.Line{}
	for _, name := range channelOrder {
		if _, asks := given[name]; !asks {
			continue
		}
		words := channelWords[name]
		what := meant.Own(words.what.ko, words.what.en, asked.language())
		would, err := asked.channelValue(words, name, set)
		if err != nil {
			return err
		}
		is, err := asked.channelValue(words, name, was)
		if err != nil {
			return err
		}
		switch name {
		// The window has one word for both; asked of one alone, it is that one.
		case "enable_at_here", "enable_at_channel":
			_, here := given["enable_at_here"]
			_, all := given["enable_at_channel"]
			if both := here && all && on(set.Here) == on(set.Channel) && on(was.Here) == on(was.Channel); !both {
				called := map[string]string{"enable_at_here": "@here", "enable_at_channel": "@channel, @everyone"}[name]
				what = meant.Own(called+" 멘션", called+" mentions", asked.language())
			} else if name == "enable_at_channel" {
				continue
			}
		}
		changed := asked.changed(what, is, would)
		if len(changed) == 0 {
			same = append(same, asked.leaves(what, would))
			continue
		}
		asked.tell(changed...)
		if name == "guest_access" && !on(set.Guests) {
			asked.add("%s", "%s", strings.ReplaceAll(settingSaid["guestAccessRestrictHelp"].in(asked.ko), "{channel}", asked.to))
		}
	}
	asked.leavesRest(same)
	return nil
}

// on says whether a channel's switch is on, as it is until it is turned off.
func on(one *store.Switch) bool { return one == nil || one.Enabled }

func (asked *question) channelValue(words settingWord, name string, rules store.ChannelRules) (settingRead, error) {
	switch name {
	case "who_can_post":
		return asked.whoMay(rules.Post)
	case "can_thread":
		return asked.whoMay(rules.Thread)
	}
	return asked.settingValue(words, on(*rules.Of(name)))
}

// whoMay is whom a channel's rule lets, those it names by their names.
func (asked *question) whoMay(who *store.Who) (settingRead, error) {
	said := func(word string) string { return settingSaid[word].in(asked.ko) }
	if who == nil {
		return settingRead{list: &meant.Listed{As: said("postEveryone")}}, nil
	}
	named, err := asked.settingNames(slices.Concat(who.User, who.Subteam), false)
	if err != nil {
		return settingRead{}, err
	}
	kind := ""
	switch {
	case slices.Contains(who.Type, "ra"):
		kind = said("postMembers")
	case len(who.Type) > 0 && len(named) > 0:
		kind = said("postSome")
	case len(who.Type) > 0:
		kind = said("postAdmins")
	}
	return settingRead{list: &meant.Listed{As: kind, Ones: named}, none: said("logNothing")}, nil
}

// dlpRuleSet says what a rule of what isn't to be let out would be, where it is
// other than it is now.
func (asked *question) dlpRuleSet(was store.DLPRule) error {
	set, kept := dlpConditionsWire{}, dlpConditionsWire{}
	if given, err := structured(asked.call, "conditions", &set); err != nil || !given {
		return slackapi.Refuse("invalid_arguments")
	}
	if err := json.Unmarshal([]byte(was.Conditions), &kept); err != nil {
		return err
	}
	kinds := func(some []string) (ones []meant.One) {
		for _, kind := range some {
			ones = append(ones, meant.One{ID: kind, Called: settingTables["dlpKinds"][kind].in(asked.ko)})
		}
		return ones
	}
	turned := func(on bool) string {
		return settingSaid[map[bool]string{true: "setListsOn", false: "setListsOff"}[on]].in(asked.ko)
	}
	action := func(one string) string { return settingTables["dlpActions"][one].in(asked.ko) }
	list := func(ones []meant.One) settingRead {
		return settingRead{list: &meant.Listed{Ones: ones}, none: settingSaid["logNothing"].in(asked.ko)}
	}
	text := func(some, none string) settingRead {
		some = strings.TrimSpace(some)
		return settingRead{text: &some, none: settingSaid[none].in(asked.ko)}
	}
	for _, one := range []struct {
		word       string
		now, would settingRead
	}{
		{"holdName", text(was.Name, "logNothing"), text(arg(asked.call, "name"), "logNothing")},
		{"dlpLooksFor", list(kinds(kept.Kinds)), list(kinds(set.Kinds))},
		{"dlpWords", list(meant.Texts(kept.Words)), list(meant.Texts(set.Words))},
		{"dlpPatterns", list(meant.Texts(kept.Patterns)), list(meant.Texts(set.Patterns))},
		{"dlpWhen", settingRead{words: action(was.Action)}, settingRead{words: action(arg(asked.call, "action"))}},
		{"dlpNotice", text(was.Notice, "dlpNoticeDefault"), text(arg(asked.call, "notice"), "dlpNoticeDefault")},
		{"dlpDirect", settingRead{words: turned(kept.Direct)}, settingRead{words: turned(set.Direct)}},
	} {
		if one.word == "dlpNotice" && arg(asked.call, "action") != "warn" {
			continue
		}
		what := meant.Own(strings.TrimRight(settingSaid[one.word].ko, ".…?:"), strings.TrimRight(settingSaid[one.word].en, ".…?:"), asked.language())
		asked.tell(asked.changed(what, one.now, one.would)...)
	}
	return nil
}
