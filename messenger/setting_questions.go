package messenger

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What an agent asks before it changes a workspace's settings says each as the
// page it is set on does: what it is called there, what it would be and what it
// is now. The words are the page's own (setting_words.generated.go), by the
// names the audit log's records have for the settings (audited_settings.go), so
// one more setting without its words fails TestEverySettingAskedInWords rather
// than reaching a person as its inner name.

// inBoth are words in Korean and in English, English's form for one where they count.
type inBoth struct{ ko, en, one string }

func (words inBoth) in(ko bool) string {
	if ko {
		return words.ko
	}
	return words.en
}

func (words inBoth) count(ko bool, n int) string {
	said := words.in(ko)
	if !ko && n == 1 && words.one != "" {
		said = words.one
	}
	return strings.ReplaceAll(said, "{count}", strconv.Itoa(n))
}

// settingWord is how a setting is said: where it is set, its name there and what
// the page says of it (about) where the name alone doesn't say, and its values by
// their words (of), or as they are said (as), empty being none's.
type settingWord struct {
	page  string
	what  inBoth
	about inBoth
	of    map[string]inBoth
	as    string
	empty inBoth
}

// workspaceSettings is what an agent asks before it changes the settings.
func (asked *question) workspaceSettings() error {
	if _, err := asked.web.adminOf(asked.ctx, asked.call); err != nil {
		return err
	}
	was, err := settingsOf(asked.ctx, asked.me.data, asked.me.workspace.ID)
	if err != nil {
		return err
	}
	set, err := settingsOf(asked.ctx, asked.me.data, asked.me.workspace.ID)
	if err != nil {
		return err
	}
	given := map[string]any{}
	if _, err := structured(asked.call, "settings", &given); err != nil {
		return slackapi.Refuse("invalid_arguments")
	}
	if _, err := structured(asked.call, "settings", &set); err != nil {
		return slackapi.Refuse("invalid_arguments")
	}
	if err := set.settle(was); err != nil {
		return err
	}
	beside, err := rulesOf(asked.ctx, asked.me.data, asked.me.workspace.ID)
	if err != nil {
		return err
	}
	asked.to = quoted(asked.me.workspace.Name)
	return asked.asksSettings(given, prefsOf(beside, was), prefsOf(beside, set), &was, &set)
}

// workspaceRules is what an agent asks before it changes the rules.
func (asked *question) workspaceRules() error {
	if _, err := asked.web.adminOf(asked.ctx, asked.call); err != nil {
		return err
	}
	was, err := rulesOf(asked.ctx, asked.me.data, asked.me.workspace.ID)
	if err != nil {
		return err
	}
	set, given := was, map[string]any{}
	if _, err := structured(asked.call, "rules", &given); err != nil {
		return slackapi.Refuse("invalid_arguments")
	}
	if _, err := structured(asked.call, "rules", &set); err != nil {
		return slackapi.Refuse("invalid_arguments")
	}
	beside, err := settingsOf(asked.ctx, asked.me.data, asked.me.workspace.ID)
	if err != nil {
		return err
	}
	before := prefsOf(was, beside)
	// Set anew, how long messages are kept is every kind of conversation's again.
	if was.KeepMessages != set.KeepMessages {
		beside.Retention = nil
	}
	asked.to = quoted(asked.me.workspace.Name)
	if err := asked.asksSettings(given, before, prefsOf(set, beside), nil, nil); err != nil {
		return err
	}
	if set.Invites == "admins" && was.Invites != "admins" {
		return asked.linksEnding()
	}
	return nil
}

