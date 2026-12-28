package appdoc

import (
	"slices"
	"strings"
)

// The scopes there are, as Slack names them: what an app's bot may be
// granted, and what it may be granted for a person it acts for.
var botScopes = strings.Fields(`
	app_configurations:read app_configurations:write app_mentions:read assistant:write bookmarks:read bookmarks:write calls:read calls:write canvases:read canvases:write code_channels:manage
	channels:history channels:join channels:manage channels:read channels:write.invites channels:write.topic
	chat:write chat:write.customize chat:write.public commands conversations.connect:manage conversations.connect:read conversations.connect:write
	datastore:read datastore:write dnd:read emoji:read files:read files:write groups:history groups:read groups:write groups:write.invites groups:write.topic
	im:history im:read im:write im:write.topic incoming-webhook links.embed:write links:read links:write lists:read lists:write managed_apps:install
	metadata.message:read mpim:history mpim:read mpim:write mpim:write.topic pins:read pins:write reactions:read reactions:write
	reminders:read reminders:write remote_files:read remote_files:share remote_files:write team.billing:read team.preferences:read team:read tokens.basic triggers:read triggers:write
	usergroups:read usergroups:write users.profile:read users:read users:read.email users:write workflow.steps:execute`)

var userScopes = append(strings.Fields(`
	admin admin.analytics:read admin.app_activities:read admin.apps:read admin.apps:write admin.barriers:read admin.barriers:write
	admin.chat:read admin.chat:write admin.conversations:manage_objects admin.conversations:read admin.conversations:write
	admin.invites:read admin.invites:write admin.roles:read admin.roles:write admin.skills:read admin.skills:write
	admin.teams:read admin.teams:write admin.usergroups:read admin.usergroups:write admin.users:read admin.users:write
	admin.workflows:read admin.workflows:write auditlogs:read channels:write channels:write.invites channels:write.topic dnd:write email identify identity.avatar identity.basic identity.email identity.team
	openid profile search:read search:read.files search:read.im search:read.mpim search:read.private search:read.public search:read.users stars:read stars:write
	todos:read todos:write users.profile:write`), botScopes...)

func known(kind, scope string) bool {
	if kind == "bot" {
		return slices.Contains(botScopes, scope)
	}
	return slices.Contains(userScopes, scope)
}
