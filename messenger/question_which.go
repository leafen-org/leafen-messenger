package messenger

import (
	"cmp"
	"errors"
	"math"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Which of several a call is about, where it names one by an ID alone: "Reverse
// an import" or "Delete an item of a list" is answered by the kind, and yes
// said to the wrong one of them. Each is said as the screen that lists it does —
// an import by when it was brought, a token by its name — and what has no name,
// or shares it, by who made it and when. A call its person may not make is
// refused before any of this is read (unasked), so nothing here is told to them.

// when is a moment, by its seconds, in a line of the server's own words.
func (asked *question) when(at int64) string {
	return meant.At(time.Unix(at, 0)).In(asked.language())
}

// madeBy tells who made something, and when.
func (asked *question) madeBy(maker, at int64) error {
	people, err := asked.me.data.PeopleByPK(asked.ctx, asked.me.workspace, []int64{maker})
	if err != nil {
		return err
	}
	if _, known := people[maker]; !known {
		return nil
	}
	called, err := asked.calledIn(people[maker])
	if err == nil {
		asked.tell(meant.MessengerMadeBy(meant.At(time.Unix(at, 0)), called[0]))
	}
	return err
}

// invitation is the one a call names, by the address it went to; a link, which
// each who invites has one of, by who made it.
func (asked *question) invitation() error {
	_, invite, err := asked.web.ownInvite(asked.ctx, asked.call)
	if err != nil {
		return err
	}
	if invite.Email != "" {
		asked.on(meant.Whole(invite.Email))
		return nil
	}
	asked.on(meant.Within(titled(asked.me.workspace.Name), meant.Said(meant.MessengerInvitationLink)))
	return asked.madeBy(invite.InvitedBy, invite.CreatedAt)
}

// invitations are those taken back all at once: how many wait, everyone's to an
// administrator and else the caller's own, and the first few by their address.
func (asked *question) invitations() error {
	_, role, err := asked.web.inviter(asked.ctx, asked.call)
	if err != nil {
		return err
	}
	by := asked.me.user.PK
	if isAdmin(role) {
		by = 0
	}
	waiting, err := asked.me.data.WaitingInvites(asked.ctx, asked.me.workspace.ID, by, asked.web.now().Unix(), math.MaxInt32)
	if err != nil {
		return err
	}
	if len(waiting) == 0 {
		return errNothingToAsk
	}
	addresses := make([]string, 0, len(waiting))
	for _, one := range waiting {
		addresses = append(addresses, one.Email)
	}
	asked.on(titled(asked.me.workspace.Name))
	asked.tell(meant.MessengerInvitations(len(waiting)), meant.Only(meant.Names(addresses)))
	return nil
}

// items are a list's items a call names, by their names, the first few of many;
// a single one with no name of its own there by who added it too.
func (asked *question) items() error {
	open, err := asked.web.listByID(asked.ctx, asked.me, arg(asked.call, "list_id"))
	if err != nil {
		return err
	}
	asked.on(titled(open.file.Title))
	ids, err := itemNames(asked.call)
	if err != nil {
		return err
	}
	found, err := asked.me.data.ListItemsNamed(asked.ctx, open.file.PK, ids)
	if err != nil {
		return err
	}
	slices.SortFunc(found, func(one, other store.ListItem) int { return slices.Index(ids, one.ID) - slices.Index(ids, other.ID) })
	if len(found) > 1 {
		asked.tell(meant.MessengerItems(len(found)))
	}
	said := func(item store.ListItem) string {
		return short(itemTitle(open.list.Columns, item.Cells, asked.me.marked(asked.ctx)), 80)
	}
	named := make([]meant.Value, 0, len(found))
	for _, item := range found {
		named = append(named, titled(said(item)))
	}
	asked.tell(meant.Only(meant.List(named)))
	if len(found) != 1 {
		return nil
	}
	name := said(found[0])
	if name != "" {
		all, err := asked.me.data.ListItems(asked.ctx, open.file.PK, found[0].Archived, 0, 0)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(all, func(one store.ListItem) bool { return one.ID != found[0].ID && said(one) == name }) {
			return nil
		}
	}
	return asked.madeBy(found[0].CreatedBy, found[0].CreatedAt)
}

// reversed is an import taken back, as its page lists it: when it was brought,
// by whom, and what goes with it.
func (asked *question) reversed() error {
	me, one, plan, err := asked.web.importNamed(asked.ctx, asked.call)
	if err != nil {
		return err
	}
	asked.me, asked.to = me, asked.when(one.CreatedAt)
	people, err := me.data.PeopleByPK(asked.ctx, me.workspace, []int64{one.CreatedBy})
	if err != nil {
		return err
	}
	if by, known := people[one.CreatedBy]; known {
		called, err := asked.calledIn(by)
		if err != nil {
			return err
		}
		asked.add("가져온 사람: %s", "Who brought it: %s", called[0].In(asked.language()))
	}
	channels, direct := []string{}, 0
	for _, channel := range plan.Channels {
		switch {
		case !channel.Done || channel.Into == "skip":
		case channel.Kind == "public" || channel.Kind == "private":
			channels = append(channels, "#"+short(channel.Name, 80))
		default:
			direct++
		}
	}
	if len(channels) > 0 {
		asked.add("가져온 채널: %s", "Channels it brought: %s", asked.few(channels))
	}
	if direct > 0 {
		asked.add("가져온 다이렉트 메시지 대화: %d개", "Direct message conversations it brought: %d", direct)
	}
	asked.add("가져온 메시지 %d개와 가져오며 만든 채널이 영구 삭제됩니다.", "The messages it brought, %d, and the channels it made are deleted for good.", plan.Messages)
	return nil
}

// few are the first names of many, the rest counted.
func (asked *question) few(names []string) string {
	if len(names) <= namedALine {
		return strings.Join(names, ", ")
	}
	return asked.say("%s 외 %d개", "%s and %d more", strings.Join(names[:namedALine], ", "), len(names)-namedALine)
}

// claimed is an imported person, and who here they are said to be.
func (asked *question) claimed() error {
	people := []store.Person{}
	for _, field := range []string{"imported", "user"} {
		person, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, arg(asked.call, field))
		if errors.Is(err, store.ErrNotFound) {
			return slackapi.Refuse("user_not_found")
		} else if err != nil {
			return err
		}
		people = append(people, person)
	}
	if err := asked.toward(people[0]); err != nil {
		return err
	}
	here, err := asked.calledIn(people[1])
	if err != nil {
		return err
	}
	asked.add("여기의 이 사람이 됩니다: %s", "Here they are: %s", here[0].In(asked.language()))
	asked.add("가져온 사람의 글과 다이렉트 메시지가 이 사람의 것이 됩니다.", "What the imported person wrote, and their direct messages, become this person’s.")
	return nil
}