// asksSettings says what a change makes of a workspace's settings, by the names
// of their records: each that would be other than it is (was, now), whatever the
// request calls it, and of those it names (given) but leaves how many — or, where
// it changes none, what they are. The question is called by the page they are on.
// Who looks after the apps is one thing in two settings: it is said whole, of all
// there is.
func (asked *question) asksSettings(given map[string]any, was, now map[string]any, before, after *settings) error {
	named, managers := prefsGiven(given), false
	same, pages, kept := []meant.Line{}, []string{}, []string{}
	for _, name := range settingOrder {
		changes := !reflect.DeepEqual(was[name], now[name])
		if !changes && !slices.Contains(named, name) {
			continue
		}
		words := settingWords[name]
		value := func(all map[string]any, _ *settings) (settingRead, error) {
			return asked.settingValue(words, all[name])
		}
		if after != nil && (name == "app_managers" || name == "app_managers_chosen") {
			if managers {
				continue
			}
			managers, words = true, settingWords["app_managers"]
			value = func(_ map[string]any, set *settings) (settingRead, error) { return asked.appManagers(*set) }
		}
		would, err := value(now, after)
		if err != nil {
			return err
		}
		is, err := value(was, before)
		if err != nil {
			return err
		}
		what := meant.Own(strings.TrimRight(words.what.ko, ".…?:"), strings.TrimRight(words.what.en, ".…?:"), asked.language())
		changed := asked.changed(what, is, would)
		if len(changed) == 0 {
			same, kept = append(same, asked.leaves(what, would)), append(kept, words.page)
			continue
		}
		pages = append(pages, words.page)
		asked.tell(changed...)
		if about := words.about.in(asked.ko); about != "" {
			asked.add("%s", "%s", about)
		}
		if err := asked.settingDeletes(name, was[name], now[name]); err != nil {
			return err
		}
	}
	asked.leavesRest(same)
	// Where it changes nothing, by where those it names are.
	if len(pages) == 0 {
		pages = kept
	}
	if pages = slices.Compact(slices.Sorted(slices.Values(pages))); len(pages) == 1 {
		page := settingPages[pages[0]]
		asked.does(page.ko+" 바꾸기", "Change "+page.en)
	}
	return nil
}

func (asked *question) language() string { return map[bool]string{true: "ko", false: "en"}[asked.ko] }

// leaves says a setting a request names is as it is now.
func (asked *question) leaves(what meant.Line, value settingRead) meant.Line {
	return meant.Field(what, meant.Noted(meant.PlainWords(asked.whole(value)), meant.PlainWords(asked.say("지금과 같음", "as it is now"))))
}

// leavesRest says what a request names and leaves as it is: how many, beside
// what it changes, or each where it changes nothing.
func (asked *question) leavesRest(same []meant.Line) {
	switch {
	case len(asked.lines) == 0:
		asked.lines = append(asked.lines, same...)
	case len(same) > 0:
		asked.add("그대로 두는 설정: %d개", "Settings left as they are: %d", len(same))
	}
}

// settingDeletes says what a setting takes away for good once it is so.
func (asked *question) settingDeletes(name string, was, now any) error {
	days := settingDays(now)
	lines := len(asked.lines)
	switch name {
	case prefKinds["public"], prefKinds["private"], prefKinds["dms"]:
		if days > 0 {
			asked.addDays("%d일이 지난 메시지는 영구 삭제됩니다.", "Messages older than %s are deleted for good.", days)
		}
		if settingEdits(was) && !settingEdits(now) {
			asked.add("지금까지 보관한 삭제된 메시지는 영구 삭제됩니다.", "The deleted messages kept until now are deleted for good.")
		}
	case "files_keep_deleted":
		if was == true {
			asked.add("지금까지 보관한 삭제된 파일은 영구 삭제됩니다.", "The deleted files kept until now are deleted for good.")
		}
	case "canvas_keep_deleted":
		if was == true {
			asked.add("지금까지 보관한 삭제된 캔버스와 리스트는 영구 삭제됩니다.", "The deleted canvases and lists kept until now are deleted for good.")
		}
	case prefNames["keep_files"]:
		if days > 0 {
			asked.addDays("%d일이 지난 파일은 영구 삭제됩니다.", "Files older than %s are deleted for good.", days)
		}
	case prefNames["canvas_retention_days"]:
		if days > 0 {
			asked.addDays("고친 지 %d일이 지난 캔버스와 리스트는 영구 삭제됩니다.", "Canvases and lists unchanged for %s are deleted for good.", days)
		}
	case prefFlips["public_file_sharing"]:
		if now == true {
			asked.add("%s", "%s", settingSaid["rulePublicFilesOffHelp"].in(asked.ko))
		}
	}
	if len(asked.lines) == lines {
		return nil
	}
	asked.final = true
	// Three kinds of conversation keep their messages as long: it is said once.
	said := asked.lines[lines:]
	asked.lines = asked.lines[:lines:lines]
	for _, line := range said {
		if !slices.ContainsFunc(asked.lines, func(one meant.Line) bool { return reflect.DeepEqual(one, line) }) {
			asked.lines = append(asked.lines, line)
		}
	}
	return nil
}

// settingDays is for how many days something is kept, 0 for good.
func settingDays(value any) int {
	if kept, is := value.(map[string]any); is {
		value = kept["days"]
	}
	switch days := value.(type) {
	case float64:
		return int(days)
	case int:
		return days
	}
	return 0
}

// settingEdits says whether a kind of conversation keeps what its messages said
// before they were changed or deleted.
func settingEdits(value any) bool {
	kept, _ := value.(map[string]any)
	return kept["edits"] == true
}

