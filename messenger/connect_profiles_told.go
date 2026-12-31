package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Where a workspace lets other organizations see its members' work details,
// their servers are told as those change (people.changed): someone who pauses
// their notifications is seen to at once, not when their profile is next
// opened there. As it lets out more, or no more, they are told of everyone of
// its they meet, and forget what they no longer see. An older server, which
// takes no word of it, asks as a profile is opened.

// mostProfilesTold is how many people one word is of.
const mostProfilesTold = 100

// dndPrefs are the preferences a person's Do Not Disturb is worked out from.
var dndPrefs = []string{"dnd_enabled", "dnd_days", "dnd_start_hour", "dnd_end_hour", "snooze_endtime", "dnd_resumed_until"}

// profileTold is someone's profile as other servers are told it.
type profileTold struct {
	User    string         `json:"user"`
	Profile map[string]any `json:"profile"`
}

// profileOutside is what other organizations see of someone here, as far as
// the workspaces they are in let.
func (w *web) profileOutside(ctx context.Context, data *store.Store, shown shownOutside, person store.Person) map[string]any {
	profile := map[string]any{"real_name": person.RealName, "photo": photoShownOutside(person.Profile)}
	prefs, err := data.Prefs(ctx, person.PK)
	if err != nil {
		return profile
	}
	profile[contactPref] = prefs[contactPref]
	told, off, err := shown.of(ctx, person.PK)
	if err != nil || !told {
		return profile
	}
	// No more than they show their own (profiles_shown.go).
	person = off.from(person)
	profile["display_name"], profile["title"], profile["pronouns"] = person.DisplayName, person.Profile.Title, person.Profile.Pronouns
	profile["name_pronunciation"], profile["tz"] = person.Profile.NamePronunciation, person.Profile.TZ
	if text, canonical, emoji, expires := statusNow(person.Profile, w.now()); text != "" || emoji != "" {
		profile["status_text"], profile["status_text_canonical"], profile["status_emoji"], profile["status_expiration"] = text, canonical, emoji, expires
	}
	paused := map[string]string{}
	for _, name := range dndPrefs {
		paused[name] = prefs[name]
	}
	if paused["dnd_enabled"] != "false" {
		paused["dnd_enabled"] = "true"
	}
	profile["dnd"] = paused
	return profile
}

// profileSeenOutside is the caller's own profile as another organization's server is
// told it (takeProfile), for them to see what they are seen by there: nothing
// else says what is let out of it. The messenger's own, for its screens.
func (w *web) profileSeenOutside(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	workspace, ok := w.personWorkspace(ctx, me.data, me.user.ID)
	if !ok {
		return nil, slackapi.Refuse("user_not_found")
	}
	person, err := me.data.PersonByID(ctx, workspace, me.user.ID)
	if err != nil {
		return nil, err
	}
	shown, err := outsideShown(ctx, me.data)
	if err != nil {
		return nil, err
	}
	told, err := json.Marshal(w.profileOutside(ctx, me.data, shown, person))
	if err != nil {
		return nil, err
	}
	seen := profileOutsideWire{}
	if err := json.Unmarshal(told, &seen); err != nil {
		return nil, err
	}
	return slackapi.Answer(userProfileOutsideAnswer{Profile: seen}), nil
}

// profileMoved tells the servers of those someone here works with what of
// their profile or Do Not Disturb changed, where their workspaces let them
// see it.
func (w *web) profileMoved(ctx context.Context, data *store.Store, user store.User) {
	if w.federation == nil {
		return
	}
	servers, err := data.MetServers(ctx, user.PK)
	if err != nil || len(servers) == 0 {
		return
	}
	workspace, ok := w.personWorkspace(ctx, data, user.ID)
	if !ok {
		return
	}
	shown, err := outsideShown(ctx, data)
	if err != nil {
		return
	}
	if told, _, err := shown.of(ctx, user.PK); err != nil || !told {
		return
	}
	person, err := data.PersonByID(ctx, workspace, user.ID)
	if err != nil {
		return
	}
	told := profileTold{User: user.ID, Profile: w.profileOutside(ctx, data, shown, person)}
	for _, server := range servers {
		w.tellProfiles(ctx, data, server, []profileTold{told})
	}
}

// profilesLetOut tells the servers a workspace's people meet others of what
// they see of them now, as it lets out more of their profiles or no more.
func (w *web) profilesLetOut(ctx context.Context, me caller) {
	if w.federation == nil {
		return
	}
	people, err := me.data.MetOutside(ctx, me.workspace.Org)
	if err != nil {
		return
	}
	shown, err := outsideShown(ctx, me.data)
	if err != nil {
		return
	}
	told := map[string][]profileTold{}
	for _, one := range people {
		person, err := me.data.PersonByID(ctx, me.workspace, one.ID)
		if err != nil || !person.Here() || person.Deactivated {
			continue
		}
		servers, err := me.data.MetServers(ctx, one.PK)
		if err != nil || len(servers) == 0 {
			continue
		}
		seen := profileTold{User: one.ID, Profile: w.profileOutside(ctx, me.data, shown, person)}
		for _, server := range servers {
			told[server] = append(told[server], seen)
		}
	}
	for server, them := range told {
		w.tellProfiles(ctx, me.data, server, them)
	}
}

func (w *web) tellProfiles(ctx context.Context, data *store.Store, server string, people []profileTold) {
	if known, err := data.RemoteServerByID(ctx, server); err != nil || !known.Connected() {
		return
	}
	for some := range slices.Chunk(people, mostProfilesTold) {
		w.outbox.put(serverTarget+server, map[string]any{"op": "people.changed", "people": some})
	}
	w.federation.send(server)
}

