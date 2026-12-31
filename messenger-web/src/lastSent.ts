// The messages ⌘Z in an empty box unsends (Unsend.tsx): the reader's last one in
// each conversation, noted from the press on — one with files as it goes
// (sendFiles.ts).
import type { ShownFile } from "./MessageFiles";
import { drawnBy } from "./renumbered";
import type { SentFile } from "./unansweredSends";

/** A message the reader sent from a box, kept to unsend it from the press on:
 * its words and files, when, and its ts once the server has taken it — null
 * where it wasn't taken. */
export type Sent = { channel: string; text: string; blocks?: string; files?: SentFile[]; shown?: ShownFile[]; at: number; ts: Promise<string | null> };

/** How long after sending a message may be unsent (five minutes). */
export const UNSEND_WINDOW_MS = 5 * 60 * 1000;

// By their conversations (drawnBy).
const last = new Map<string, Sent>();

/** The message ⌘Z unsends in a conversation: the reader's last one there, sent a few minutes ago at most. */
export function unsendable(channel: string): Sent | undefined {
  for (const [at, sent] of last) if (Date.now() - sent.at > UNSEND_WINDOW_MS) last.delete(at);
  return last.get(drawnBy(channel));
}

/** A message no longer there to unsend. */
export function letSentGo(sent: Sent) {
  const channel = drawnBy(sent.channel);
  if (last.get(channel) === sent) last.delete(channel);
}

/** Notes a message the reader is sending from a box as the one ⌘Z unsends
 * there, as it goes; what it gives back is told the message's ts as the server
 * takes it, or null where it doesn't — then nothing is left to unsend. */
export function noteSending(sent: Omit<Sent, "ts">): (ts: string | null) => void {
  let settle: (ts: string | null) => void = () => undefined;
  const one: Sent = { ...sent, ts: new Promise((resolve) => (settle = resolve)) };
  last.set(drawnBy(sent.channel), one);
  let told = false;
  return (ts) => {
    if (told) return;
    told = true;
    settle(ts);
    if (ts === null) letSentGo(one);
  };
}
