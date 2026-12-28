package slackapi

import (
	"maps"
	"slices"
	"strings"
)

// The administrators' methods an app's token may call, by the scope each asks,
// as the Web API's reference has them: a person's token alone, and only one its
// organization's primary owner granted that scope (the messenger's
// app_admin_grants.go), which the scope written on a token doesn't say. They
// are named one by one: many admin methods are the messenger's own, for its
// screens, and an app reaches none of those by its name being like these.
var adminMethods = map[string]string{
	"admin": "admin.audit.anomaly.allow.getItem admin.audit.anomaly.allow.updateItem team.accessLogs team.billableInfo team.integrationLogs",
	"admin.analytics:read": "admin.analytics.channels.activity admin.analytics.channels.metadata admin.analytics.getFile admin.analytics.members.activity " +
		"admin.analytics.members.metadata admin.analytics.messages.activity admin.analytics.messages.metadata",
	"admin.app_activities:read": "admin.apps.activities.list",
	"admin.apps:read":           "admin.apps.approved.list admin.apps.config.lookup admin.apps.permissions.list admin.apps.requests.list admin.apps.restricted.list",
	"admin.apps:write": "admin.apps.approve admin.apps.clearResolution admin.apps.config.set admin.apps.permissions.add admin.apps.permissions.remove " +
		"admin.apps.permissions.set admin.apps.requests.cancel admin.apps.restrict admin.apps.uninstall",
	"admin.barriers:read":  "admin.barriers.list",
	"admin.barriers:write": "admin.barriers.create admin.barriers.delete admin.barriers.update",
	"admin.conversations:read": "admin.conversations.getConversationPrefs admin.conversations.getCustomRetention admin.conversations.getTeams admin.conversations.lookup " +
		"admin.conversations.restrictAccess.listGroups admin.conversations.search",
	"admin.conversations:write": "admin.conversations.archive admin.conversations.bulkArchive admin.conversations.bulkDelete admin.conversations.bulkMove " +
		"admin.conversations.convertToPrivate admin.conversations.convertToPublic admin.conversations.create admin.conversations.delete " +
		"admin.conversations.disconnectShared admin.conversations.invite admin.conversations.kick admin.conversations.removeCustomRetention " +
		"admin.conversations.rename admin.conversations.restrictAccess.addGroup admin.conversations.restrictAccess.removeGroup " +
		"admin.conversations.setConversationPrefs admin.conversations.setCustomRetention admin.conversations.setTeams admin.conversations.unarchive",
	"admin.invites:read":  "admin.inviteRequests.approved.list admin.inviteRequests.denied.list admin.inviteRequests.list",
	"admin.invites:write": "admin.inviteRequests.approve admin.inviteRequests.deny",
	"admin.roles:read":    "admin.roles.listAssignments",
	"admin.roles:write":   "admin.roles.addAssignments admin.roles.removeAssignments",
	"admin.teams:read":    "admin.emoji.list admin.teams.admins.list admin.teams.list admin.teams.owners.list admin.teams.settings.info",
	"admin.teams:write": "admin.emoji.add admin.emoji.addAlias admin.emoji.remove admin.emoji.rename admin.teams.create admin.teams.settings.setDefaultChannels " +
		"admin.teams.settings.setDescription admin.teams.settings.setDiscoverability admin.teams.settings.setIcon admin.teams.settings.setName " +
		"admin.usergroups.addTeams admin.usergroups.removeTeams",
	"admin.usergroups:read": "admin.usergroups.fetch admin.usergroups.listChannels",
	"admin.usergroups:write": "admin.usergroups.addChannels admin.usergroups.addUsers admin.usergroups.create admin.usergroups.removeChannels admin.usergroups.removeUsers " +
		"admin.usergroups.update admin.usergroups.uploadUsers",
	"admin.users:read": "admin.auth.policy.getEntities admin.users.getExpiration admin.users.list admin.users.session.getSettings admin.users.session.list " +
		"admin.users.unsupportedVersions.export",
	"admin.users:write": "admin.auth.policy.assignEntities admin.auth.policy.removeEntities admin.users.access.pause admin.users.access.resume admin.users.assign " +
		"admin.users.deactivate admin.users.invite admin.users.remove admin.users.session.clearSettings admin.users.session.invalidate " +
		"admin.users.session.reset admin.users.session.resetBulk admin.users.session.setSettings admin.users.setAdmin admin.users.setExpiration " +
		"admin.users.setOwner admin.users.setRegular",
	"admin.workflows:read":  "admin.functions.list admin.functions.permissions.lookup admin.functions.permissions.set admin.workflows.permissions.lookup admin.workflows.search",
	"admin.workflows:write": "admin.workflows.collaborators.add admin.workflows.collaborators.remove admin.workflows.unpublish",
}

// administering is the scope each of those methods asks.
var administering = map[string]string{}

func init() {
	for scope, methods := range adminMethods {
		for _, name := range strings.Fields(methods) {
			if _, twice := asks[name]; twice {
				panic("slackapi: " + name + " asks two things of a token")
			}
			administering[name] = scope
			asks[name] = Asks{User: []string{scope}, UserOnly: true}
		}
	}
}

// Administers says whether a scope is an administrator's: one that opens
// nothing but by the organization's primary owner's grant.
func Administers(scope string) bool { return scope == "admin" || strings.HasPrefix(scope, "admin.") }

// AdminMethod says whether a method is one of an administrator's scope.
func AdminMethod(name string) bool { return administering[name] != "" }

// AdminScopes are the administrators' scopes that open something here.
func AdminScopes() []string { return slices.Sorted(maps.Keys(adminMethods)) }

// AdminMethods are what a scope of an administrator's opens.
func AdminMethods(scope string) []string {
	return slices.Sorted(slices.Values(strings.Fields(adminMethods[scope])))
}
