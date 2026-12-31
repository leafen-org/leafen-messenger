// What the reader's workspaces set for their people's screens (admin › settings and permissions, team.prefs.get): kept
// for each of theirs, read as the messenger opens and as an administrator changes them, and asked for where a thing
// stands. What stands in several of theirs, or in none — a direct message, a page over them all —, goes by the
// narrowest of theirs, as the server has it (messenger/rules_where.go).
import { useLayoutEffect, useSyncExternalStore } from "react";

import { listen } from "./liveBus";
import type { TeamPrefs, TeamPrefsAnswer } from "./teamWire.generated";

/** How a workspace shows its people (admin › settings): an author's and a
 * mention's name, the full one or the display one; who sees their email
 * address; whether pronouns show; the words for a display name. */
export type WorkspaceRules = {
  realNames: boolean;
  realNamesInMentions: boolean;
  emails: string;
  pronouns: boolean;
  // Whether profiles have a phone number.
  phones: boolean;
  guidelines: string;
  // The reactions one press on a message gives, comma separated.
  quick: string;
  // Whether a file's link for anyone may be made.
  publicFiles: boolean;
  // And what the screens offer (admin › permissions): the analytics to all
  // but guests, a workflow's export, its forms' answers to download.
  statsAdminsOnly: boolean;
  workflowExport: boolean;
  answers: boolean;
  // Lists made (admin › settings); what a canvas or a list itself lets, it says (can_print, kept_to_owner).
  listsMade: boolean;
  // The channel a new member's screens open at first, "" for the general one.
  startChannel: string;
  // Whether everyone is asked for a picture's words ("always"), or as each
  // chose ("user").
  altReminder: string;
  // The address of the workspace's own words on that, "" for none.
  altPolicy: string;
  // The theme an administrator chose for those who chose none, "" none;
  // null until read.
  theme: string | null;
  // For how many minutes one's own message may be changed, -1 for good and 0 never; whether a member deletes theirs
  // (messageRights.ts).
  editMinutes: number;
  ownDeletes: boolean;
  // Whether its guests of many channels make private channels (guest.ts).
  guestPrivate: boolean;
  // The profile's parts turned off (admin › 프로필), comma separated:
  // sections and the fields everyone fills in.
  profileHidden: string;
  // What its parts are called here, as JSON (profileNames.ts).
  profileNames: string;
  // The channels the sign-up made, as JSON: "first" and "social".
  starters: string;
  // Which lists it began with: "own", or "" made before those.
  firstLists: string;
  // Whether a group with people of other organizations may be made a private channel.
  externalGroupsPrivate: boolean;
  // Whether a workflow's builder may let connected organizations run it.
  workflowsOutside: boolean;
  // Whether the reader looks after the workspace's apps: approves and restricts them.
  approvesApps: boolean;
  // The rows of the account types' table the reader's kind of account has no more, comma separated (accountMay.ts).
  withheld: string;
  // Who changes and who deletes what a workflow posted: its "managers", or "nobody" (messageRights.ts).
  workflowEdits: string;
  workflowDeletes: string;
  // How often one is asked before calling everyone in a large channel (askCall.ts).
  callWarning: string;
};

/** The rows of the account types' table a screen offers something by. */
export type AccountRow =
  | "create_public_channel" | "group_dm_to_private" | "create_usergroups" | "edit_usergroups" | "disable_usergroups" | "add_emoji" | "delete_emoji" | "delete_app_messages"
  | "archive_channel" | "unarchive_channel" | "remove_from_public_channel" | "remove_from_private_channel" | "manage_channel_workflows" | "edit_posting_permissions"
  | "canvas_templates" | "update_full_name" | "update_display_name" | "edit_profile_photo" | "edit_automated_messages";
export const isWithheld = (withheld: string, row: AccountRow) => withheld.split(",").includes(row);

