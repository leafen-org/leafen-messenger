package messenger

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// recordedMethods are those whose doing the audit log records, by what they
// change, with the records they may leave.
var recordedMethods = []struct{ about, methods, leaves string }{
	{"Channels",
		"admin.conversations.archive admin.conversations.bulkArchive admin.conversations.bulkDelete admin.conversations.bulkMove admin.conversations.convertToPrivate " +
			"admin.conversations.convertToPublic admin.conversations.create admin.conversations.delete admin.conversations.removeCustomRetention admin.conversations.rename " +
			"admin.conversations.restrictAccess.addGroup admin.conversations.restrictAccess.removeGroup admin.conversations.setConversationPrefs admin.conversations.setCustomRetention " +
			"admin.conversations.setTeams admin.conversations.unarchive agents.conversations.archive agents.conversations.create agents.conversations.start conversations.archive " +
			"conversations.create conversations.mpimToPrivate conversations.rename conversations.retention.set conversations.unarchive",
		"channel_created channel_rename channel_archive channel_unarchive channel_deleted channel_moved public_channel_converted_to_private private_channel_converted_to_public " +
			"mpim_converted_to_private channel_retention_changed channel_posting_pref_changed channel_access_group_added channel_access_group_removed"},
	{"Who is in a channel",
		"admin.conversations.invite admin.conversations.kick conversations.invite conversations.join conversations.kick conversations.leave conversations.startOver",
		"user_channel_join user_channel_leave guest_channel_join guest_channel_leave"},
	{"Channels shared with other organizations",
		"admin.conversations.disconnectShared conversations.acceptSharedInvite conversations.approveSharedInvite conversations.declineSharedInvite " +
			"conversations.disableSharedInviteLink conversations.externalInvitePermissions.set conversations.inviteShared conversations.inviteSharedLink " +
			"conversations.requestSharedInvite.approve conversations.requestSharedInvite.deny team.externalTeams.disconnect",
		"external_shared_channel_invite_created external_shared_channel_invite_accepted external_shared_channel_invite_approved external_shared_channel_invite_declined " +
			"external_shared_channel_invite_revoked external_shared_channel_disconnected external_shared_channel_permission_changed external_organization_disconnected"},
	{"Tabs",
		"bookmarks.add bookmarks.folders.add bookmarks.folders.remove bookmarks.remove conversations.tabs.add conversations.tabs.remove",
		"channel_tab_added channel_tab_removed"},
	{"Files, canvases and lists",
		"agents.conversations.setView canvases.access.delete canvases.access.set canvases.copy canvases.create canvases.delete canvases.setTemplate conversations.canvases.create " +
			"files.bring files.completeUploadExternal files.delete files.remote.remove files.remote.share files.restore files.revokePublicURL files.share files.sharedPublicURL " +
			"files.sharing.limit links.requests.decide slackLists.access.delete slackLists.access.set slackLists.create slackLists.delete slackLists.import",
		"file_uploaded file_shared file_deleted file_restored file_public_link_created file_public_link_revoked canvas_created canvas_shared canvas_deleted canvas_access_added " +
			"canvas_access_revoked list_created list_deleted"},
	{"People, and who is what",
		"admin.accountTypes.set admin.frontline.set admin.roles.addAssignments admin.roles.removeAssignments admin.users.access.pause admin.users.access.resume admin.users.assign " +
			"admin.users.deactivate admin.users.invite admin.users.remove admin.users.restore admin.users.session.invalidate admin.users.session.reset admin.users.session.resetBulk " +
			"admin.users.setAdmin admin.users.setExpiration admin.users.setFrontline admin.users.setGuest admin.users.setOwner admin.users.setRegular " +
			"admin.users.unsupportedVersions.export admin.organization.transferOwnership admin.workspace.transferOwnership users.deletePhoto users.profile.set users.setPhoto workspaces.join workspaces.leave " +
			"workspaces.request",
		"user_created user_deactivated user_reactivated role_change_to_guest guest_expiration_set user_access_paused user_added_to_team user_left_team user_profile_updated " +
			"role_assigned pref.account_permission user_frontline_changed pref.frontline_access owner_transferred user_session_invalidated user_session_reset_by_admin"},
	{"Invitations",
		"admin.inviteRequests.approve admin.inviteRequests.deny users.invites.extend users.invites.link users.invites.resend users.invites.revoke users.invites.revokeAll " +
			"users.invites.send",
		"invite_sent invite_revoked invite_link_created invite_link_revoked invite_request_approved invite_request_denied"},
	{"User groups",
		"admin.usergroups.addChannels admin.usergroups.addTeams admin.usergroups.addUsers admin.usergroups.create admin.usergroups.removeChannels admin.usergroups.removeTeams " +
			"admin.usergroups.removeUsers admin.usergroups.update admin.usergroups.uploadUsers usergroups.create usergroups.disable usergroups.enable usergroups.update " +
			"usergroups.users.update",
		"usergroup_created usergroup_updated user_added_to_usergroup user_removed_from_usergroup usergroup_channels_changed usergroup_workspace_connected"},
	{"Emoji",
		"admin.emoji.add admin.emoji.addAlias admin.emoji.remove admin.emoji.rename emoji.add emoji.remove",
		"emoji_added emoji_aliased emoji_removed emoji_renamed"},
	{"Apps, as the page of each and the administrators' have them",
		"admin.apps.approve admin.apps.clearResolution admin.apps.collaborators.remove admin.apps.config.set admin.apps.permissions.add admin.apps.permissions.remove " +
			"admin.apps.permissions.set admin.apps.requests.cancel admin.apps.restrict admin.apps.takeOver admin.apps.teams.add admin.apps.teams.remove admin.apps.uninstall " +
			"admin.functions.permissions.set apps.auth.external.clientSecret.add apps.collaborators.add apps.collaborators.remove apps.collaborators.set apps.commands.run " +
			"apps.connectManager apps.delete apps.developerInstall apps.developerUninstall apps.disconnectManager apps.hosted.upload apps.hosted.variables.add " +
			"apps.hosted.variables.remove apps.icon.set apps.install apps.managed.permissions.set apps.managed.teamAccess.revoke apps.managedInstall apps.manifest.create " +
			"apps.manifest.delete apps.manifest.update apps.remove apps.secrets.renew apps.settings.update apps.tokens.create apps.tokens.revoke apps.tokens.revokeAll apps.uninstall " +
			"apps.webhooks.create apps.webhooks.delete functions.distributions.permissions.add functions.distributions.permissions.remove functions.distributions.permissions.set " +
			"oauth.v2.access oauth.v2.user.access openid.connect.token",
		"app_installed app_uninstalled app_approved app_restricted app_request_canceled app_deleted app_manifest_created app_manifest_updated app_config_changed " +
			"app_permissions_changed app_incoming_webhook_added app_incoming_webhook_removed app_level_token_created app_tokens_revoked app_variable_added " +
			"function_distribution_permission_set"},
	{"Workflows",
		"admin.workflows.collaborators.add admin.workflows.collaborators.remove admin.workflows.unpublish functions.workflows.steps.responses.export workflows.create " +
			"workflows.delete workflows.duplicate workflows.publish workflows.setPhoto workflows.triggers.create workflows.triggers.delete workflows.triggers.permissions.add " +
			"workflows.triggers.permissions.remove workflows.triggers.permissions.set workflows.unpublish workflows.update",
		"workflow_created workflow_v2_published workflow_unpublished workflow_deleted workflow_webhook_added workflow_responses_csv_download workflow_collaborator_added workflow_collaborator_removed " +
			"workflow_trigger_permission_set"},
	{"A workspace's settings, and what an administrator sets up",
		"admin.audit.anomaly.allow.updateItem admin.customize.set admin.export.schedule.set admin.logs.downloads.set admin.rules.set admin.settings.addDefaultChannels admin.settings.set " +
			"admin.settings.setDomain admin.teams.create admin.teams.settings.setDefaultChannels admin.teams.settings.setDescription admin.teams.settings.setDiscoverability " +
			"admin.teams.settings.setIcon admin.teams.settings.setName admin.workspace.delete team.autoReplies.remove team.autoReplies.save team.channelPrefixes.add " +
			"team.channelPrefixes.remove team.profile.set",
		"pref.app_whitelist_enabled pref.dnd_enabled pref.enterprise_default_channels pref.description pref.discoverability pref.export_schedule workspace_created " +
			"workspace_renamed workspace_icon_changed workspace_customized workspace_deleted domain_changed profile_fields_changed auto_reply_added channel_prefix_added " +
			"anomaly_allowlist_changed pref.download_records"},
	{"What is looked for, held, kept apart and taken out",
		"admin.barriers.create admin.barriers.delete admin.barriers.update admin.discovery.create admin.dlp.alerts.resolve admin.dlp.rules.remove admin.dlp.rules.set " +
			"admin.export.link admin.export.start admin.legalHolds.create admin.legalHolds.release admin.legalHolds.update imports.cancel imports.remove imports.start",
		"barrier_created dlp_rule_created dlp_violation_dismiss legal_hold_policy_created manual_export_started import_started import_canceled import_removed " +
			"discovery_export_created"},
	{"Slack bridges",
		"bridges.add bridges.connect bridges.disconnect bridges.remove bridges.resume",
		"slack_connected slack_disconnected slack_channel_connected slack_channel_disconnected"},
}