// takeProfiles is a connected server's word of how some of its own people
// are now, as it lets other organizations see them.
func (w *web) takeProfiles(ctx context.Context, data *store.Store, from string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var told struct {
		People []profileTold `json:"people"`
	}
	if err := json.Unmarshal(body, &told); err != nil || len(told.People) > mostProfilesTold {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	if known, err := data.RemoteServerByID(ctx, server); err != nil || !known.Connected() {
		return nil, slackapi.Refuse("not_connected")
	}
	own, err := data.OwnIDs(ctx, server)
	if err != nil {
		return nil, err
	}
	here := make(map[string]string, len(own))
	for id, theirs := range own {
		here[theirs] = id
	}
	for _, one := range told.People {
		id, met := here[one.User]
		if !met || one.Profile == nil {
			continue
		}
		// Told now, they needn't be asked about soon.
		if err := w.keepTold(ctx, data, server, from, id, one.Profile, (*profilesAsked).due); err != nil {
			return nil, err
		}
	}
	return map[string]any{}, nil
}

// keepTold is keepProfile in each organization here that knows someone of
// another server (id, here), having counted them asked about or not.
func (w *web) keepTold(ctx context.Context, data *store.Store, server, address, id string, profile map[string]any, count func(*profilesAsked, int64) bool) error {
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return err
	}
	done := map[string]bool{}
	for _, workspace := range workspaces {
		if done[workspace.Org] {
			continue
		}
		done[workspace.Org] = true
		person, err := data.PersonByID(ctx, workspace, id)
		if err != nil {
			return err
		}
		known, err := data.KnownIn(ctx, person.PK)
		if err != nil {
			return err
		} else if !slices.Contains(known, workspace.Org) {
			continue
		}
		_ = count(&w.profiles, person.PK)
		if err := w.keepProfile(ctx, caller{data: data, workspace: workspace, remote: server}, person, address, profile); err != nil {
			return err
		}
	}
	return nil
}

// forgetProfiles lets go of what a server's people let out beyond their name
// and photo, once its organization is disconnected: how they are now is told
// here no more. One connected again is asked of them anew.
func (w *web) forgetProfiles(ctx context.Context, data *store.Store, server string) {
	if known, err := data.RemoteServerByID(ctx, server); err != nil || !known.Ended {
		return
	}
	own, err := data.OwnIDs(ctx, server)
	if err != nil {
		return
	}
	for id := range own {
		_ = w.keepTold(ctx, data, server, "", id, map[string]any{contactPref: "nobody"}, (*profilesAsked).again)
	}
}

// keepProfile keeps what another server lets out of one of its people, all of
// it — what it doesn't say is known no longer —, and has the screens here hear
// what changed.
func (w *web) keepProfile(ctx context.Context, me caller, person store.Person, address string, profile map[string]any) error {
	text := func(key string) *string {
		value := []rune(mcpArg(profile, key))
		value = value[:min(len(value), profileLimits[key])]
		said := string(value)
		return &said
	}
	edit := store.ProfileEdit{RealName: text("real_name"), DisplayName: text("display_name"), Title: text("title"), Pronouns: text("pronouns"),
		NamePronunciation: text("name_pronunciation"), StatusText: text("status_text"), StatusEmoji: text("status_emoji")}
	if *edit.RealName == "" {
		edit.RealName = nil
	}
	if !emojiName.MatchString(*edit.StatusEmoji) {
		*edit.StatusEmoji = ""
	}
	canonical, expires := canonicalStatus(mcpArg(profile, "status_text_canonical")), int64(0)
	if raw, ok := profile["status_expiration"].(float64); ok {
		expires = int64(raw)
	}
	edit.StatusCanonical, edit.StatusExpires = &canonical, &expires
	kept := pausedAsTold(profile["dnd"])
	kept["tz"] = mcpArg(profile, "tz")
	if !prefRules["tz"](kept["tz"]) {
		kept["tz"] = ""
	}
	// Whether people of other organizations may share their contact: a word
	// not known is taken as the narrowest.
	if kept[contactPref] = mcpArg(profile, contactPref); !prefRules[contactPref](kept[contactPref]) {
		kept[contactPref] = "nobody"
	}
	before, err := me.data.Prefs(ctx, person.PK)
	if err != nil {
		return err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.EditProfile(person.PK, me.workspace.Org, edit, w.now()); err != nil {
			return err
		}
		for name, value := range kept {
			if before[name] == value {
				continue
			}
			if err := writer.SetPref(person.PK, name, value); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if now, err := me.data.PersonByID(ctx, me.workspace, person.ID); err == nil && now != person {
		_, _ = w.personChanged(ctx, me, person.PK)
	}
	if slices.ContainsFunc(append([]string{"tz"}, dndPrefs...), func(name string) bool { return before[name] != kept[name] }) {
		status := dndStatus(w.dndShown(person, kept), false)
		w.sendPersonToOrg(ctx, me, person.PK, realtime.Event(slackapi.Fields(dndUpdatedEventWire{Type: dndUpdatedUserEvent, User: person.ID, DNDStatus: status})))
	}
	w.keepTheirPhoto(ctx, me, person, address, profile["photo"])
	return nil
}

// pausedAsTold reads another server's word of one of its people's Do Not
// Disturb: nothing of it where it says none.
func pausedAsTold(told any) map[string]string {
	kept := map[string]string{}
	said, _ := told.(map[string]any)
	for _, name := range dndPrefs {
		value := mcpArg(said, name)
		if rule, ruled := prefRules[name]; ruled {
			if !rule(value) {
				value = ""
			}
		} else if until, err := strconv.ParseInt(value, 10, 64); err != nil || until < 0 || until > pausedForGood {
			value = ""
		}
		kept[name] = value
	}
	if said != nil && kept["dnd_enabled"] != "false" {
		kept["dnd_enabled"] = "true"
	}
	return kept
}
