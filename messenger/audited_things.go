package messenger

import (
	"slices"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// The audit log's records of what stands at a channel's top, of user groups,
// of emoji and of workflows.

// addTab puts something at a conversation's top, recorded where a channel gets
// it now: one that had it keeps it where it stands.
func addTab(writer *store.Writer, me caller, tab store.Tab, title string, channel store.Channel, at time.Time) (string, error) {
	kept, err := writer.AddTab(tab.ID, channel.PK, tab.Kind, tab.Target, tab.Label, me.user.PK, at)
	if err != nil || kept != tab.ID {
		return kept, err
	}
	tab.Title = title
	return kept, auditTab(writer, me, channel, "channel_tab_added", tab, at)
}

// addFolder makes a folder of links at a conversation's top, a tab as the others.
func addFolder(writer *store.Writer, me caller, channel store.Channel, title, tab string, at time.Time) (store.Bookmark, error) {
	folder, err := writer.AddFolder(channel.PK, me.user.PK, title, tab, at)
	if err != nil {
		return folder, err
	}
	return folder, auditTab(writer, me, channel, "channel_tab_added", store.Tab{ID: tab, Kind: store.FolderTab, Title: title}, at)
}

// removeTab takes a tab off a conversation's top, and answers the files that
// were in it where it is a folder.
func removeTab(writer *store.Writer, me caller, channel store.Channel, id string, at time.Time) ([]string, error) {
	tab, err := writer.TabAt(channel.PK, id)
	if err != nil {
		return nil, err
	}
	gone, err := writer.RemoveTab(channel.PK, id)
	if err != nil {
		return nil, err
	}
	return gone, auditTab(writer, me, channel, "channel_tab_removed", tab, at)
}

func auditTab(writer *store.Writer, me caller, channel store.Channel, action string, tab store.Tab, at time.Time) error {
	if !isChannel(channel.Kind) {
		return nil
	}
	return auditAt(writer, me, action, channelEntity(channel), map[string]any{"tab": map[string]any{"id": tab.ID, "type": tab.Kind, "title": tab.Title}}, at)
}

func groupEntity(group store.Usergroup) map[string]any {
	return map[string]any{"type": "usergroup", "usergroup": map[string]any{"id": group.ID, "name": group.Name}}
}

// changeGroup changes a user group, and records each way it changed: that it
// was made, what it is called, whether it is on, who came into it and who is
// out of it, and its channels.
func changeGroup(writer *store.Writer, me caller, group store.Usergroup, at time.Time, change func() error) error {
	was, err := writer.GroupAsKept(group.ID)
	if err != nil {
		return err
	}
	if err := change(); err != nil {
		return err
	}
	now, err := writer.GroupAsKept(group.ID)
	if err != nil {
		return err
	}
	if !was.There {
		if err := auditAt(writer, me, "usergroup_created", groupEntity(group), map[string]any{"handle": now.Handle}, at); err != nil {
			return err
		}
	} else if before, after := groupSaid(was, now), groupSaid(now, was); len(after) > 0 {
		if err := auditAt(writer, me, "usergroup_updated", groupEntity(group), map[string]any{"previous_value": before, "new_value": after}, at); err != nil {
			return err
		}
	}
	if err := groupPeople(writer, me, group, away(now.Users, was.Users), away(was.Users, now.Users), at); err != nil {
		return err
	}
	if slices.Equal(was.Channels, now.Channels) {
		return nil
	}
	return auditAt(writer, me, "usergroup_channels_changed", groupEntity(group), map[string]any{"channels": now.Channels}, at)
}

// groupSaid is what a group says of itself that another of it doesn't.
func groupSaid(group, other store.GroupKept) map[string]any {
	said := map[string]any{}
	for name, value := range map[string][2]string{"name": {group.Name, other.Name}, "handle": {group.Handle, other.Handle}, "description": {group.Description, other.Description}} {
		if value[0] != value[1] {
			said[name] = value[0]
		}
	}
	if group.On != other.On {
		said["enabled"] = group.On
	}
	return said
}

// away are those of one list not in another.
func away(list, others []int64) []int64 {
	there := map[int64]bool{}
	for _, one := range others {
		there[one] = true
	}
	return slices.DeleteFunc(slices.Clone(list), func(one int64) bool { return there[one] })
}

// groupPeople records who came into a user group and who is out of it.
func groupPeople(writer *store.Writer, me caller, group store.Usergroup, came, left []int64, at time.Time) error {
	for action, people := range map[string][]int64{"user_added_to_usergroup": came, "user_removed_from_usergroup": left} {
		for _, user := range people {
			who, err := writer.AuditedPerson(me.workspace.Org, user)
			if err != nil {
				return err
			}
			if err := auditAt(writer, me, action, groupEntity(group), map[string]any{"user_id": who.ID, "user_name": who.Name}, at); err != nil {
				return err
			}
		}
	}
	return nil
}

// auditEmoji records what was done to one of the organization's own emoji.
func auditEmoji(writer *store.Writer, me caller, action string, details map[string]any, at time.Time) error {
	return auditAt(writer, me, action, placeEntity(me.workspace), details, at)
}

func auditWorkflow(writer *store.Writer, me caller, workflow store.Workflow, action string, details map[string]any, at time.Time) error {
	if workflow.App != "" {
		if details == nil {
			details = map[string]any{}
		}
		details["app_id"] = workflow.App
	}
	me.workspace.ID, me.named = workflow.Workspace, true
	return auditAt(writer, me, action, workflowEntity(workflow), details, at)
}

// auditHook records that a workflow is given a web request address to be started
// at, or another in place of the one it had, which starts it no more. The
// address is a secret, and no part of the record.
func auditHook(writer *store.Writer, me caller, workflow store.Workflow, replaced bool, at time.Time) error {
	return auditWorkflow(writer, me, workflow, "workflow_webhook_added", map[string]any{"replaced": replaced}, at)
}

// unpublish has a workflow run no more until it is published again.
func (w *web) unpublish(writer *store.Writer, me caller, workflow store.Workflow) error {
	if err := writer.PublishWorkflow(workflow, "", me.user.PK, nil, 0, w.now()); err != nil {
		return err
	}
	if workflow.Published == "" {
		return nil
	}
	return auditWorkflow(writer, me, workflow, "workflow_unpublished", nil, w.now())
}

func (w *web) deleteWorkflow(writer *store.Writer, me caller, workflow store.Workflow) error {
	if err := writer.DeleteWorkflow(workflow.ID, w.now()); err != nil {
		return err
	}
	return auditWorkflow(writer, me, workflow, "workflow_deleted", nil, w.now())
}

// workflowPeople makes some people a workflow's managers, and others those
// chosen to start it, recorded one by one.
func (w *web) workflowPeople(writer *store.Writer, me caller, workflow store.Workflow, managers, chosen []int64) error {
	managed, picked, err := writer.WorkflowPeople(workflow.ID)
	if err != nil {
		return err
	}
	if err := writer.SetWorkflowPeople(workflow.ID, managers, chosen); err != nil {
		return err
	}
	for action, people := range map[string][]int64{
		"workflow_collaborator_added": away(managers, managed), "workflow_collaborator_removed": away(managed, managers),
		"workflow_trigger_permission_added": away(chosen, picked), "workflow_trigger_permission_removed": away(picked, chosen),
	} {
		for _, user := range people {
			who, err := writer.AuditedPerson(workflow.Org, user)
			if err != nil {
				return err
			}
			if err := auditWorkflow(writer, me, workflow, action, map[string]any{"user_id": who.ID, "user_name": who.Name}, w.now()); err != nil {
				return err
			}
		}
	}
	return nil
}