// quietMethods are those that change something and leave no record, by why.
var quietMethods = []struct{ why, methods string }{
	{"what people say to each other and mark on it, which the log leaves alone: a file put up with it leaves its own, and so does a workflow it sets off",
		"calls.add calls.end calls.participants.add calls.participants.remove calls.reject calls.update chat.appendStream chat.delete chat.deleteAttachment " +
			"chat.deleteScheduledMessage chat.meMessage chat.notifyAnyway chat.postEphemeral chat.postMessage chat.scheduleMessage chat.sendScheduledMessage chat.shareMessage " +
			"chat.startStream chat.stopStream chat.unfurl chat.update conversations.addToDirect conversations.setPurpose conversations.setTopic dialog.open entities.act " +
			"entities.comment entities.comments entities.edit entities.open entity.acknowledgeCommentAction entity.presentComments entity.presentDetails files.access.request " +
			"files.comments.add files.comments.delete files.comments.edit files.comments.resolve files.comments.schedule files.comments.scheduled.delete files.comments.scheduled.send " +
			"files.reactions.add files.reactions.remove functions.completeError functions.completeSuccess huddles.invite huddles.join huddles.leave huddles.setTheme huddles.setTopic " +
			"links.share pins.add pins.remove reactions.add reactions.remove slackLists.items.create slackLists.items.update stars.add stars.remove users.shareContact " +
			"workflows.bookmarks.add workflows.bookmarks.remove workflows.bookmarks.set workflows.featured.add workflows.featured.remove workflows.featured.set workflows.runs.cancel " +
			"workflows.steps.press workflows.steps.submit workflows.triggers.trip"},
	{"a person's own, on their own screens",
		"activity.mark admin.advisor.archive admin.advisor.restore conversations.close conversations.ignoreSharedInvite conversations.inviteSharedDM conversations.mark " +
			"conversations.markAll conversations.open dnd.endDnd dnd.endSnooze dnd.setSnooze drafts.create drafts.delete drafts.update imports.open imports.people.claim reminders.add " +
			"reminders.complete reminders.delete subscriptions.listRecord.set subscriptions.thread.add subscriptions.thread.mark subscriptions.thread.remove todos.create todos.remove " +
			"todos.update users.blockedInviters.remove users.channelSections.addShared users.channelSections.channels.bulkUpdate users.channelSections.create " +
			"users.channelSections.delete users.channelSections.move users.channelSections.share users.channelSections.shareLink users.channelSections.update users.deleteNameRecording users.endFocus " +
			"users.prefs.set users.prefs.setNotifications users.scheduledStatus.delete users.scheduledStatus.set users.setFocus users.setNameRecording users.setPresence " +
			"windows.handOver windows.take windows.takeBack"},
	{"the inside of something whose making, sharing and end are recorded",
		"bookmarks.edit bookmarks.folders.rename bookmarks.move canvases.edit canvases.versions.restore conversations.tabs.rename conversations.tabs.reorder " +
			"conversations.tabs.setHidden conversations.tabs.setPostUpdates files.edit files.getUploadURLExternal files.remote.add files.remote.update files.upload " +
			"slackLists.columns.edit slackLists.fill slackLists.items.archive slackLists.items.delete slackLists.items.deleteMultiple slackLists.items.move slackLists.items.restore " +
			"slackLists.update slackLists.versions.restore slackLists.views.edit team.channelPrefixes.list workflows.triggers.connect workflows.triggers.update"},
	{"an app's or an agent's own, while it runs",
		"agents.conversations.act agents.conversations.removeView agents.conversations.setCanvasContent agents.conversations.setCommands agents.conversations.setProperties " +
			"agents.sessions.rename agents.sessions.setStatus agents.sessions.setTitle agents.sessions.stop apps.actions.run apps.auth.external.authMapping.update " +
			"apps.auth.external.delete apps.auth.external.get apps.auth.external.start apps.configTokens.create apps.connections.open apps.context.set apps.datastore.bulkDelete apps.datastore.bulkPut " +
			"apps.datastore.delete apps.datastore.put apps.datastore.update apps.dialogs.cancel apps.dialogs.submit apps.events.verify apps.home.open apps.hosted.authTicket.allow " +
			"apps.hosted.exchangeAuthTicket apps.hosted.generateAuthTicket apps.hosted.generatePresignedPost apps.requests.add apps.shortcuts.run apps.threads.start " +
			"apps.user.connection.bulkUpdate apps.user.connection.requestAuth apps.user.connection.update apps.userConnection.connect apps.userConnection.press apps.views.close " +
			"apps.views.submit assistant.threads.setStatus assistant.threads.setSuggestedPrompts assistant.threads.setTitle auth.revoke oauth.v2.allow oauth.v2.beginShortTokenRotation " +
			"oauth.v2.completeShortTokenRotation oauth.v2.exchange tooling.tokens.rotate views.open views.publish views.push views.update"},
	{"refused, as the server's own login rules or nothing here decide it",
		"admin.auth.policy.assignEntities admin.auth.policy.removeEntities admin.conversations.bulkSetExcludeFromSlackAi admin.conversations.bulkSetProperties " +
			"admin.users.session.clearSettings admin.users.session.setSettings"},
}

