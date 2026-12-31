package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Who may post, answer in threads, call everyone, begin a huddle and change
// the tabs in a channel, whether guests come into it, and what its members do
// there themselves.

// whoKinds are the kinds of people a rule may name.
var whoKinds = []string{"admin", "org_admin", "ra", "everyone"}

// readWho reads who a rule lets: the Web API's object, or its words
// ("type:admin,user:U1234,subteam:S1234"); nothing said lets anyone.
func readWho(raw json.RawMessage) (*store.Who, error) {
	who, words := store.Who{}, ""
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	if json.Unmarshal(raw, &words) == nil {
		for _, part := range strings.Split(words, ",") {
			kind, id, _ := strings.Cut(strings.TrimSpace(part), ":")
			switch kind {
			case "type":
				who.Type = append(who.Type, id)
			case "user":
				who.User = append(who.User, id)
			case "subteam":
				who.Subteam = append(who.Subteam, id)
			case "":
			default:
				return nil, slackapi.Refuse("invalid_arguments")
			}
		}
	} else if json.Unmarshal(raw, &who) != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if slices.ContainsFunc(who.Type, func(kind string) bool { return !slices.Contains(whoKinds, kind) }) || len(who.User)+len(who.Subteam) > 500 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if len(who.Type)+len(who.User)+len(who.Subteam) == 0 || slices.Contains(who.Type, "everyone") {
		return nil, nil
	}
	return &who, nil
}

// among says whether a channel's rule lets someone, by their role where it is.
func (w *web) among(ctx context.Context, me caller, channel store.Channel, who *store.Who) (bool, error) {
	if who == nil || slices.Contains(who.User, me.user.ID) {
		return true, nil
	}
	_, role, err := asIn(ctx, me, channel)
	if err != nil {
		return false, err
	}
	switch {
	case isAdmin(role) && (slices.Contains(who.Type, "admin") || slices.Contains(who.Type, "org_admin")):
		return true, nil
	case slices.Contains(who.Type, "ra") && (isAdmin(role) || role == "member"), slices.Contains(who.Type, "everyone"):
		return true, nil
	}
	if len(who.Subteam) == 0 {
		return false, nil
	}
	return me.data.InAnyUsergroup(ctx, me.workspace.Org, me.user.PK, who.Subteam)
}

// mayPost refuses a message a channel's rules keep its writer from: in the
// channel itself, or in a thread (calling everyone there is mayCall's).
// What the messenger itself says goes everywhere; a workflow's goes where its
// bot may (workflowMayPost).
func (w *web) mayPost(ctx context.Context, me caller, channel store.Channel, thread, broadcast bool) error {
	if me.unjudged() {
		return nil
	}
	if me.step.PK != 0 {
		return w.workflowMayPost(ctx, me, channel, thread, broadcast)
	}
	if channel.Kind != "public" && channel.Kind != "private" {
		if err := w.readAlone(ctx, me, channel); err != nil {
			return err
		}
		return w.unpartedIn(ctx, me, channel, "")
	}
	rules, err := me.data.RulesOfChannel(ctx, channel.PK)
	if err != nil {
		return err
	}
	if !thread || broadcast {
		if may, err := w.among(ctx, me, channel, rules.Post); err != nil {
			return err
		} else if !may {
			if threads, err := w.among(ctx, me, channel, rules.Thread); err == nil && threads {
				return slackapi.Refuse("restricted_action_thread_only_channel")
			}
			return slackapi.Refuse("restricted_action_read_only_channel")
		}
	}
	if thread {
		// One who may post may answer too, unless threads have a rule of
		// their own.
		rule := rules.Thread
		if may, err := w.among(ctx, me, channel, rule); err != nil {
			return err
		} else if !may {
			return slackapi.Refuse("restricted_action_non_threadable_channel")
		}
	}
	return nil
}

