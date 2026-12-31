// What the channels named in messages are called, by their IDs: the ones the
// workspace's reading brought, kept as they change; one it did not bring —
// made since, another workspace's — is asked for once as it comes up. One
// the reader may not see has no name here, and reads as a private channel
// wherever it is named, never by its ID.
import { useEffect, useSyncExternalStore } from "react";

import { callMethod } from "./api";
import type { RawChannel } from "./raw";
import { words } from "./words";

// null is one the server said isn't the reader's to see.
let names: Record<string, string | null> = {};
const asked = new Set<string>();
const heard = new Set<() => void>();

function put(next: Record<string, string | null>) {
  if (Object.entries(next).every(([id, name]) => names[id] === name)) return;
  names = { ...names, ...next };
  for (const tell of heard) tell();
}

// Those of the workspace's last reading, so one gone from it is known to be.
let here = new Set<string>();

// The private channels of the workspace's last reading, and those shared with
// another organization: each has its mark wherever it is named (channelMark.tsx).
let locked = new Set<string>();
let shared = new Set<string>();
// Those of them another organization keeps, here as a copy of theirs: archiving
// one stays here (ArchiveAsk.tsx).
let copies = new Set<string>();
// Those of them that lets nobody more of this organization's in: said where a
// channel is picked for someone to come into (joinChoice).
let fixed = new Set<string>();
// Those of them the reader is alone in, and the archived ones: what leaving one
// asks of (LeaveAsk.tsx).
let alone = new Set<string>();
let archived = new Set<string>();
// How many are in each channel, as the reading and what changed since say.
let members: Record<string, number | undefined> = {};
// The workspaces each channel is in, by their IDs ("*" for one of the whole
// organization's): a direct message is in none.
let placed: Record<string, string> = {};
// The conversations the reader is in.
let joined = new Set<string>();

// Of the reader's channels that share a name, each of a workspace of its own: that workspace's name, by the channel's ID.
let alike: Record<string, string> = {};

const same = (one: Set<string>, other: Set<string>) => one.size === other.size && [...one].every((id) => other.has(id));

const placedAs = (one: Pick<RawChannel, "internal_team_ids" | "context_team_id" | "is_org_shared">) =>
  one.internal_team_ids?.length ? one.internal_team_ids.join(",") : one.is_org_shared ? "*" : (one.context_team_id ?? "");

/** Keeps what the workspace's channels are called and which are private, as
 * they are read and as they change; one that is no longer the reader's to
 * see loses its name. */
export function keepChannelNames(channels: Pick<RawChannel, "id" | "name" | "is_private" | "is_im" | "is_mpim" | "is_member" | "is_archived" | "num_members" | "is_ext_shared" | "conversation_host_id" | "nobody_more_by_host" | "internal_team_ids" | "context_team_id" | "is_org_shared">[]) {
  const now = new Set(channels.map((one) => one.id));
  const next: Record<string, string | null> = {};
  for (const id of here) if (!now.has(id)) next[id] = null;
  for (const one of channels) if (one.name) next[one.id] = one.name;
  const others = now.size !== here.size || [...now].some((id) => !here.has(id));
  here = now;
  const closed = new Set(channels.filter((one) => one.is_private && !one.is_im && !one.is_mpim).map((one) => one.id));
  alone = new Set(channels.filter((one) => closed.has(one.id) && one.is_member && one.num_members === 1).map((one) => one.id));
  const shut = archived;
  archived = new Set(channels.filter((one) => one.is_archived).map((one) => one.id));
  members = Object.fromEntries(channels.map((one) => [one.id, one.num_members]));
  const were = joined;
  joined = new Set(channels.filter((one) => one.is_member).map((one) => one.id));
  copies = new Set(channels.filter((one) => one.conversation_host_id).map((one) => one.id));
  fixed = new Set(channels.filter((one) => one.nobody_more_by_host).map((one) => one.id));
  const outside = new Set(channels.filter((one) => one.is_ext_shared && !one.is_im && !one.is_mpim).map((one) => one.id));
  const stood = placed;
  placed = Object.fromEntries(channels.map((one) => [one.id, one.is_im || one.is_mpim ? "" : placedAs(one)]));
  const moved = channels.some((one) => stood[one.id] !== placed[one.id]);
  if (others || moved || !same(archived, shut) || !same(joined, were) || !same(closed, locked) || !same(outside, shared)) {
    locked = closed;
    shared = outside;
    for (const tell of heard) tell();
  }
  put(next);
}

