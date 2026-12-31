// The audit log's records that say more than what was done: a workspace handed on
// by the server's owner, with who could act in it then; and who may use an app or
// a function of it, in which channels, and how it connects, changed, each with what
// it was and what it is from then on. A long list of names is cut short here; the file saved from the
// page has it whole.
import { listed } from "../namesSaid";
import type { Word, Words } from "../words";
import type { AuditLog as Entry } from "../adminSecurityWire.generated";

type Named = { id: string; name?: string };
type Reach = { permission_type?: string; users?: Named[]; usergroups?: Named[]; teams?: Named[]; organizations?: Named[]; channel_restriction_mode?: string; channels?: Named[] };
type Domains = { urls?: string[]; emails?: string[] };

const MOST_NAMES = 5;
const BY_MAKERS = ["function_distribution_permission_set", "function_distribution_permission_added", "function_distribution_permission_removed"];
const REACHES = new Set(["app_permissions_changed", "function_admin_permission_set", ...BY_MAKERS]);

const named = (t: Words, names: string[], all = names.length): string =>
  listed(all > MOST_NAMES ? [...names.slice(0, MOST_NAMES), t("logMoreNames", { count: all - MOST_NAMES })] : names);
const namesOf = (...lists: (Named[] | undefined)[]): string[] => lists.flatMap((list) => list ?? []).map((one) => one.name || one.id);

/** The people a reach lets in. */
function people(t: Words, reach: Reach): string {
  const names = named(t, namesOf(reach.users, reach.usergroups, reach.teams, reach.organizations));
  switch (reach.permission_type) {
    case "everyone": return t("logEveryone");
    case "no_one": return t("logNoOne");
    case "app_collaborators": case "app_owner": return t("appLookedAfter");
    case "named_entities": case "specific_users": return t("logOnlyThem", { names });
    case "named_entities_exclude": return t("logAllBut", { names });
    default: return reach.permission_type ?? "";
  }
}

/** The channels it is used in. */
function places(t: Words, reach: Reach): string {
  const names = named(t, namesOf(reach.channels).map((name) => `#${name}`));
  if (reach.channel_restriction_mode === "specific_channels") return t("logOnlyThem", { names });
  return reach.channel_restriction_mode === "all_channels_except" ? t("logChannelsBut", { names }) : t("allChannels");
}

function reachChanged(t: Words, one: Entry, name: string): string {
  const was = (one.details.previous_value ?? {}) as Reach, now = (one.details.new_value ?? {}) as Reach;
  const said = { name, from: people(t, was), to: people(t, now) };
  if (one.action !== "app_permissions_changed") {
    // An administrator's word on a function is kept beside its makers': each says which it changed.
    const what = (one.details.function as Named | undefined)?.name ?? "";
    return t(BY_MAKERS.includes(one.action) ? "logFunctionWho" : "logFunctionWhoByAdmin", { ...said, what });
  }
  // Open to no one, it is in no channel to say.
  const place = (reach: Reach) => (reach.permission_type === "no_one" ? "" : places(t, reach));
  const where = { name, from: place(was), to: place(now) };
  if (where.from === where.to) return t("logAppWho", said);
  if (said.from === said.to) return t("logAppWhere", where);
  const both = { name, from: listed([said.from, where.from]), to: listed([said.to, where.to]) };
  if (where.from && where.to) return t("logAppWhoWhere", both);
  return t("logAppWho", (where.from || where.to) === t("allChannels") ? said : both);
}

/** Who may start a workflow, by whoever is named: the people of a channel are named by it. */
function starters(t: Words, one: Entry, reach: Reach): string {
  if (reach.permission_type === "app_collaborators") return t(one.details.app_id ? "appLookedAfter" : "wfOnlyManagers");
  const names = [...namesOf(reach.users, reach.teams, reach.organizations), ...namesOf(reach.channels).map((name) => `#${name}`)];
  if (reach.permission_type !== "named_entities") return people(t, reach);
  return names.length ? t("logOnlyThem", { names: named(t, names) }) : t("wfChosenPeople");
}

function startersChanged(t: Words, one: Entry, name: string): string {
  const { previous_value: was, new_value: now } = one.details;
  return was && now ? t("logWorkflowWho", { name, from: starters(t, one, was as Reach), to: starters(t, one, now as Reach) }) : "";
}

const LOGINS: Record<string, Word> = { builder_choice: "logLoginsByMaker", end_user_only: "logLoginsByEach" };
const PREVIEWS: Record<string, Word> = { all_details: "logPreviewsAll", limited_details: "logPreviewsSome", no_preview: "logPreviewsNone" };
const SETTINGS: Record<string, { said: Word; value: (t: Words, value: unknown) => string }> = {
  domain_restrictions: { said: "logAppDomains", value: (t, value) => {
    const { urls, emails } = (value ?? {}) as Domains;
    const all = [...(urls ?? []), ...(emails ?? []).map((one) => `@${one}`)];
    return all.length ? named(t, all) : t("logNoLimit");
  } },
  workflow_auth_strategy: { said: "logAppLogins", value: (t, value) => (LOGINS[String(value)] ? t(LOGINS[String(value)]!) : String(value)) },
  rich_link_preview_type: { said: "logAppPreviews", value: (t, value) => t(PREVIEWS[String(value)] ?? "logPreviewsSetting") },
  ip_ranges: { said: "logAppIps", value: (t, value) => (Array.isArray(value) && value.length ? named(t, value.map(String)) : t("logNoLimit")) },
};

/** An organization's primary owner let an app administer it, or it may no longer, and why. */
export function administersSaid(t: Words, one: Entry, name: string): string {
  const { scopes, reason } = one.details;
  if (one.action === "app_admin_access_granted") return t("logAppAdministers", { name, what: named(t, Array.isArray(scopes) ? scopes.map(String) : []) });
  return one.action !== "app_admin_access_ended" ? "" : t(reason === "app_uninstalled" ? "logAppAdministersNot" : "logAppAdministersOwner", { name });
}

/** What a change of an app's reach, of who may start a workflow, or of how it connects is said as, "" for any other record. */
export function reachSaid(t: Words, one: Entry, name: string): string {
  if (REACHES.has(one.action)) return reachChanged(t, one, name);
  if (one.action.startsWith("workflow_trigger_permission_")) return startersChanged(t, one, name);
  if (one.action !== "app_config_changed") return "";
  const { setting, previous_value: was, new_value: now } = one.details;
  if (setting === "delayed_events") return t(now === true ? "logAppLateOn" : "logAppLateOff", { name });
  const known = SETTINGS[String(setting)];
  return known ? t(known.said, { name, from: known.value(t, was), to: known.value(t, now) }) : "";
}

/** Who could act in a workspace as the server's owner handed it on: how many of its full members, and whose accounts were
 * off on the server then; "" for a record that doesn't say. */
export function handedOnSaid(t: Words, one: Entry, name: string): string {
  const { by_server_owner: byServer, active_members: count, suspended_members: off, suspended_member_count: all } = one.details;
  if (one.action !== "owner_transferred" || byServer !== true || typeof count !== "number") return "";
  if (!Array.isArray(off) || off.length === 0) return t("logOwnerPassedThen", { name, count });
  return t("logOwnerPassedOff", { name, count, off: named(t, namesOf(off as Named[]), typeof all === "number" ? all : off.length) });
}