// readAlone refuses what would be written in a direct message with someone
// whose account is out of use, or who shares no workspace with the caller any
// more: it stays to be read, and is nowhere to write — answered as their ID is
// where a message names it for its place.
func (w *web) readAlone(ctx context.Context, me caller, channel store.Channel) error {
	if channel.Kind != "im" || len(channel.Others) == 0 {
		return nil
	}
	people, err := me.people(ctx, channel.Others)
	if err != nil {
		return err
	}
	for _, person := range people {
		if gone, err := apart(ctx, me, person); err != nil {
			return err
		} else if gone || outOfUse(person) {
			return slackapi.Refuse("channel_not_found")
		}
	}
	return nil
}

// channelCalls refuses @here, @channel and @everyone in what is said in a
// channel whose rules don't allow them.
func (w *web) channelCalls(ctx context.Context, me caller, channel store.Channel, text string) error {
	if me.unjudged() || channel.Kind != "public" && channel.Kind != "private" || !callsEveryone.MatchString(text) {
		return nil
	}
	rules, err := me.data.RulesOfChannel(ctx, channel.PK)
	if err != nil {
		return err
	}
	for word, on := range map[string]*store.Switch{"<!here": rules.Here, "<!channel": rules.Channel, "<!everyone": rules.Channel} {
		if on != nil && !on.Enabled && strings.Contains(text, word) {
			return slackapi.Refuse("restricted_action")
		}
	}
	return nil
}

// addsPeople is the rule of who adds people of the organization to a channel:
// one of a private channel in several of its workspaces alone. Everyone finds a
// public one by themselves, and in a private one of a single workspace whoever
// is in it adds who else is. Its guests have a rule of theirs.
const addsPeople, guestsAddPeople = "can_add_people", "guests_can_add_people"

// memberActs are what a channel's members do themselves, by the names of their
// rules: archiving it, inviting people of other organizations, adding and
// taking off its workflows, saying what it is for and about, and adding people
// of the organization.
var memberActs = []string{"can_archive", "can_invite_external", "can_manage_workflows", "can_set_purpose", "can_set_topic", addsPeople}

// accountActs are those of them that are a row of the account types' table too.
var accountActs = map[string]string{"can_archive": "archive_channel", "can_manage_workflows": "manage_channel_workflows"}

// changesTabs is the rule of who adds, moves, names and takes off a channel's tabs.
const changesTabs = "can_change_tabs"

// topsHere says whether someone may have something stand at a channel's top —
// a tab, or a link or a file in one's folder —: who may post there, as all of
// it sees what stands there. A workflow's step may where whoever published it
// may, or the workflow itself.
func (w *web) topsHere(ctx context.Context, me caller, channel store.Channel) (bool, error) {
	if channel.Kind != "public" && channel.Kind != "private" {
		return true, nil
	}
	if me.step.PK != 0 {
		publisher := me
		publisher.itself, publisher.step = false, store.User{}
		if may, err := w.topsHere(ctx, publisher, channel); err != nil || may {
			return may, err
		}
	}
	kept, err := refusedOnly(w.mayPost(ctx, me, channel, false, false))
	return err == nil && !kept, err
}