// alerted says which of the alerts one is, as their list does: whose words or
// file it is about, where, the rule and what it found — all but its end
// covered, as what it guards is nothing to write out again.
func (asked *question) alerted(one store.DLPAlert) error {
	people, err := asked.me.data.PeopleByPK(asked.ctx, asked.me.workspace, []int64{one.User})
	if err != nil {
		return err
	}
	if by, known := people[one.User]; known {
		called, err := asked.calledIn(by)
		if err != nil {
			return err
		}
		asked.add("쓴 사람: %s", "Whose: %s", called[0].In(asked.language()))
	}
	if channel, err := asked.me.data.ChannelByPK(asked.ctx, asked.me.user.PK, one.Conversation); err == nil && channel.Name != "" {
		asked.add("채널: %s", "Channel: %s", "#"+short(channel.Name, 80))
	}
	if one.TS != 0 {
		asked.add("쓴 때: %s", "When: %s", asked.when(one.TS/1_000_000))
	}
	if one.File != 0 {
		file, err := asked.me.data.FileByPK(asked.ctx, one.File)
		if err == nil {
			asked.add("파일: %s", "File: %s", quoted(cmp.Or(file.Title, file.Name)))
		} else if !errors.Is(err, store.ErrNotFound) {
			return err
		}
	}
	asked.add("걸린 규칙: %s", "The rule: %s", quoted(one.RuleName))
	if one.Found != "" {
		asked.add("찾은 것: %s", "What it found: %s", quoted(one.Found))
	}
	return nil
}

// inPlaces says which of the organization's workspaces a call is about, by
// what they are to it: every one, however many, as something goes there.
func (asked *question) inPlaces(ids []string) error {
	named := make([]string, 0, len(ids))
	for _, id := range ids {
		place, err := asked.web.orgWorkspace(asked.ctx, asked.me, id)
		if err != nil {
			return err
		}
		named = append(named, short(place.Name, 80))
	}
	for some := range slices.Chunk(named, namedALine) {
		asked.add("워크스페이스: %s", "Workspaces: %s", strings.Join(some, ", "))
	}
	return nil
}

// moved is channels put in another workspace.
func (asked *question) moved() error {
	if err := asked.anyChannels(); err != nil {
		return err
	}
	return asked.inPlaces([]string{arg(asked.call, "target_team_id")})
}

// opened is a channel shared with other workspaces, or with all of them.
func (asked *question) opened() error {
	if err := asked.anyChannels(); err != nil {
		return err
	}
	if flag(asked.call, "org_channel") {
		asked.add("조직의 모든 워크스페이스와 공유합니다.", "It is shared with every workspace of the organization.")
	} else if err := asked.inPlaces(listed(asked.call, "target_team_ids")); err != nil {
		return err
	}
	asked.add("지난 메시지까지 모든 멤버가 읽을 수 있게 됩니다.", "Every member can then read it, its earlier messages too.")
	return nil
}