// As a workspace begins, until its own are read.
const BEGAN: WorkspaceRules = {
  realNames: false, realNamesInMentions: false, emails: "everyone", pronouns: false, phones: false, guidelines: "", quick: "white_check_mark,eyes,raised_hands", publicFiles: true,
  statsAdminsOnly: false, workflowExport: true, answers: true, listsMade: true, startChannel: "", altReminder: "user", altPolicy: "",
  theme: null, editMinutes: -1, ownDeletes: true, guestPrivate: true, profileHidden: "", profileNames: "", starters: "", firstLists: "", externalGroupsPrivate: true, workflowsOutside: true,
  approvesApps: false, withheld: "", workflowEdits: "managers", workflowDeletes: "managers", callWarning: "always",
};
const PREFS: Partial<Record<keyof TeamPrefs, keyof WorkspaceRules>> = {
  display_real_names: "realNames",
  display_real_names_in_mentions: "realNamesInMentions",
  display_email_addresses: "emails",
  allow_display_pronouns: "pronouns",
  display_phone_numbers: "phones",
  custom_username_policy: "guidelines",
  quick_reactions: "quick",
  disallow_public_file_urls: "publicFiles",
  stats_only_admins: "statsAdminsOnly",
  workflow_export_enabled: "workflowExport",
  workflows_export_csv_enabled: "answers",
  lists_enabled: "listsMade",
  start_channel: "startChannel",
  alt_text_reminder: "altReminder",
  alt_text_policy_link: "altPolicy",
  theme: "theme",
  msg_edit_window_mins: "editMinutes",
  allow_message_deletion: "ownDeletes",
  guests_create_private_channels: "guestPrivate",
  profile_hidden: "profileHidden",
  profile_names: "profileNames",
  starter_channels: "starters",
  first_lists: "firstLists",
  external_group_to_private: "externalGroupsPrivate",
  workflows_outside: "workflowsOutside",
  approves_apps: "approvesApps",
  withheld_permissions: "withheld",
  workflow_messages_edit: "workflowEdits",
  workflow_messages_delete: "workflowDeletes",
  warn_before_at_channel: "callWarning",
};

// A workspace's, with what is said of them now.
function withSaid(rules: WorkspaceRules, prefs: Partial<TeamPrefs>): WorkspaceRules {
  const next: Record<string, unknown> = { ...rules };
  for (const [pref, rule] of Object.entries(PREFS)) {
    if (!(pref in prefs)) continue;
    const said: unknown = prefs[pref as keyof TeamPrefs];
    next[rule] = typeof BEGAN[rule] === "boolean" ? said === (pref !== "disallow_public_file_urls")
      : typeof BEGAN[rule] === "number" ? Number(said)
      : said !== null && typeof said === "object" && !Array.isArray(said) ? JSON.stringify(said) : String(said ?? "");
  }
  return next as WorkspaceRules;
}

/** Where rules are asked of: some workspaces, by their IDs, comma separated; "home", the reader's own; "*", each of
 * theirs; "" is none, which goes by each. */
export type Where = string;
export const HOME: Where = "home";
export const EVERY: Where = "*";

let kept: Record<string, WorkspaceRules> = {};
let home = "", seen: Where = EVERY;
// Those of several together, told once until one of theirs changes: what draws by them is drawn again only then.
let together = new Map<Where, WorkspaceRules>();
const watching = new Set<() => void>();
const hear = (look: () => void) => (watching.add(look), () => void watching.delete(look));
const tell = () => ((together = new Map()), watching.forEach((look) => look()));

/** Takes what team.prefs.get says of each of the reader's workspaces; of is their own. */
export function keepRules(answer: Pick<TeamPrefsAnswer, "prefs" | "places">, of = home) {
  home = of;
  kept = Object.fromEntries(Object.entries({ ...answer.places, [of]: answer.prefs }).map(([place, prefs]) => [place, withSaid(BEGAN, prefs)]));
  tell();
}

listen((event) => {
  if (event.type !== "team_pref_change" || typeof event.name !== "string" || !(event.name in PREFS)) return;
  const place = String(event.team_id ?? ""), now = kept[place];
  if (now) (kept = { ...kept, [place]: withSaid(now, { [event.name]: event.value }) }), tell();
});

/** Whether an event says one of theirs changed what it lets of its canvases and lists, which each says itself. */
export const givenRulesChanged = (event: { type: string; name?: unknown }) =>
  event.type === "team_pref_change" && /^(canvas_|lists?_|account_permissions$|rules$)/.test(String(event.name));

const words = (list: string[]) => [...new Set(list.flatMap((one) => one.split(",")))].filter(Boolean).sort().join(",");
const narrowest = (of: string[], from: string[]) => from.find((one) => of.includes(one)) ?? of[0]!;

