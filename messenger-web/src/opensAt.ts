// Where the messenger opens with no address saying — where the reader was in
// it last —, the places opened lately, for ⌘K's list, and where the reader
// goes when the open conversation goes away.
import { useEffect, useRef } from "react";

import type { Channel, Conversation, Group, Person } from "./Frame";
import { keptPage, type PageState } from "./Pages";
import { keep, keptJSON } from "./kept";
import { nameOrder } from "./nameOrder";
import { keepRecent, readRecent } from "./QuickSearch";
import type { RawChannel } from "./raw";
import { placesOf } from "./sidebar";
import { rulesOf } from "./workspaceRules";

/** The general channel — the first workspace's (home), when the reader is in
 * several —; on this browser's first time there, the channel its
 * administrators chose for new members (admin › settings › default
 * channels). One in no general channel — a guest, let into some channels
 * alone — opens at the first of theirs, as the sidebar lists them, never at
 * nothing. */
function firstChannel(all: RawChannel[], home: string): RawChannel | undefined {
  const generals = all.filter((channel) => channel.is_general && channel.is_member);
  const general = generals.find((channel) => channel.context_team_id === home) ?? generals[0];
  const started = `messenger.started.${home}`;
  const start = localStorage.getItem(started) ? undefined : all.find((channel) => channel.id === rulesOf(home).startChannel && channel.is_member);
  localStorage.setItem(started, "1");
  return start ?? general ?? theirs(all, home);
}

// Where the reader was last, in this browser: the conversation, and the tab it was read on, or the activity over it —
// of all their workspaces (under ""), and of each, for one the sidebar keeps to.
type Last = { at?: string; tab?: "dms" | "activity" };
const LAST = "last-at";
const everyLast = () => keptJSON<Record<string, Last>>(LAST, {});
/** Where they were last in a workspace, "" for wherever it was. */
export const lastPlace = (place: string): Last => everyLast()[place] ?? {};

/** Keeps where the reader is now as where they were last. */
export function useLastPlace(channel: RawChannel | undefined, tab: Last["tab"]) {
  const at = channel?.id, places = channel ? placesOf(channel).join(" ") : "";
  useEffect(() => {
    if (at) keep(LAST, JSON.stringify({ ...everyLast(), ...Object.fromEntries(["", ...places.split(" ")].map((place) => [place, { at, tab }])) }));
  }, [at, places, tab]);
}

/** The conversation the messenger opens at: the one they were in last, while they are in it and it goes on, else the
 * workspace's first. */
export function firstPlace(all: RawChannel[], home: string, place: string): RawChannel | undefined {
  const { at } = lastPlace(place);
  const last = at ? all.find((channel) => channel.id === at) : undefined;
  if (last && !last.is_archived && (last.is_im || last.is_mpim ? last.is_open !== false : last.is_member)) return last;
  return firstChannel(all, home);
}

/** A channel as it stands now, to be opened: how many are in it, its topic, the reader in it or not, and whether it goes on. */
export function asItStands(place: Conversation, raw: RawChannel | undefined): Conversation {
  if (place.kind !== "channel") return place;
  const member = raw ? Boolean(raw.is_member) : place.member !== false;
  return { ...place, members: raw?.num_members ?? place.members, member, topic: raw?.topic?.value, archived: raw?.is_archived, frozen: raw?.is_frozen || raw?.is_archived_by_host };
}

/** The first channel the reader is in, by name as the sidebar sorts them —
 * the first workspace's (home) before another's. */
function theirs(all: RawChannel[], home: string): RawChannel | undefined {
  const mine = all.filter((channel) => channel.is_member && !channel.is_im && !channel.is_mpim && !channel.is_archived && channel.name);
  const order = nameOrder(document.documentElement.lang || navigator.language);
  const sorted = mine.sort((a, b) => order(a.name ?? "", b.name ?? ""));
  return sorted.find((channel) => channel.context_team_id === home) ?? sorted[0];
}

/** Keeps the conversation (a person's for a direct message) or the page open
 * now among those opened lately; the conversation open before this one, for
 * wayOn. */
export function useRecentPlaces(current: Conversation | null, page: PageState | null) {
  const before = useRef<Conversation | null>(null);
  const now = useRef<Conversation | null>(null);
  useEffect(() => {
    if (current) keepRecent({ kind: "conversation", id: current.kind === "dm" ? current.person.id : current.id });
    if (now.current && now.current.id !== current?.id) before.current = now.current;
    now.current = current;
  }, [current?.id]);
  useEffect(() => {
    const kept = keptPage(page);
    if (kept) keepRecent({ kind: "page", page: kept.kind });
  }, [page?.kind]);
  return before;
}

/** Where the reader goes from the open conversation as it goes away —
 * left, archived or closed —: the one open before it, while it is still on the sidebar, ready to
 * open at once; with none since the messenger opened, the one they were in last of all; else the
 * sidebar's first channel. */
export function wayOn(before: Conversation | null, leaving: string | undefined, lists: { channels: Channel[]; talks: Person[]; groups: Group[] }): Conversation | undefined {
  const lately = readRecent().flatMap((one) => (one.kind === "conversation" ? [one.id] : []));
  for (const id of [...(before ? [before.kind === "dm" ? before.person.id : before.id] : []), ...lately]) {
    const there = onSidebar(id, lists);
    if (there && there.id !== leaving) return there;
  }
  const first = lists.channels.find((channel) => channel.id !== leaving);
  return first && { kind: "channel", id: first.id, name: first.name, members: 0 };
}

/** A conversation the sidebar shows, by its ID — a direct message's by its person's. */
function onSidebar(id: string, lists: { channels: Channel[]; talks: Person[]; groups: Group[] }): Conversation | undefined {
  const channel = lists.channels.find((one) => one.id === id);
  if (channel) return { kind: "channel", id, name: channel.name, members: 0 };
  const group = lists.groups.find((one) => one.id === id && !one.hidden);
  if (group) return { kind: "group", id, people: group.people, name: group.name };
  const person = lists.talks.find((one) => one.id === id && !one.hidden && one.conversation);
  return person && { kind: "dm", id: person.conversation!, person };
}