// settingRead is a setting's value as its page says it: in words, in words whose
// value isn't told by them (raw), as someone's text, or as a list, of whom or what.
type settingRead struct {
	words, raw, none string
	text             *string
	list             *meant.Listed
}

// changed says what a setting is and would be, in as many lines as it takes;
// none where it stays as it is, which its value says and not how it reads.
func (asked *question) changed(what meant.Line, is, would settingRead) []meant.Line {
	switch {
	case is.list != nil && would.list != nil:
		return meant.ListChange(what, *is.list, *would.list, would.none, asked.language())
	case is.text != nil && would.text != nil:
		return meant.TextChange(what, *is.text, *would.text, would.none, asked.language())
	case is.words == would.words && is.raw == would.raw:
		return nil
	}
	named := meant.Apart(meant.One{ID: is.raw, Called: asked.whole(is)}, meant.One{ID: would.raw, Called: asked.whole(would)})
	return []meant.Line{meant.Change(what, meant.PlainWords(named[0]), meant.PlainWords(named[1]))}
}

// whole is a setting's value in a few words, the first of many.
func (asked *question) whole(value settingRead) string {
	switch {
	case value.list != nil:
		return strings.Trim(value.list.As+" — "+asked.settingMany(meant.Apart(value.list.Ones...), map[bool]string{true: value.none}[value.list.As == ""]), " —")
	case value.text != nil && strings.TrimSpace(*value.text) != "":
		return quoted(*value.text)
	case value.text != nil:
		return value.none
	}
	return value.words
}

// settingValue is a setting's value as its page says it.
func (asked *question) settingValue(words settingWord, value any) (settingRead, error) {
	said := func(word string) (settingRead, error) { return settingRead{words: settingSaid[word].in(asked.ko)}, nil }
	if words.of != nil {
		raw := fmt.Sprint(orNothing(value))
		if word, known := words.of[raw]; known {
			return settingRead{words: word.in(asked.ko)}, nil
		}
		return settingRead{words: short(raw, 80), raw: raw}, nil
	}
	none := words.empty.in(asked.ko)
	if none == "" {
		none = settingSaid["logNothing"].in(asked.ko)
	}
	counted := func(word string, n int) (settingRead, error) {
		return settingRead{words: settingSaid[word].count(asked.ko, n)}, nil
	}
	listed := func(ones []meant.One) (settingRead, error) {
		return settingRead{list: &meant.Listed{Ones: ones}, none: none}, nil
	}
	switch words.as {
	case "days":
		if days := settingDays(value); days > 0 {
			return counted("ruleDays", days)
		}
		return settingRead{words: none}, nil
	case "kept":
		if days := settingDays(value); days > 0 {
			return counted("ruleDays", days)
		}
		if kept, is := value.(map[string]any); is && kept["edits"] == true {
			return said("setRetentionEdits")
		}
		return said("setRetentionPlain")
	case "minutes":
		switch minutes := settingDays(value); {
		case minutes < 0:
			return said("ruleAnyTime")
		case minutes == 0:
			return said("ruleNever")
		case minutes%1440 == 0 && minutes > 1440:
			return counted("ruleDays", minutes/1440)
		case minutes%60 == 0:
			return counted("ruleHours", minutes/60)
		default:
			return counted("ruleMinutes", minutes)
		}
	case "theme":
		theme := settingTables["themes"][fmt.Sprint(orNothing(value))].in(asked.ko)
		if theme == "" {
			theme = settingTables["themes"]["gray"].in(asked.ko)
		}
		return settingRead{words: theme}, nil
	case "language":
		raw := fmt.Sprint(orNothing(value))
		tag, err := language.Parse(raw)
		if err != nil {
			return settingRead{words: none, raw: raw}, nil
		}
		return settingRead{words: display.Self.Name(tag), raw: raw}, nil
	case "channels", "things":
		ones, err := asked.settingNames(settingList(value), words.as == "channels")
		if err != nil {
			return settingRead{}, err
		}
		return listed(ones)
	case "parts":
		parts := []meant.One{}
		for _, part := range settingList(value) {
			parts = append(parts, meant.One{ID: part, Called: asked.settingPart(part)})
		}
		return listed(parts)
	case "partNames":
		parts, err := asked.settingPartNames(value)
		if err != nil {
			return settingRead{}, err
		}
		return listed(parts)
	case "words":
		text := fmt.Sprint(orNothing(value))
		return settingRead{text: &text, none: none}, nil
	}
	return listed(meant.Texts(settingList(value)))
}

func orNothing(value any) any {
	if value == nil {
		return ""
	}
	return value
}

