// A direct message, or a group of them, that goes by another ID now: someone on another server opened the same one at the
// same time, and both servers go by theirs. The live line tells of it (channel_id_changed); what was missed while the line was
// down is found as the conversations are read again, and told to the screens here alone.
import type { Dispatch, SetStateAction } from "react";

import { callMethod } from "./api";
import type { Conversation } from "./Frame";
import { broadcast, useLive } from "./liveBus";
import type { RawChannel } from "./raw";

// The ID each went by as the screens first had it, by the one it goes by now.
const first = new Map<string, string>();
/** What a conversation's box and panes are drawn by: one and the same as its ID changes, so what is written in them, the caret
 * and a word half put together stay as they are. */
export const drawnBy = (id: string) => first.get(id) ?? id;

/** The conversation open here goes by its new ID, its drafts with it, and what the screens know by the one it had is read
 * again; the split view goes by the other itself (splitView.ts). */
export function useRenumbered(
  patch: (id: string, how: (channel: RawChannel) => RawChannel) => void, setCurrent: Dispatch<SetStateAction<Conversation | null>>,
  moveDrafts: (from: string, to: string) => void, reload: () => void,
) {
  useLive((event) => {
    if (event.type !== "channel_id_changed") return;
    const from = String(event.old_channel_id), to = String(event.new_channel_id);
    first.set(to, drawnBy(from));
    patch(from, (old) => ({ ...old, id: to }));
    setCurrent((now) => (now?.id === from ? { ...now, id: to } : now));
    moveDrafts(from, to);
    reload();
  });
}

/** Tells of each known before that isn't there as they are read again and goes by another ID now. */
export async function findRenumbered(before: RawChannel[], read: RawChannel[]) {
  const there = new Set(read.map((channel) => channel.id));
  for (const { id } of before.filter((channel) => (channel.is_im || channel.is_mpim) && !there.has(channel.id))) {
    const answer = await callMethod("conversations.info", { channel: id });
    if (answer.ok && answer.channel.id !== id) broadcast({ type: "channel_id_changed", old_channel_id: id, new_channel_id: answer.channel.id });
  }
}
