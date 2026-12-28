// The audit log's records of settings in words: which setting, as the settings
// page calls it, with what it was and what it is from then on.
import { listed } from "../namesSaid";
import { themeWord } from "../Themes";
import type { Word, Words } from "../words";
import type { Entry } from "./logWords";

type Said = (t: Words, value: unknown) => string;
const MOST_NAMES = 5;

const onOff: Said = (t, value) => t(value === true ? "setListsOn" : "setListsOff");
// One the record's name says the other way round from the page.
const offOn: Said = (t, value) => onOff(t, value !== true);
const admins: Said = (t, value) => t(value === true ? "ruleAdmins" : "ruleAll");
const oneOf = (words: Record<string, Word>): Said => (t, value) => {
  const word = words[String(value ?? "")];
  return word ? t(word) : String(value ?? "");
};
const names = (t: Words, all: string[]): string =>
  all.length === 0 ? t("logNothing") : listed(all.length > MOST_NAMES ? [...all.slice(0, MOST_NAMES), t("logMoreNames", { count: all.length - MOST_NAMES })] : all);
const plain: Said = (t, value) => (Array.isArray(value) ? names(t, value.map(String)) : String(value ?? "") || t("logNothing"));
const things: Said = (t, value) => names(t, (Array.isArray(value) ? value : []).map((one: { id?: string; name?: string }) => one.name || one.id || ""));
const channels: Said = (t, value) => names(t, (Array.isArray(value) ? value : []).map((one: { id?: string; name?: string }) => `#${one.name || one.id}`));
const days = (all: Word): Said => (t, value) => (Number(value) > 0 ? t("ruleDays", { count: Number(value) }) : t(all));
const kept: Said = (t, value) => {
  const one = (value ?? {}) as { days?: number; edits?: boolean };
  return one.days ? t("ruleDays", { count: one.days }) : t(one.edits ? "setRetentionEdits" : "setRetentionPlain");
};
const minutes: Said = (t, value) => {
  const count = Number(value);
  if (count <= 0) return t(count < 0 ? "ruleAnyTime" : "ruleNever");
  if (count % 1440 === 0 && count > 1440) return t("ruleDays", { count: count / 1440 });
  return count % 60 === 0 ? t("ruleHours", { count: count / 60 }) : t("ruleMinutes", { count });
};
const language: Said = (t, value) => {
  const code = String(value ?? "");
  try {
    return new Intl.DisplayNames([code], { type: "language" }).of(code) || code;
  } catch {
    return code || t("logNothing");
  }
};
// Words people wrote are the page's to show: the record says that they changed.
const UNSAID = null;

const FIELDS: Record<string, Word> = {
  real_name: "fullName", display_name: "displayName", title: "jobTitle", pronouns: "pronouns", phone: "phoneNumber", name_pronunciation: "namePronunciation",
  start_date: "logFrom", photo: "profilePhoto", fields: "logOwnFields",
};
/** A part of a profile, as the profile calls it. */
export const fieldSaid = (t: Words, name: string): string => (FIELDS[name] ? t(FIELDS[name]) : name);

