// A direct message, or a group of them, that goes by another ID now: someone on another server opened the same one at the
// same time, and both servers go by theirs. The live line tells of it (channel_id_changed); what was missed while the line was
// down is found as the conversations are read again, and told to the screens here alone.
import type { Dispatch, SetStateAction } from "react";

import { callMethod } from "./api";
import type { Conversation } from "./Frame";
import { broadcast, useLive } from "./liveBus";
import type { RawChannel } from "./raw";

// The ID each went by as the screens first had it, by the one it goes by now; and the one it goes by now, by those before.
const first = new Map<string, string>();
const later = new Map<string, string>();
/** What a conversation's box and panes are drawn by: one and the same as its ID changes, so what is written in them, the caret
 * and a word half put together stay as they are. */
export const drawnBy = (id: string) => first.get(id) ?? id;
/** The ID a conversation goes by now, asked by any it went by: a screen not drawn anew yet, and an answer asked for before,
 * have the one from before. */
export const goesBy = (id: string) => later.get(id) ?? id;
/** Whether two IDs are one conversation's. */
export const isSame = (one: string | undefined, other: string | undefined) => one === other || (one !== undefined && other !== undefined && drawnBy(one) === drawnBy(other));

function heard(from: string, to: string) {
  first.set(to, drawnBy(from));
  for (const [before, now] of later) if (now === from) later.set(before, to);
  later.set(from, to);
  later.delete(to);
}

// A place is a conversation and a thread of it, "channel|thread", and what else is written after them.
const placed = (place: string, by: (id: string) => string) => (place.includes("|") ? `${by(place.slice(0, place.indexOf("|")))}${place.slice(place.indexOf("|"))}` : place);
/** A place by the ID its conversation goes by now: what is kept on this device and put on the server. */
export const placeNow = (place: string) => placed(place, goesBy);
/** A place, one and the same whichever ID it is told by: what this page alone keeps of it. */
export const onePlace = (place: string) => placed(place, drawnBy);
/** What was kept by an ID its conversation goes by no more is kept by the one it goes by now, over what was written there
 * before it: typed as that changed, it is of the same box. */
export function settle<Kept extends { at: number }>(all: Record<string, Kept>): void {
  for (const [place, held] of Object.entries(all)) {
    const now = placeNow(place);
    if (now === place) continue;
    delete all[place];
    if (!(all[now] && all[now].at > held.at)) all[now] = held;
  }
}
/** What this page keeps by places, the same as their conversations go by another ID. */
export class ByPlace<Of> extends Map<string, Of> {
  get = (place: string) => super.get(onePlace(place));
  has = (place: string) => super.has(onePlace(place));
  set = (place: string, of: Of) => super.set(onePlace(place), of);
  delete = (place: string) => super.delete(onePlace(place));
}

/** The conversation open here goes by its new ID, its drafts with it, and what the screens know by the one it had is read
 * again; the split view goes by the other itself (splitView.ts). */
export function useRenumbered(
  patch: (id: string, how: (channel: RawChannel) => RawChannel) => void, setCurrent: Dispatch<SetStateAction<Conversation | null>>,
  moveDrafts: () => void, reload: () => void,
) {
  useLive((event) => {
    if (event.type !== "channel_id_changed") return;
    const from = String(event.old_channel_id), to = String(event.new_channel_id);
    heard(from, to);
    patch(from, (old) => ({ ...old, id: to }));
    setCurrent((now) => (now?.id === from ? { ...now, id: to } : now));
    moveDrafts();
    reload();
  });
}

/** The server says a conversation asked of by an ID goes by this one: heard of here only now, the screens are told; whether
 * it was. Said late, of one it goes by no more, it is nothing new. */
export function saidToBe(id: string, now: string): boolean {
  if (!id || !now || goesBy(now) === goesBy(id)) return false;
  broadcast({ type: "channel_id_changed", old_channel_id: goesBy(id), new_channel_id: now });
  return true;
}

/** Asks which ID a conversation goes by; whether it is another than the one known here. */
export async function askRenumbered(id: string): Promise<boolean> {
  const answer = await callMethod("conversations.info", { channel: id });
  return answer.ok && saidToBe(id, answer.channel.id);
}

/** Tells of each known before that isn't there as they are read again and goes by another ID now. */
export async function findRenumbered(before: RawChannel[], read: RawChannel[]) {
  const there = new Set(read.map((channel) => channel.id));
  for (const { id } of before.filter((channel) => (channel.is_im || channel.is_mpim) && !there.has(channel.id))) await askRenumbered(id);
}