// mayAct says whether someone does one of the things a channel's rules may
// leave to those who manage it — changing its tabs, theirs alone who post there
// too, and memberActs — : anyone in it, or who manages it alone where its rule
// says so. Every method doing one asks here, and the screens, to offer it.
func (w *web) mayAct(ctx context.Context, me caller, channel store.Channel, act string) (bool, error) {
	if me.unjudged() || channel.Kind != "public" && channel.Kind != "private" {
		return true, nil
	}
	// A row of the account types' table of its own, too.
	if key := accountActs[act]; key != "" {
		if kept, err := keptIn(ctx, me, channel, key); err != nil || kept {
			return false, err
		}
	}
	if act == changesTabs {
		if may, err := w.topsHere(ctx, me, channel); err != nil || !may {
			return false, err
		}
	}
	rules, err := me.data.RulesOfChannel(ctx, channel.PK)
	if err != nil {
		return false, err
	}
	if act == addsPeople {
		// Nobody, where the organization they are of brings nobody more in.
		if nobody, err := bringsNobody(ctx, me, channel); err != nil || nobody {
			return false, err
		}
		if channel.Kind != "private" || len(w.channelPlaces(ctx, me, channel)) < 2 {
			return true, nil
		}
		// A guest goes by the guests' own, and manages no channel.
		if _, role, err := asIn(ctx, me, channel); err != nil {
			return false, err
		} else if isGuest(role) {
			return rules.GuestAdds == nil || rules.GuestAdds.Enabled, nil
		}
	}
	if rule := *rules.Of(act); rule == nil || rule.Enabled {
		return true, nil
	}
	return w.mayManage(ctx, me, channel)
}

// refuseAct refuses one of those to who may not (mayAct).
func (w *web) refuseAct(ctx context.Context, me caller, channel store.Channel, act string) error {
	may, err := w.mayAct(ctx, me, channel, act)
	if err == nil && !may {
		if err = slackapi.Refuse("restricted_action"); act == addsPeople {
			err = refusedAdding(channel)
		}
	}
	return err
}

// guestsGo takes the guests of a channel out of it, as it lets none in any
// more: one who can't be taken out keeps none of the others there, and is
// said; kept from guests again, those left are taken out.
func (w *web) guestsGo(ctx context.Context, me caller, channel store.Channel) error {
	guests, err := me.data.GuestsIn(ctx, channel.PK)
	if err != nil || len(guests) == 0 {
		return err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, guests)
	if err != nil {
		return err
	}
	var failed []error
	for _, guest := range guests {
		failed = append(failed, w.takeOut(ctx, me, channel, people[guest]))
	}
	return errors.Join(failed...)
}

// conversationsRules is what the caller may do in a conversation by its
// rules, for its box to say before they write.
func (w *web) conversationsRules(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if channel.Kind != "public" && channel.Kind != "private" {
		stays, err := "", w.unpartedIn(ctx, me, channel, "")
		if err != nil {
			stays = "parted"
		} else if channel.Archived {
			// As its two organizations disconnected.
			stays = "archived"
		} else if err = w.readAlone(ctx, me, channel); err != nil {
			stays = "left"
		}
		if err != nil && !isRefusal(err) {
			return nil, err
		}
		goes, again := stays == "", false
		if stays == "archived" {
			if err := w.mayOpenAgain(ctx, me, channel); err != nil && !isRefusal(err) {
				return nil, err
			} else {
				again = err == nil
			}
		}
		return slackapi.Answer(conversationsRulesAnswer{MayPost: goes, MayThread: goes, MayChangeTabs: goes, Stays: stays, MayReopen: again, NoReactions: channel.Frozen}), nil
	}
	rules, err := w.rulesObject(ctx, me, channel)
	if err != nil {
		return nil, err
	}
	rules.Stays, rules.NoReactions = map[bool]string{true: "archived"}[channel.Archived], channel.Frozen
	// What the channel's rules are, and whom they name, is its members' to
	// read: a guest is told what they may do there.
	if _, _, guest, err := w.guestCalling(ctx, call); err != nil {
		return nil, err
	} else if guest {
		rules.Prefs = conversationPrefsWire{}
	}
	return slackapi.Answer(rules), nil
}