const SETTINGS: Record<string, [Word, Said | null]> = {
  // Who may.
  everyone: ["ruleEveryone", oneOf({ all: "ruleAll", admins: "ruleAdmins" })],
  invites_only_admins: ["permInvites", (t, value) => t(value === true ? "permInvitesTick" : "logNoApproval")],
  invite_requests_approval_channel: ["permInvitesWhere", (t, value) => (Array.isArray(value) && value.length ? channels(t, value) : t("permInvitesAdmins"))],
  emoji_only_admins: ["ruleEmoji", admins],
  app_whitelist_enabled: ["ruleApps", (t, value) => t(value === true ? "ruleAppsManagers" : "ruleAll")],
  who_can_create_delete_user_groups: ["ruleGroups", oneOf({ all: "ruleAll", admins: "ruleAdmins" })],
  allow_message_deletion: ["ruleDeletes", (t, value) => admins(t, value !== true)],
  msg_edit_window_mins: ["ruleEdits", minutes],
  slackbot_responses_only_admins: ["ruleAutoReplies", admins],
  slackbot_responses_disabled: ["permAutomated", offOn],
  two_factor_auth_changed: ["secTwoFactor", onOff],
  disallow_public_file_urls: ["rulePublicFiles", offOn],
  change_team_profile: ["permProfile", oneOf({ admins: "permProfileAdmins", owners: "permProfileOwners" })],
  stats_only_admins: ["permAnalytics", (t, value) => t(value === true ? "permAnalyticsAdmins" : "permAnalyticsAll")],
  member_analytics_disabled: ["logMemberAnalytics", offOn],
  subteams_auto_create_admin: ["permGroupsAdmins", onOff],
  subteams_auto_create_owner: ["permGroupsOwners", onOff],
  guests_create_private_channels: ["logGuestChannels", onOff],
  // How long things are kept.
  public_channel_retention_changed: ["logKeepsPublic", kept],
  private_channel_retention_changed: ["logKeepsPrivate", kept],
  dm_retention_changed: ["logKeepsDms", kept],
  retention_override_changed: ["setOverride", oneOf({ none: "setOverrideNone", member: "setOverrideMember", admin: "setOverrideAdmin" })],
  file_retention_changed: ["setFilesKeep", days("setFilesAll")],
  files_keep_deleted: ["logKeepsDeletedFiles", onOff],
  canvas_retention_changed: ["setCanvasesKeep", days("setCanvasesAll")],
  canvas_keep_deleted: ["logKeepsDeletedCanvases", onOff],
  // What screens show.
  display_real_names: ["logNamesAuthor", oneOf({ true: "fullName", false: "displayName" })],
  display_real_names_in_mentions: ["logNamesMention", oneOf({ true: "fullName", false: "displayName" })],
  display_email_addresses: ["setEmails", oneOf({ none: "setEmailsNone", members: "logEmailsMembers", everyone: "logEmailsEveryone" })],
  allow_display_pronouns: ["setPronouns", onOff],
  display_phone_numbers: ["setPhones", onOff],
  username_policy: ["setGuidelines", UNSAID],
  profile_hidden: ["logHiddenFields", UNSAID],
  profile_names: ["logProfileNames", UNSAID],
  dnd_enabled: ["setDnd", onOff],
  dnd_start_hour: ["setDndStart", plain],
  dnd_end_hour: ["setDndEnd", plain],
  show_join_leave: ["setJoinLeave", onOff],
  warn_before_at_channel: ["permCallAsk", oneOf({ always: "permCallAskAlways", daily: "permCallAskDaily", once: "permCallAskOnce", never: "permCallAskNever" })],
  alt_text_reminder: ["setAlt", oneOf({ always: "setAltAlways", user: "setAltUser" })],
  alt_text_policy_link: ["logAltPolicy", plain],
  locale: ["setLanguage", language],
  theme: ["setTheme", (t, value) => t(themeWord(String(value ?? "")))],
  blocked_previews: ["setBlockedTitle", plain],
  description: ["logAbout", UNSAID],
  discoverability: ["logFoundBy", oneOf({ open: "accessOpen", invite_only: "accessByRequest", closed: "accessInviteOnly", unlisted: "accessHidden" })],
  enterprise_default_channels: ["setDefaultChannels", channels],
  start_channel: ["logStartChannel", channels],
  signup_by_domain: ["setDomains", onOff],
  signup_domains: ["logDomains", plain],
  download_records: ["logDownloads", onOff],
  export_schedule: ["exportSchedule", oneOf({ "": "exportNever", none: "exportNever", weekly: "exportWeekly", monthly: "exportMonthly" })],
  // Canvases, lists and workflows.
  allow_canvas_version_history_changed: ["logCanvasVersions", onOff],
  canvas_printing_enabled: ["setCanvasPrint", onOff],
  canvas_restricted_sharing: ["setCanvasShareTick", onOff],
  canvas_update_messages_disabled: ["setCanvasUpdates", offOn],
  lists_enabled: ["setLists", onOff],
  list_restricted_sharing: ["setListShareTick", onOff],
  workflow_export_enabled: ["setWorkflowExport", onOff],
  workflow_publish: ["permPublish", oneOf({ all: "permPublishAll", admins: "permPublishAdmins", chosen: "permPublishChosen" })],
  workflow_publishers: ["logPublishers", things],
  workflows_webhook_trigger_enabled: ["permWebhooks", onOff],
  workflows_export_csv_enabled: ["permAnswers", onOff],
  workflow_messages_edit: ["logWorkflowEdits", oneOf({ managers: "permWfManagers", nobody: "setEmailsNone" })],
  workflow_messages_delete: ["logWorkflowDeletes", oneOf({ managers: "permWfManagers", nobody: "setEmailsNone" })],
  // Other organizations.
  slack_connect_enabled: ["permConnectOn", onOff],
  slack_connect_approval_required: ["permConnect", (t, value) => t(value === true ? "permConnectTick" : "logNoApproval")],
  slack_connect_invite_requests: ["permConnectRequests", (t, value) => t(value === true ? "permConnectRequestsTick" : "logNoApproval")],
  slack_connect_requests_channel: ["permConnectWhere", (t, value) => (Array.isArray(value) && value.length ? channels(t, value) : t("permInvitesAdmins"))],
  app_managers: ["permAppsManagers", oneOf({ "": "permAppsManagersAdmins", chosen: "permAppsManagersChosen" })],
  app_managers_chosen: ["logAppManagersChosen", things],
  app_requests_allowed: ["permAppsRequests", onOff],
  app_requests_comment: ["permAppsReasons", onOff],
  app_requests_channel: ["permAppsWhere", (t, value) => (Array.isArray(value) && value.length ? channels(t, value) : t("permAppsEveryManager"))],
  guests_builtin_commands_only: ["permGuestCommandsTick", onOff],
  slack_connect_canvases: ["permConnectCanvases", onOff],
  slack_connect_lists: ["permConnectLists", onOff],
  slack_connect_file_upload: ["permConnectFiles", onOff],
  slack_connect_dms: ["permConnectDMs", onOff],
  slack_connect_dms_who: ["permConnectDMsWho", oneOf({ "": "permConnectDMsAll", admins: "permConnectDMsAdmins", admins_and: "logConnectDMsAnd", owners: "permConnectDMsOwners" })],
  slack_connect_dms_chosen: ["logConnectDMsChosen", things],
  slack_connect_discoverable: ["permConnectFindable", (t, value) => t(value === true ? "permConnectFindableEmail" : "permConnectFindableNobody")],
  slack_connect_profile: ["setConnectProfile", oneOf({ "": "setConnectProfileBasic", basic: "setConnectProfileBasic", standard: "setConnectProfileStandard" })],
  slack_connect_auto_accept: ["permConnectAutoTick", onOff],
  slack_connect_auto_accept_private: ["logConnectAutoPrivate", onOff],
  slack_connect_mpim_to_private: ["permConnectGroupsWhen", oneOf({ on: "permConnectGroupsOn", "": "permConnectGroupsUnapproved", off: "permConnectGroupsOff" })],
  slack_connect_workflows_external: ["permConnectWorkflowsOutside", onOff],
  slack_connect_workflows_external_connectors: ["permConnectWorkflowsOutsideConnectors", onOff],
  slack_connect_workflows_members: ["permConnectWorkflowsMembers", onOff],
  slack_connect_workflows_members_connectors: ["permConnectWorkflowsMembersConnectors", onOff],
};

// The channels an update put back among those new members come into.
const putBack = (one: Entry): unknown[] => {
  const [had, has] = [one.details.previous_value, one.details.new_value].map((list) => (Array.isArray(list) ? (list as { id?: string }[]) : []));
  return (has ?? []).filter(({ id }) => !had?.some((before) => before.id === id));
};

/** What a changed setting is said as, "" for a record of anything else. */
export function settingSaid(t: Words, one: Entry): string {
  const [what, value] = SETTINGS[one.action.replace(/^pref\./, "")] ?? [];
  if (!one.action.startsWith("pref.") || !what) return "";
  if (one.action === "pref.enterprise_default_channels" && one.details.given_before === true) return t("logDefaultsBack", { channels: channels(t, putBack(one)) });
  if (!value) return t("logSettingPlain", { what: t(what) });
  return t("logSetting", { what: t(what), from: value(t, one.details.previous_value), to: value(t, one.details.new_value) });
}