// frontlineSwitched is the organization's frontline access turned on, or off.
func (asked *question) frontlineSwitched() error {
	if flag(asked.call, "enabled") {
		asked.does("프런트라인 액세스 관리 켜기", "Turn frontline access on")
	} else {
		asked.does("프런트라인 액세스 관리 끄기", "Turn frontline access off")
	}
	return nil
}

// foundBy is who finds a workspace to join, said as its settings page does.
func (asked *question) foundBy() (err error) {
	if asked.me, err = asked.web.adminIn(asked.ctx, asked.call); err != nil { // of the workspace team_id names
		return err
	}
	asked.to = quoted(asked.me.workspace.Name)
	return asked.asksOne("discoverability", discoverabilityWord(asked.me.workspace.Discoverability), arg(asked.call, "discoverability"))
}

// exportScheduled is how often the workspace's data is exported by itself.
func (asked *question) exportScheduled() error {
	was, err := exportScheduleOf(asked.ctx, asked.me.data, asked.me.workspace.ID)
	if err != nil {
		return err
	}
	asked.to = quoted(asked.me.workspace.Name)
	return asked.asksOne("export_schedule", was.Every, strings.TrimSuffix(arg(asked.call, "frequency"), "none"))
}

// accountType is a permission of the account types' table, by its name there and
// the types it is given to and taken from.
func (asked *question) accountType() (err error) {
	if asked.me, err = asked.web.adminIn(asked.ctx, asked.call); err != nil { // of the workspace team_id names
		return err
	}
	set, err := rulesOf(asked.ctx, asked.me.data, asked.me.workspace.ID)
	if err != nil {
		return err
	}
	settled, err := settingsOf(asked.ctx, asked.me.data, asked.me.workspace.ID)
	if err != nil {
		return err
	}
	edited, err := accountPermissionsOf(asked.ctx, asked.me.data, asked.me.workspace.ID)
	if err != nil {
		return err
	}
	key := arg(asked.call, "permission")
	rows := accountRows(set, settled, edited)
	at := slices.IndexFunc(rows, func(one accountRowWire) bool { return one.Key == key })
	if at < 0 {
		return slackapi.Refuse("invalid_permission")
	}
	kinds := func(ones []string) settingRead {
		list := &meant.Listed{}
		for _, one := range ones {
			list.Ones = append(list.Ones, meant.One{ID: one, Called: settingTables["accountKinds"][one].in(asked.ko)})
		}
		return settingRead{list: list, none: settingSaid["logNothing"].in(asked.ko)}
	}
	would := []string{}
	for _, one := range rows[at].Kinds {
		if one != "primary_owner" && slices.Contains(listed(asked.call, "kinds"), one) {
			would = append(would, one)
		}
	}
	would = append(would, "primary_owner")
	named := settingTables["accountMay"][key]
	what := meant.Own(named.ko, named.en, asked.language())
	asked.to = quoted(asked.me.workspace.Name)
	changed := asked.changed(what, kinds(rows[at].Allowed), kinds(would))
	if len(changed) == 0 {
		changed = []meant.Line{asked.leaves(what, kinds(would))}
	}
	asked.tell(changed...)
	return nil
}

// asksOne says one setting that has a method of its own, by its record's name.
func (asked *question) asksOne(name, was, now string) error {
	return asked.asksSettings(map[string]any{name: now}, map[string]any{name: was}, map[string]any{name: now}, nil, nil)
}

// signedOutThere is one of someone's sign-ins ended: by the device and when it
// signed in. When it was last used goes on as it is used, and the yes is to
// what was asked: a device in use would be asked about anew each time.
func (asked *question) signedOutThere() error {
	if err := asked.signedOut(); err != nil {
		return err
	}
	user, id, _ := strings.Cut(arg(asked.call, "session_id"), ".")
	person, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, user)
	if err != nil {
		return found(err, "session_not_found")
	}
	if err := asked.web.signInsReady(); err != nil {
		return err
	}
	sessions, err := asked.web.checks.Sessions(asked.ctx, asked.me.account, person.AccountID)
	if err != nil {
		return signInsRefusal(err)
	}
	for _, one := range sessions {
		if one.ID != id {
			continue
		}
		device := one.Device
		if device == "" {
			device = asked.say("알 수 없는 기기", "an unknown device")
		}
		asked.add("기기: %s", "Device: %s", short(device, 80))
		asked.add("로그인한 때: %s", "Logged in: %s", asked.when(one.Created.Unix()))
		return nil
	}
	return slackapi.Refuse("session_not_found")
}