/** The narrowest of several: what one of them keeps from the reader is kept. How things look and are called is their
 * own workspace's, the first of them. */
export function narrowed(all: WorkspaceRules[]): WorkspaceRules {
  const every = (rule: (one: WorkspaceRules) => boolean) => all.every(rule), some = (rule: (one: WorkspaceRules) => boolean) => all.some(rule);
  const minutes = all.map((one) => one.editMinutes).filter((one) => one >= 0);
  return {
    ...all[0]!,
    emails: narrowest(all.map((one) => one.emails), ["none", "members", "everyone"]),
    pronouns: every((one) => one.pronouns), phones: every((one) => one.phones), publicFiles: every((one) => one.publicFiles),
    statsAdminsOnly: some((one) => one.statsAdminsOnly), workflowExport: every((one) => one.workflowExport), answers: every((one) => one.answers),
    listsMade: every((one) => one.listsMade),
    altReminder: some((one) => one.altReminder === "always") ? "always" : all[0]!.altReminder,
    altPolicy: all.find((one) => one.altReminder === "always" && one.altPolicy)?.altPolicy ?? all[0]!.altPolicy,
    editMinutes: minutes.length > 0 ? Math.min(...minutes) : -1, ownDeletes: every((one) => one.ownDeletes),
    guestPrivate: every((one) => one.guestPrivate), profileHidden: words(all.map((one) => one.profileHidden)),
    externalGroupsPrivate: every((one) => one.externalGroupsPrivate), workflowsOutside: every((one) => one.workflowsOutside),
    approvesApps: every((one) => one.approvesApps), withheld: words(all.map((one) => one.withheld)),
    workflowEdits: narrowest(all.map((one) => one.workflowEdits), ["nobody", "managers"]), workflowDeletes: narrowest(all.map((one) => one.workflowDeletes), ["nobody", "managers"]),
    callWarning: narrowest(all.map((one) => one.callWarning), ["always", "daily", "once", "never"]),
  };
}

/** The rules of where a thing stands; none said, of the workspace before the reader (useSees). */
export function rulesOf(where: Where = seen): WorkspaceRules {
  if (where === HOME) return kept[home] ?? BEGAN;
  const known = together.get(where);
  if (known) return known;
  const named = where.split(",").filter((one) => kept[one]);
  const all = Object.keys(kept).filter((one) => named.length === 0 || named.includes(one)).sort((a, b) => Number(b === home) - Number(a === home));
  const rules = all.length === 0 ? BEGAN : all.length === 1 ? kept[all[0]!]! : narrowed(all.map((one) => kept[one]!));
  together.set(where, rules);
  return rules;
}
export const useRules = (where?: Where): WorkspaceRules => useSyncExternalStore(hear, () => rulesOf(where));

/** Those of the reader's workspaces whose rules are so, by their IDs. */
export function usePlacesWhere(so: (rules: WorkspaceRules) => boolean): string[] {
  const those = useSyncExternalStore(hear, () => Object.keys(kept).filter((one) => so(kept[one]!)).join(","));
  return those.split(",").filter(Boolean);
}

/** Whether the rules are so in one of the reader's workspaces, by its ID, or in any of them, said of none: until theirs
 * are read, as a workspace begins, so that nothing it offers comes in late among the rest. */
export function useSoIn(so: (rules: WorkspaceRules) => boolean): (place?: string) => boolean {
  const not = useSyncExternalStore(hear, () => {
    const all = Object.keys(kept), those = all.filter((one) => !so(kept[one]!));
    return (all.length > 0 ? those.length === all.length : !so(BEGAN)) ? EVERY : those.join(",");
  });
  return (place) => not !== EVERY && (place === undefined || !not.split(",").includes(place));
}

/** Which workspace is before the reader, "" for none of its own: what is asked of nowhere goes by it from then. */
export function useSees(place: string) {
  useLayoutEffect(() => {
    if (seen === (place || EVERY)) return;
    seen = place || EVERY;
    tell();
  }, [place]);
}

export const usePlaceSeen = (): string => useSyncExternalStore(hear, () => (seen === EVERY ? "" : seen));

/** What a call that makes something of no conversation says of where it is made: the workspace before the reader, where
 * there is one. */
export const madeHere = (): { team_id?: string } => (seen !== EVERY && Object.keys(kept).length > 1 ? { team_id: seen } : {});
