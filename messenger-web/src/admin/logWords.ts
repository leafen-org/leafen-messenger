// The audit log's records in words: what each action is said as, and by whom.
import { fileNameInLine } from "@leafen/shared-web/fileNames";

import type { Word, Words } from "../words";
import { administersSaid, handedOnSaid, reachSaid } from "./logReach";
import { settingSaid } from "./logSettings";
import { besideSaid, placeSaid, thingsSaid } from "./logThings";
import type { AuditLog as Entry } from "../adminSecurityWire.generated";

const SAID: Record<string, Word> = {
  owner_transferred: "logOwnerPassed",
  "pref.settings": "logSettings",
  "pref.account_permission": "logAccountTypes",
  "pref.frontline_access": "logFrontlineRules",
  domain_changed: "logDomain",
  workspace_deleted: "logWorkspaceGone",
  user_frontline_changed: "logFrontline",
  user_access_paused: "logPaused",
  user_access_resumed: "logResumed",
  user_channel_join: "logJoined",
  app_deployed: "logAppDeployed",
  app_manager_connected: "logAppManager",
  app_manifest_created: "logAppMade",
  app_manifest_updated: "logAppChanged",
  app_collaborator_added: "logAppGiven",
  app_collaborator_removed: "logAppTaken",
  app_taken_over: "logAppOver",
  app_deleted: "logAppDeleted",
  app_secret_renewed: "logAppSecret",
  app_level_token_created: "logAppToken",
  app_level_token_revoked: "logAppTokenGone",
  app_tokens_revoked: "logAppTokensGone",
  app_manager_disconnected: "logAppManagerGone",
  app_variable_added: "logAppVariable",
  app_variable_removed: "logAppVariableGone",
  app_external_auth_secret_set: "logAppOutsideSecret",
  app_incoming_webhook_added: "logAppHook",
  app_incoming_webhook_removed: "logAppHookGone",
  org_app_future_workspace_install_enabled: "logAppFuture",
  org_app_future_workspace_install_disabled: "logAppNoFuture",
  app_added_to_workspaces: "logAppPlaced",
  app_removed_from_workspaces: "logAppUnplaced",
  role_change_to_owner: "logOwner",
  role_change_to_admin: "logAdmin",
  role_change_to_user: "logMember",
  role_change_to_guest: "logGuest",
  guest_expiration_set: "logGuestUntil",
  user_deactivated: "logDeactivated",
  user_reactivated: "logRestored",
  "pref.rules": "logRules",
  workspace_renamed: "logRenamed",
  workspace_customized: "logCustomized",
  workspace_icon_changed: "logIcon",
  app_installed: "logAppInstalled",
  app_uninstalled: "logAppRemoved",
  app_approved: "logAppYes",
  app_restricted: "logAppNo",
  app_resolution_cleared: "logAppCleared",
  manual_export_started: "logExport",
  import_started: "logImport",
  profile_fields_changed: "logFields",
  channel_rename: "logChannelRenamed",
  channel_archive: "logChannelArchived",
  channel_unarchive: "logChannelBack",
  channel_deleted: "logChannelDeleted",
  channel_created: "logChannelMade",
  channel_moved: "logChannelMoved",
  user_added_to_team: "logUserAddedToTeam",
  user_joined_team: "logUserJoinedTeam",
  user_left_team: "logUserLeftTeam",
  user_removed_from_team: "logUserRemovedFromTeam",
  usergroup_workspace_connected: "logGroupConnected",
  usergroup_workspace_disconnected: "logGroupDisconnected",
  usergroup_workspace_required: "logGroupRequired",
  usergroup_workspace_optional: "logGroupOptional",
  usergroup_channels_changed: "logGroupChannels",
  usergroup_mention_on: "logGroupMention",
  usergroup_mention_off: "logGroupNoMention",
  private_channel_converted_to_public: "logChannelPublic",
  channel_retention_changed: "logChannelKeeps",
  channel_posting_pref_changed: "logChannelRules",
  legal_hold_policy_created: "logHold",
  discovery_export_created: "logDiscovery",
  invite_request_approved: "logInviteYes",
  invite_request_denied: "logInviteNo",
  dlp_rule_created: "logDlp",
  dlp_rule_edited: "logDlpChanged",
  dlp_rule_deleted: "logDlpGone",
  dlp_violation_dismiss: "logDlpSeen",
  dlp_violation_restore: "logDlpBack",
  dlp_violation_delete: "logDlpDropped",
  barrier_created: "logBarrier",
  barrier_updated: "logBarrier",
  barrier_deleted: "logBarrierGone",
  workflow_unpublished: "logWorkflowOff",
  workflow_collaborator_added: "logWorkflowHanded",
  workflow_collaborator_removed: "logWorkflowTaken",
  legal_hold_policy_updated: "logHoldChanged",
  legal_hold_policy_released: "logHoldReleased",
  slack_connected: "logSlack",
  file_public_link_created: "logFileLink",
  file_public_link_revoked: "logFileLinkGone",
  slack_disconnected: "logSlackLeft",
  slack_channel_connected: "logSlackChannel",
  slack_channel_disconnected: "logSlackChannelLeft",
  user_login: "logSignedIn",
  user_login_failed: "logSignInFailed",
  user_logout: "logSignedOut",
  user_session_invalidated: "logSessionEnded",
  user_session_reset_by_admin: "logSessionsEnded",
  guest_expired: "logGuestEnded",
  public_channel_converted_to_private: "logChannelPrivate",
  mpim_converted_to_private: "logTalkToChannel",
  channel_access_group_added: "logChannelAccess",
  channel_access_group_removed: "logChannelNoAccess",
  external_shared_channel_invite_created: "logOutsideInvite",
  external_shared_channel_invite_accepted: "logOutsideTaken",
  external_shared_channel_invite_approved: "logOutsideYes",
  external_shared_channel_invite_declined: "logOutsideNo",
  external_shared_channel_invite_revoked: "logOutsideLinkGone",
  external_shared_channel_disconnected: "logOutsideGone",
  external_shared_channel_permission_changed: "logOutsideRights",
  external_organization_disconnected: "logOutsideOrgGone",
  app_request_canceled: "logAppAskGone",
  workflow_created: "logWorkflowMade",
  workflow_v2_published: "logWorkflowOn",
  workflow_deleted: "logWorkflowGone",
  workflow_webhook_added: "logWorkflowHook",
  workflow_responses_csv_download: "logWorkflowAnswers",
  workflow_trigger_permission_set: "logWorkflowWho",
  workflow_trigger_permission_added: "logWorkflowWhoAdded",
  workflow_trigger_permission_removed: "logWorkflowWhoGone",
  invite_sent: "logInvited",
  invite_revoked: "logInviteGone",
  invite_link_created: "logInviteLink",
  invite_link_revoked: "logInviteLinkGone",
  usergroup_created: "logGroupMade",
  usergroup_updated: "logGroupChanged",
  user_added_to_usergroup: "logGroupCame",
  user_removed_from_usergroup: "logGroupWent",
  workspace_created: "logWorkspaceMade",
  auto_reply_added: "logAutoReply",
  auto_reply_updated: "logAutoReplyChanged",
  auto_reply_removed: "logAutoReplyGone",
  channel_prefix_added: "logPrefix",
  channel_prefix_removed: "logPrefixGone",
  anomaly_allowlist_changed: "logAnomalyAllowed",
  import_canceled: "logImportStopped",
  import_removed: "logImportGone",
};

