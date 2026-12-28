// What a reader marks unread, and how far they read each thread, told to the
// server as they see it: only ever on — but for one marked unread, which waits
// from there on until it is opened again, as a conversation does (useReading.ts).
import { tellRead, tellUnread } from "./leftMarks";
import { broadcast } from "./liveBus";
import { isNews } from "./quietLines";

type Said = { ts: string; user: string; subtype?: string };

/** The message a press on one marks unread from: itself, or, of what is no
 * news to the reader (their own words), the last before it that is — where none
 * is, itself, what comes after it being all there is to wait. */
export function unreadFrom(messages: Said[], ts: string, me: string | undefined): string {
  const pressed = messages.find((one) => one.ts === ts);
  if (!pressed || isNews(pressed, me)) return ts;
  return messages.filter((one) => Number(one.ts) < Number(ts) && isNews(one, me)).at(-1)?.ts ?? ts;
}

/** The time just before a message's: read up to there, it waits. */
export function justBefore(ts: string): string {
  const [seconds, micros = "0"] = ts.split(".");
  const before = BigInt(seconds) * 1_000_000n + BigInt(micros.padEnd(6, "0")) - 1n;
  return `${before / 1_000_000n}.${String(before % 1_000_000n).padStart(6, "0")}`;
}

// Threads marked unread and not opened since; and how far each was read here.
const held = new Set<string>();
const read = new Map<string, string>();
const keyOf = (channel: string, thread: string) => `${channel}|${thread}`;

/** A thread opened anew: what was marked unread in it is read again. */
export function threadOpened(channel: string, thread: string) {
  held.delete(keyOf(channel, thread));
  read.delete(keyOf(channel, thread));
}

/** A thread's newest reply, seen; whether the server heard, where it was told. */
export async function threadSeen(channel: string, thread: string, ts: string): Promise<boolean> {
  const key = keyOf(channel, thread);
  if (held.has(key)) return true;
  broadcast({ type: "thread_seen", channel, thread_ts: thread, ts });
  if (Number(ts) <= Number(read.get(key) ?? 0)) return true;
  read.set(key, ts);
  const told = await tellRead(channel, ts, thread);
  // Refused: told again as the next one is seen.
  if (!told.ok && read.get(key) === ts) read.delete(key);
  return told.ok;
}

/** A thread waits from a reply on, until it is opened again; waits: whether anything another wrote is there to — as far
 * as those of its replies here tell, where the server isn't reached. */
export async function threadWaits(channel: string, thread: string, ts: string, replies: Said[], me: string | undefined): Promise<{ ok: boolean; error?: string; waits: boolean }> {
  const key = keyOf(channel, thread);
  held.add(key);
  const told = await tellUnread(channel, ts, replies.at(-1)?.ts, thread);
  const waits = told.ok && (told.left ? replies.some((one) => Number(one.ts) >= Number(ts) && isNews(one, me)) : told.waits === true);
  if (waits) broadcast({ type: "thread_waits", channel, thread_ts: thread, ts: justBefore(ts) });
  else held.delete(key);
  return { ok: told.ok, error: told.ok ? undefined : told.error, waits };
}