// prefsObject is a channel's rules as the Web API's prefs say them.
func prefsObject(rules store.ChannelRules) conversationPrefsWire {
	who := func(one *store.Who) *conversationRestrictedWire {
		if one == nil {
			return nil
		}
		return &conversationRestrictedWire{Type: one.Type, User: one.User, Subteam: one.Subteam}
	}
	on := func(one *store.Switch) *conversationSwitchWire {
		if one == nil {
			return nil
		}
		return &conversationSwitchWire{Enabled: one.Enabled}
	}
	return conversationPrefsWire{WhoCanPost: who(rules.Post), CanThread: who(rules.Thread), CanHuddle: on(rules.Huddle), EnableAtHere: on(rules.Here),
		EnableAtChannel: on(rules.Channel), CanChangeTabs: on(rules.Tabs), GuestAccess: on(rules.Guests), AutomatedMessages: on(rules.Automated),
		CanArchive: on(rules.Archive), CanInviteExternal: on(rules.External), CanManageWorkflows: on(rules.Workflows),
		CanSetPurpose: on(rules.Purpose), CanSetTopic: on(rules.Topic),
		CanAddPeople: on(rules.Adds), GuestsCanAddPeople: on(rules.GuestAdds)}
}

// channelPrefs is a channel's rules as its manager reads them.
func (w *web) channelPrefs(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.manageable(ctx, call)
	if err != nil {
		return nil, err
	}
	rules, err := me.data.RulesOfChannel(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	bots, err := botsIn(ctx, me, rules)
	return slackapi.Answer(conversationPrefsAnswer{Prefs: prefsObject(rules), Bots: bots}), err
}

// botsIn are those a channel's rules let post or answer there who are no
// people — workflows, apps —, by the names their messages go by.
func botsIn(ctx context.Context, me caller, rules store.ChannelRules) ([]conversationPrefsBotWire, error) {
	ids := []string{}
	for _, who := range []*store.Who{rules.Post, rules.Thread} {
		if who != nil {
			ids = append(ids, who.User...)
		}
	}
	people, err := me.data.PeopleByID(ctx, me.workspace, ids)
	if err != nil {
		return nil, err
	}
	var bots []conversationPrefsBotWire
	for _, id := range ids {
		if one := people[id]; one.Kind == "bot" && !slices.ContainsFunc(bots, func(had conversationPrefsBotWire) bool { return had.ID == id }) {
			bots = append(bots, conversationPrefsBotWire{ID: id, Name: one.Name()})
		}
	}
	return bots, nil
}

// rulesObject is a channel's rules as the Web API's prefs say them, with what
// the caller may do by them.
func (w *web) rulesObject(ctx context.Context, me caller, channel store.Channel) (conversationsRulesAnswer, error) {
	answer := conversationsRulesAnswer{}
	rules, err := me.data.RulesOfChannel(ctx, channel.PK)
	if err != nil {
		return answer, err
	}
	post, err := w.among(ctx, me, channel, rules.Post)
	if err != nil {
		return answer, err
	}
	thread, err := w.among(ctx, me, channel, rules.Thread)
	if err != nil {
		return answer, err
	}
	tabs, err := w.mayAct(ctx, me, channel, changesTabs)
	if err != nil {
		return answer, err
	}
	acts := map[string]bool{}
	for _, act := range memberActs {
		if acts[act], err = w.mayAct(ctx, me, channel, act); err != nil {
			return answer, err
		}
	}
	// Which calls on everyone they make there, for the box's list to say
	// the others are off (mayCall's one rule).
	calls := map[string]bool{}
	for _, call := range []string{"here", "channel", "everyone"} {
		if calls[call], err = w.mayCallOne(ctx, me, channel, call); err != nil {
			return answer, err
		}
	}
	renames, err := w.mayRename(ctx, me, channel)
	if err != nil {
		return answer, err
	}
	bots, err := botsIn(ctx, me, rules)
	if err != nil {
		return answer, err
	}
	takesOut, err := w.mayTakeOut(ctx, me, channel)
	if err != nil {
		return answer, err
	}
	return conversationsRulesAnswer{Prefs: prefsObject(rules), Bots: bots, MayPost: post, MayThread: thread, MayChangeTabs: tabs, MayCall: calls, MayAct: acts,
		MayRename: renames && !channel.Frozen, MayTakeOut: takesOut}, nil
}