// What was found in a file or a canvas is settled by its name.
const OF_FILES: Record<string, Word> = { dlp_violation_dismiss: "logDlpFileSeen", dlp_violation_restore: "logDlpFileBack", dlp_violation_delete: "logDlpFileDropped" };

// Where an app is told things from a change on, and whether by a connection of its own.
const toldAt = (one: Entry): string => [...new Set(Object.values((one.details?.new_addresses ?? {}) as Record<string, string>))].join(", ");
const appTold = (one: Entry): Word | undefined =>
  one.action !== "app_manifest_updated" ? undefined : one.details?.socket_mode_enabled === true ? "logAppSocket" : toldAt(one) ? "logAppAddresses" : undefined;

// What an update said of what was so before: a role someone had been given, or had by having made a channel; and the workflows that wrote in a channel.
const APPLIED: Record<string, Word> = { role_change_to_admin: "logAdminApplied", role_change_to_user: "logMemberApplied", role_assigned: "logManager", channel_posting_pref_changed: "logWorkflowsLetIn" };
const applied = (one: Entry): Word | undefined => (one.details?.given_before === true ? APPLIED[one.action] : undefined);

// What someone was made in the whole organization, not in one workspace of it.
const WHOLE: Record<string, Word> = {
  role_change_to_owner: "logOrgOwner",
  role_change_to_admin: "logOrgAdmin",
  role_change_to_user: "logOrgMember",
  owner_transferred: "logOrgPassed",
};
const inWhole = (one: Entry): Word | undefined => (one.details?.org_level === true ? WHOLE[one.action] : undefined);

