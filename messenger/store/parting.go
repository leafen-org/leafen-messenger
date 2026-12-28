package store

import (
	"regexp"
	"strings"
)

// Who may be in a conversation changes in many ways: they leave or are taken
// out, their time there is over, their account or their place in a workspace
// ends, their access is paused, a guest is kept to fewer channels, a barrier
// or a group parts them, a channel is archived or deleted. Whatever a person goes on with
// there without asking again — a huddle — is gone over after each. The file
// says so itself, by the rows a write changes, so none of these ways has to
// remember to, nor one written later.

// OnParting sets who hears that a kept write may have left someone out of a
// conversation. Set it before the store serves; it must not wait.
func (store *Store) OnParting(listen func()) { store.onParting = listen }

// written is what a statement does to which table.
var written = regexp.MustCompile(`^\s*(DELETE FROM|UPDATE|INSERT(?: OR [A-Z]+)? INTO) (\w+)`)

// parts says whether a statement may leave someone out of a conversation.
// One that doesn't after all costs a look at the huddles going on.
func parts(query string) bool {
	found := written.FindStringSubmatch(query)
	if found == nil {
		return false
	}
	goes := found[1] == "DELETE FROM"
	switch found[2] {
	case "conversation_members":
		// Written as people come in and read, too.
		return goes
	case "conversations":
		// Written with every message, too.
		return goes || strings.Contains(query, "erased_at") || strings.Contains(query, "archived_at")
	case "users":
		return goes || strings.Contains(query, "deactivated_at")
	case "org_members", "workspace_members", "workspaces", "workspace_settings",
		"information_barriers", "information_barrier_groups", "usergroup_users":
		return true
	}
	return false
}