// settingList is a setting's value as the list it is, one alone the only one in it.
func settingList(value any) []string {
	list := []string{}
	some, many := value.([]any)
	if !many {
		some = []any{orNothing(value)}
	}
	if strings, is := value.([]string); is {
		return strings
	}
	for _, one := range some {
		if text := fmt.Sprint(one); text != "" {
			list = append(list, text)
		}
	}
	return list
}

// settingMany are some things in a row, the first of many.
func (asked *question) settingMany(some []string, none string) string {
	const most = 5
	if len(some) == 0 {
		return none
	}
	if left := len(some) - most; left > 0 {
		some = append(slices.Clone(some[:most]), settingSaid["logMoreNames"].count(asked.ko, left))
	}
	return strings.Join(some, ", ")
}

func (asked *question) settingPart(part string) string {
	if word := settingTables["parts"][part].in(asked.ko); word != "" {
		return word
	}
	return short(part, 80)
}

// settingPartNames are what profiles' parts are called: each by its own name and
// the one it is given.
func (asked *question) settingPartNames(value any) ([]meant.One, error) {
	given := map[string]profileNamedWire{}
	raw, err := json.Marshal(value)
	if err == nil && value != nil {
		err = json.Unmarshal(raw, &given)
	}
	if err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	named := []meant.One{}
	for _, part := range slices.Sorted(maps.Keys(given)) {
		one := given[part]
		said := []string{}
		if one.Label != "" {
			said = append(said, quoted(one.Label))
		}
		if one.Hint != "" {
			said = append(said, asked.say("빈칸의 말 ‘%s’", "words in the empty field ‘%s’", one.Hint))
		}
		if one.IsSearchable != nil && !*one.IsSearchable {
			said = append(said, asked.say("검색에서 찾지 않음", "not found by search"))
		} else if one.IsSearchable != nil {
			said = append(said, asked.say("검색에서 찾음", "found by search"))
		}
		whole, err := json.Marshal(one)
		if err != nil {
			return nil, err
		}
		named = append(named, meant.One{ID: part + " " + string(whole), Called: asked.settingPart(part) + " → " + strings.Join(said, " · ")})
	}
	return named, nil
}

// settingNames are channels, people or user groups by their names: one another
// goes by the name of told apart from it too, and one its person can't see, or
// there isn't, by its ID.
func (asked *question) settingNames(ids []string, channels bool) ([]meant.One, error) {
	named := make([]meant.One, len(ids))
	groups := []store.Usergroup{}
	if !channels && len(ids) > 0 {
		var err error
		if groups, err = asked.me.data.Usergroups(asked.ctx, asked.me.workspace.Org, true); err != nil {
			return nil, err
		}
	}
	people, places := []store.Person{}, []int{}
	for at, id := range ids {
		named[at] = meant.One{ID: id}
		if channels {
			channel, err := asked.found(id)
			if err == nil && channel.Name != "" {
				named[at].Called = "#" + channel.Name
			} else if err != nil && !errors.Is(err, store.ErrNotFound) {
				return nil, err
			}
			continue
		}
		if group := slices.IndexFunc(groups, func(one store.Usergroup) bool { return one.ID == id }); group >= 0 {
			one := groups[group]
			named[at].Called = one.Name
			if slices.ContainsFunc(groups, func(other store.Usergroup) bool { return other.Name == one.Name && other.ID != id }) {
				named[at].Called += " (@" + one.Handle + ")"
			}
			continue
		}
		if appIDRule.MatchString(id) {
			app, err := pinnable(asked.ctx, asked.me, id)
			if refusal := (*slackapi.Error)(nil); err != nil && !errors.As(err, &refusal) {
				return nil, err
			}
			named[at].Called = app.Name
			continue
		}
		person, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, id)
		if err == nil {
			people, places = append(people, person), append(places, at)
		} else if !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
	}
	called, err := asked.called(80, people...)
	if err != nil {
		return nil, err
	}
	for at, one := range called {
		named[places[at]].Called = one
	}
	return named, nil
}

// prefsGiven are the settings a request names, by the names of their records.
func prefsGiven(given map[string]any) []string {
	names := []string{}
	for name := range given {
		switch name {
		case "keep_messages":
			names = append(names, prefKinds["public"], prefKinds["private"], prefKinds["dms"])
			continue
		case "retention":
			kinds, _ := given[name].(map[string]any)
			for kind := range kinds {
				names = append(names, prefKinds[kind])
			}
			continue
		case "deletes":
			names = append(names, "allow_message_deletion")
			continue
		}
		for _, table := range []map[string]string{prefFlips, prefAdmins, prefNames} {
			if other, known := table[name]; known {
				name = other
				break
			}
		}
		names = append(names, name)
	}
	return names
}
