// What was said to the reader alone ("나에게만 표시"): the messenger's word on
// what they typed, an app's to them. Each is kept with the conversation it was
// said in, or the thread there, and shown among its messages as they are read —
// there alone, whichever conversation is open when it comes, and still there on
// coming back. Kept in this page's memory, never on the server: gone once the
// page is loaded anew.
import { useSyncExternalStore } from "react";

import { keptPage } from "./keptPages";
import type { ShownMessage } from "./Message";

type Alone = { message: ShownMessage; thread?: string; place: number };

// The most kept of one conversation.
const MOST = 50;

const NONE: Alone[] = [];
const kept = new Map<string, Alone[]>();
const watching = new Set<() => void>();

function put(channel: string, lines: Alone[]) {
  kept.set(channel, lines);
  for (const look of watching) look();
}

/** Keeps a line where it was said; one drawn anew, in its own place. */
export function keepAlone(channel: string, message: ShownMessage, thread?: string) {
  const before = kept.get(channel) ?? NONE;
  if (before.some((one) => one.message.ts === message.ts)) return put(channel, before.map((one) => (one.message.ts === message.ts ? { ...one, message } : one)));
  // After the newest message there, were it a little behind the server's clock (remind.ts).
  const place = Math.max(Number(message.ts), thread ? 0 : Number(keptPage(channel).at(-1)?.ts ?? 0));
  put(channel, [...before, { message, thread, place }].slice(-MOST));
}

/** Takes a line away, wherever it is. */
export function dropAlone(ts: string) {
  for (const [channel, lines] of kept) if (lines.some((one) => one.message.ts === ts)) put(channel, lines.filter((one) => one.message.ts !== ts));
}

/** Whether a line is the messenger's word on what the reader just sent there — nobody else to read it, someone named who
 * isn't in it (AloneNote.tsx, OutsideNote.tsx) —, which stands with that message and is no message come to them. */
export const saidOfOwn = ({ note }: ShownMessage): boolean => note?.kind === "alone" || note?.kind === "outside" || note?.kind === "outsideApp";

/** What is kept of a conversation. */
export function useAlone(channel: string): Alone[] {
  return useSyncExternalStore(hear, () => kept.get(channel) ?? NONE);
}
function hear(look: () => void) {
  watching.add(look);
  return () => void watching.delete(look);
}

/** A conversation's messages, or a thread's replies, with what was said to the reader alone among them where it came:
 * start is whether the list begins at its first, behind whether newer ones are left to read, whose lines wait for those. */
export function withAlone(list: ShownMessage[], alone: Alone[], o: { thread?: string; start: boolean; behind: boolean }): ShownMessage[] {
  if (list.length === 0 && !o.start) return list;
  const from = o.start ? 0 : Number(list[0]!.ts), to = o.behind ? Number(list.at(-1)?.ts ?? 0) : Infinity;
  const lines = alone.filter((one) => one.thread === o.thread && one.place >= from && one.place <= to);
  if (lines.length === 0) return list;
  const shown = list.map((message) => ({ message, place: Number(message.ts) }));
  return [...shown, ...lines].sort((a, b) => a.place - b.place).map((one) => one.message);
}
