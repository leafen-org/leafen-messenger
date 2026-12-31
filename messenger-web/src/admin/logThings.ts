// The audit log's records in words that say more than what was done and to what:
// who else was in it, what a file, a canvas or a list is, and what a change made
// of something.
import { listed } from "../namesSaid";
import type { Word, Words } from "../words";
import { fieldSaid } from "./logSettings";
import type { AuditLog as Entry } from "../adminSecurityWire.generated";

type Named = { id?: string; name?: string };
type Channel = Named & { privacy?: string };

const text = (value: unknown): string => (typeof value === "string" ? value : "");
const called = (value: unknown): string => (value as Named | undefined)?.name || (value as Named | undefined)?.id || "";
const emoji = (value: unknown): string => (text(value) ? `:${text(value)}:` : "");

/** A channel by its name, a direct message as one. */
export function placeSaid(t: Words, value: unknown): string {
  const channel = value as Channel | undefined;
  return !channel ? "" : channel.privacy === "public" || channel.privacy === "private" ? `#${channel.name}` : t("directMessage");
}

const KEPT: Record<string, Word> = { file: "logTheFile", canvas: "logTheCanvas", list: "logTheList" };
// What is done to a file, a canvas and a list alike, by the end of the action.
const DONE: Record<string, Word> = {
  uploaded: "logThingUp", created: "logThingMade", downloaded: "logThingDown", shared: "logThingShared", unshared: "logThingUnshared", deleted: "logThingGone",
  restored: "logThingBack", access_added: "logThingAccess", access_upgraded: "logThingAccessOther", access_downgraded: "logThingAccessOther", access_revoked: "logThingAccessGone",
  linksharing_enabled: "logThingLink", linksharing_disabled: "logThingNoLink", ownership_transferred: "logThingHanded", converted_to_template: "logThingTemplate",
  template_reverted: "logThingNoTemplate",
};
const MAY: Record<string, Word> = { read: "mayView", comment: "mayComment", write: "mayEdit" };

function thingSaid(t: Words, one: Entry, name: string): string {
  const kind = text(one.entity.type as unknown), done = DONE[one.action.slice(kind.length + 1)];
  if (!KEPT[kind] || !done || !one.action.startsWith(`${kind}_`)) return "";
  const { user_name: who, channel, previous_value: from, new_value: to } = one.details;
  const may = (value: unknown) => (MAY[text(value)] ? t(MAY[text(value)]!) : text(value));
  return t(done, { name: t(KEPT[kind], { name }), who: text(who), what: placeSaid(t, channel) || text(who), from: may(from), to: may(to) });
}

/** Whether someone did it themselves: they are whom it was done to. */
const themselves = (one: Entry): boolean => Boolean(one.actor.user?.id) && one.actor.user?.id === (one.entity.user as Named | undefined)?.id;

function peopleSaid(t: Words, one: Entry, name: string): string {
  const { inviter, remover, fields, channel } = one.details;
  switch (one.action) {
    case "user_created": return themselves(one) ? t("logUserMade") : t("logUserPutIn", { name });
    case "user_profile_updated": return t("logProfile", { name, what: listed((Array.isArray(fields) ? fields : []).map((field) => fieldSaid(t, String(field)))) });
    case "role_assigned": return t("logManager", { name, what: placeSaid(t, channel) });
    case "role_removed": return t("logManagerGone", { name, what: placeSaid(t, channel) });
    case "user_channel_join": case "guest_channel_join":
      return inviter ? t("logBroughtIn", { name, who: called((inviter as { user?: Named }).user) }) : t("logJoined", { name });
    case "user_channel_leave": case "guest_channel_leave":
      if (one.details.not_let_in_by_host) return t("logNotLetIn", { name });
      return remover ? t("logTakenOut", { name, who: called((remover as { user?: Named }).user) }) : t("logLeft", { name });
    default: return "";
  }
}

const CHANGED: Record<string, Word> = {
  user_email_updated: "logUserEmail", workspace_renamed: "logRenamedTo", emoji_added: "logEmoji", emoji_aliased: "logEmojiAlias", emoji_removed: "logEmojiGone",
  emoji_renamed: "logEmojiRenamed", channel_tab_added: "logTabMade", channel_tab_removed: "logTabGone",
};

function changeSaid(t: Words, one: Entry, name: string): string {
  const { previous_value: from, new_value: to, name: what, tab, link } = one.details;
  const said = CHANGED[one.action];
  if (one.action === "external_shared_channel_invite_created" && link === true) return t("logOutsideLink", { name });
  if (one.action === "workflow_webhook_added" && one.details.replaced === true) return t("logWorkflowHookAnew", { name });
  if (one.action === "usergroup_updated" && typeof (to as { enabled?: boolean } | undefined)?.enabled === "boolean") {
    return t((to as { enabled: boolean }).enabled ? "logGroupOn" : "logGroupOff", { name });
  }
  // One of before says neither.
  if (!said || (one.action === "workspace_renamed" && !text(to))) return "";
  const sign = one.action.startsWith("emoji_") ? emoji : text;
  return t(said, { name, from: sign(from), to: sign(to), what: emoji(what) || tabSaid(t, tab) });
}

const TABS: Record<string, Word> = { bookmarks: "tabFolder", canvas: "setCanvas", list: "setLists", file: "tabFile", workflow: "tabWorkflow", bookmark: "tabLink" };
function tabSaid(t: Words, value: unknown): string {
  const tab = (value ?? {}) as { type?: string; title?: string };
  return tab.title || (TABS[tab.type ?? ""] ? t(TABS[tab.type ?? ""]!) : (tab.type ?? ""));
}

/** What such a record is said as, "" for any other. */
export const thingsSaid = (t: Words, one: Entry, name: string): string => thingSaid(t, one, name) || peopleSaid(t, one, name) || changeSaid(t, one, name);

/** Whom or what else a record names: another organization, a group, the words of an automated message, a prefix. */
export function besideSaid(one: Entry): string {
  const { organization, email, group_name: group, group_id: id, keywords, prefix } = one.details;
  return called(organization) || text(email) || text(group) || text(id) || (Array.isArray(keywords) ? listed(keywords.map(String)) : "") || text(prefix);
}