// Someone deactivated, or activated again, as their account was on the server: nobody of the workspace did it.
const BY_SERVER: Record<string, Word> = { user_deactivated: "logDeactivatedByServer", user_reactivated: "logRestoredByServer" };
const byServer = (one: Entry): boolean => one.details?.by_server === true && one.action in BY_SERVER;

/** The words a record is said in, none for one this screen doesn't know. */
const saidOf = (one: Entry): Word | undefined => ((one.entity.type as unknown) === "file" && OF_FILES[one.action]) || appTold(one) || applied(one) || inWhole(one)
  // Transferred in the server's own admin pages, by its owner, whoever they are here.
  || (one.action === "owner_transferred" && one.details?.by_server_owner === true ? "logOwnerPassedByServer" : undefined)
  || (byServer(one) ? BY_SERVER[one.action] : SAID[one.action]);

const text = (value: unknown): string => (typeof value === "string" ? value : "");

/** What a record says was done, to what; a file's name as a file's goes into a line (fileNameInLine). */
export function whatWasDone(t: Words, one: Entry): string {
  const entity = Object.values(one.entity).find((value) => value && typeof value === "object");
  // A canvas or a list nobody gave a name is said as it is everywhere else.
  const unnamed = entity?.name === "" && ["canvas", "list"].includes(text(one.entity.type)) ? t("untitled") : "";
  const name = ((one.entity.type as unknown) === "file" ? fileNameInLine(entity?.name ?? "") : entity?.name) || unnamed || entity?.id || "";
  const more = reachSaid(t, one, name) || administersSaid(t, one, name) || handedOnSaid(t, one, name) || settingSaid(t, one) || thingsSaid(t, one, name);
  if (more) return more;
  const said = saidOf(one);
  if (!said) return `${one.action} ${name}`;
  const what = text(one.details?.variable_name) || text(one.details?.provider_key) || placeSaid(t, one.details?.channel) || besideSaid(one);
  return t(said, { name, to: toldAt(one), who: text(one.details?.user_name), what });
}

/** Who did it, and by which app of theirs, if it was one. */
export function whoDid(t: Words, one: Entry): string {
  const who = whoIsSaid(t, one);
  // One that did it as itself, its bot, is who did it.
  return one.app?.scopes?.length ? t("logByApp", { app: one.app.name, name: who }) : who;
}

/** Who a record names: a person, a group whose people come and go by it, another organization, or, of a time that ran out, an account turned off on the server and what an update did, no one. */
export const whoIsSaid = (t: Words, one: Entry): string =>
  one.actor.user?.name || (typeof one.details?.usergroup_name === "string" ? t("logByGroup", { group: one.details.usergroup_name }) : "")
  || (one.details?.organization as { name?: string } | undefined)?.name || t(one.action === "guest_expired" || applied(one) || byServer(one) ? "logByItself" : "logByUnknown");