// TestAuditLogDecidesEveryMethod has every method that changes something either
// leave a record or say why it leaves none, so a new one can't go unrecorded
// unnoticed; and every record named one the log can be asked for.
func TestAuditLogDecidesEveryMethod(t *testing.T) {
	_, service := serverWith(t)
	said, actions := map[string]string{}, strings.Fields(strings.Join(slices.Collect(maps.Values(auditActions)), " "))
	say := func(about, methods string) {
		for _, name := range strings.Fields(methods) {
			if before, twice := said[name]; twice {
				t.Errorf("%s is both of %q and of %q", name, before, about)
			}
			said[name] = about
		}
	}
	for _, one := range recordedMethods {
		say(one.about, one.methods)
		for _, action := range strings.Fields(one.leaves) {
			if !slices.Contains(actions, action) {
				t.Errorf("%s: %s is no action of the log's", one.about, action)
			}
		}
	}
	for _, one := range quietMethods {
		say(one.why, one.methods)
	}
	known := service.web.api.Names()
	for _, name := range known {
		reads, _ := service.web.api.Effect(name)
		if _, decided := said[name]; !reads && !decided {
			t.Errorf("%s changes something: no word on the record it leaves, or why none", name)
		}
	}
	for name, about := range said {
		if !slices.Contains(known, name) {
			t.Errorf("%s (%s) is no method", name, about)
		}
	}
}