/** Whether a channel is private and what it is called, as the workspace's
 * last reading has them, where no hook runs (a window asking first). */
export const channelLockedNow = (id: string) => locked.has(id);
export const channelAloneNow = (id: string) => alone.has(id);
export const channelArchivedNow = (id: string) => archived.has(id);
export const channelCopiedNow = (id: string) => copies.has(id);
export const channelFixedNow = (id: string) => fixed.has(id);
export const channelNameNow = (id: string): string | undefined => names[id] ?? undefined;
/** What a channel is called and how many are in it, where both are known. */
export function channelKnownNow(id: string): { name: string; members: number } | undefined {
  const name = names[id], count = members[id];
  return name && count !== undefined ? { name, members: count } : undefined;
}

/** Keeps the workspaces' names of the channels that share theirs with another (sidebar.ts), which every list that names
 * one says after it. */
export function keepAlike(next: Record<string, string>) {
  const ids = Object.keys(next);
  if (ids.length === Object.keys(alike).length && ids.every((id) => alike[id] === next[id])) return;
  alike = next;
  for (const tell of heard) tell();
}
export const useAlikePlace = (id: string): string | undefined => useSyncExternalStore(hear, () => alike[id]);

/** Whether an ID is a direct or group direct message's, not a channel's. A group's begins with G; so does that of a
 * private channel brought over from an older workspace, which the reading tells apart. */
export const isDirect = (id: string): boolean => id.startsWith("D") || (id.startsWith("G") && here.has(id) && !locked.has(id));

/** Whether a channel is private, drawn again as that changes: as the
 * workspace's reading has it, else as the caller knows it (one just made). */
export function useChannelLocked(id: string, known = false): boolean {
  const kept = useSyncExternalStore(hear, () => (here.has(id) ? locked.has(id) : undefined));
  return kept ?? known;
}

/** The same of whether it is archived. */
export const useChannelArchived = (id: string): boolean => useSyncExternalStore(hear, () => archived.has(id));

/** The same of whether it is shared with another organization. */
export function useChannelShared(id: string, known = false): boolean {
  const kept = useSyncExternalStore(hear, () => (here.has(id) ? shared.has(id) : undefined));
  return kept ?? known;
}

function ask(id: string) {
  if (asked.has(id) || names[id] !== undefined) return;
  asked.add(id);
  void callMethod("conversations.info", { channel: id }).then((answer) => {
    if (answer.ok) put({ [id]: answer.channel.name || null });
    else if (answer.error === "channel_not_found") put({ [id]: null });
    // Not read: asked again as it next comes up.
    else asked.delete(id);
  });
}

const hear = (tell: () => void) => (heard.add(tell), () => void heard.delete(tell));

/** Whether a conversation is one the reader has, or a channel they may go to, by the workspace's last reading. */
export const useOpensHere = (id: string) => useSyncExternalStore(hear, () => here.has(id));

/** Whether the reader is in a conversation, by the same reading. */
export const useJoined = (id: string) => useSyncExternalStore(hear, () => joined.has(id));

/** The workspaces a channel is in, "*" for each of the organization's: undefined for one the reading didn't bring. */
export const useChannelPlaced = (id: string): string | undefined => useSyncExternalStore(hear, () => placed[id]);

export const channelPlacedNow = (id: string): string | undefined => placed[id];

/** Draws again as any of them changes. */
export const useChannelNames = () => useSyncExternalStore(hear, () => names);

/** What a channel is called: its name, null for one the reader doesn't see,
 * undefined until it is known. */
export function useChannelName(id: string): string | null | undefined {
  useEffect(() => { if (id) ask(id); }, [id]);
  return useSyncExternalStore(hear, () => names[id]);
}

/** A channel as plain words name it, where no hook runs: "#name", the name
 * the message kept until its own is known, or a private channel. */
export function channelWords(id: string, kept?: string): string {
  ask(id);
  const name = names[id] === undefined ? kept : names[id];
  return name ? `#${name}` : names[id] === null ? words()("privateChannelMark") : "#";
}
