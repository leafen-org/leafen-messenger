package messenger

import (
	"strings"

	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What an agent's person is asked before it changes a user group, or one of
// the company's, as an administrator (adminQuestions).

// accessGroup names the channel and group a call keeps it to, and who
// leaves for it.
func (asked *question) accessGroup() error {
	channel, err := asked.web.anyChannel(asked.ctx, asked.me, arg(asked.call, "channel_id"))
	if err != nil {
		return err
	}
	group, err := asked.web.administeredGroup(asked.ctx, asked.me, arg(asked.call, "group_id"))
	if err != nil {
		return found(err, "group_not_found")
	}
	asked.to = "#" + short(channel.Name, 80)
	if asked.call.Method == "admin.conversations.restrictAccess.addGroup" {
		asked.add("%s 그룹의 사람만 남고 다른 사람은 채널에서 빠집니다.", "Only %s’s people stay; the rest leave the channel.", groupCalled(group))
	} else {
		asked.add("%s 그룹으로만 들어와 있던 사람은 채널에서 빠집니다.", "Those in it by %s alone leave the channel.", groupCalled(group))
	}
	return nil
}

// adminGroup names the group by the field its method knows it by, and says
// what that method changes of it, whatever else the call names.
func (asked *question) adminGroup() error {
	method := asked.call.Method
	if method == adminUsergroupsCreateMethod {
		asked.to = quoted(arg(asked.call, "name"))
		asked.newHandle(store.Usergroup{})
		return nil
	}
	id, refusal := "id", "invalid_usergroup"
	switch method {
	case adminUsergroupsAddTeamsMethod, adminUsergroupsRemoveTeamsMethod, adminUsergroupsAddChannelsMethod, adminUsergroupsRemoveChannelsMethod:
		id, refusal = "usergroup_id", "usergroup_not_found"
	}
	group, err := asked.web.administeredGroup(asked.ctx, asked.me, arg(asked.call, id))
	if err != nil {
		return found(err, refusal)
	}
	asked.to = groupCalled(group)
	switch method {
	case adminUsergroupsUpdateMethod:
		if name := arg(asked.call, "name"); name != "" && name != group.Name {
			asked.add("새 이름: %s", "New name: %s", short(name, 80))
		}
		asked.newHandle(group)
		// A company group alone is called on, or no longer, by its update.
		if group.Company != "" && asked.call.Args["is_visible"] != nil {
			if flag(asked.call, "is_visible") {
				asked.add("메시지에서 이 그룹을 멘션할 수 있게 됩니다.", "Messages may mention this group from now on.")
			} else {
				asked.add("메시지에서 이 그룹을 더 멘션할 수 없게 됩니다.", "Messages may mention this group no longer.")
			}
		}
	case adminUsergroupsAddUsersMethod, adminUsergroupsRemoveUsersMethod:
		people, err := asked.people("users")
		if err != nil {
			return err
		}
		asked.add("사람: %s", "People: %s", people)
	case adminUsergroupsUploadUsersMethod:
		added, _, err := groupFile(asked.ctx, asked.me, asked.call)
		if err != nil {
			return err
		}
		people, err := asked.calledIn(added...)
		if err != nil {
			return err
		}
		asked.add("사람: %s", "People: %s", meant.List(people).In(asked.language()))
	case adminUsergroupsAddTeamsMethod, adminUsergroupsRemoveTeamsMethod:
		return asked.groupPlaces(group)
	case adminUsergroupsAddChannelsMethod, adminUsergroupsRemoveChannelsMethod:
		places, err := asked.places("channel_ids")
		if err != nil {
			return err
		}
		asked.add("채널: %s", "Channels: %s", places)
	}
	return nil
}

// newHandle says what a group is mentioned by from now on, where a call
// changes it.
func (asked *question) newHandle(group store.Usergroup) {
	if handle := strings.TrimPrefix(strings.TrimSpace(arg(asked.call, "handle")), "@"); handle != "" && handle != group.Handle {
		asked.add("새 핸들: @%s", "New handle: @%s", short(handle, 80))
	}
}

// groupCalled is what a question calls a user group: its handle, or the name
// of a company group that has none.
func groupCalled(group store.Usergroup) string {
	if group.Handle == "" {
		return quoted(group.Name)
	}
	return "@" + short(group.Handle, 80)
}

// groupPlaces says which workspaces a group is connected to or disconnected
// from, and, of a company group, who comes into them or goes.
func (asked *question) groupPlaces(group store.Usergroup) error {
	places, _, err := asked.web.groupTeams(asked.ctx, asked.me, asked.call)
	if err != nil {
		return err
	}
	names := []string{}
	for _, place := range places {
		names = append(names, short(place.Name, 80))
	}
	asked.add("워크스페이스: %s", "Workspaces: %s", every(names))
	if group.Company == "" {
		return nil
	}
	if _, err := asked.web.connectable(asked.ctx, asked.me, group); err != nil {
		return err
	}
	switch {
	case asked.call.Method == adminUsergroupsRemoveTeamsMethod:
		asked.add("이 그룹의 사람들이 워크스페이스에서 빠집니다.", "The group’s people are taken out of them.")
	case flag(asked.call, "auto_provision"):
		asked.add("지금과 앞으로 이 그룹에 드는 사람이 모두 워크스페이스에 들어오고, 스스로 나갈 수 없습니다.", "Everyone in the group, now and later, is added to them and can’t leave.")
	default:
		asked.add("지금 이 그룹에 든 사람이 모두 워크스페이스에 들어옵니다.", "Everyone in the group now is added to them.")
	}
	return nil
}

// linksEnding says how many of the members' links having the administrators
// approve each invitation turns off: none where they do already.
func (asked *question) linksEnding() error {
	set, err := rulesOf(asked.ctx, asked.me.data, asked.me.workspace.ID)
	if err != nil || set.Invites == "admins" {
		return err
	}
	links, err := membersLinks(asked.ctx, asked.me.data, asked.me.workspace, asked.web.now())
	switch count := len(links); {
	case err != nil:
		return err
	case count == 1:
		asked.add("멤버가 만든 링크 1개가 꺼집니다.", "1 link a member made will be turned off.")
	case count > 1:
		asked.add("멤버가 만든 링크 %d개가 꺼집니다.", "%d links members made will be turned off.", count)
	}
	return nil
}
