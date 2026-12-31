// Whether the server is reached. Each call says, as its answer comes or none
// does (api.ts), and the live line listens to that beside what it hears itself
// (live.ts) and tells the screens how it stands: a box says that nothing can be
// sent for now, and what was done meanwhile goes to the server as it is back.
import { useSyncExternalStore } from "react";

/** How the live line stands: up; down, being opened again (again), or, tried so often, stopped on the way (liveStopped.ts);
 * or down with a server that says nothing (away). */
export type Line = "up" | "again" | "stopped" | "away";

let line: Line = "up";
const watching = new Set<() => void>();

/** Says how the line stands, once it was up. */
export function setLine(now: Line) {
  if (line === now) return;
  line = now;
  for (const look of [...watching]) look();
}

/** How the line stands now. */
export const lineNow = (): Line => line;

/** The same, as a screen shows it. */
export function useLine(): Line {
  return useSyncExternalStore((look) => (watching.add(look), () => void watching.delete(look)), lineNow);
}

/** A call was answered, or wasn't; or someone would send something with the line down (wanted). */
export type Reach = "answered" | "unanswered" | "wanted";
const hearing = new Set<(what: Reach) => void>();

/** Hears how the server is reached; answers how to stop. */
export function onReach(hear: (what: Reach) => void): () => void {
  hearing.add(hear);
  return () => void hearing.delete(hear);
}

// The server's clock less this device's, as its last hello said; and until when everything was heard that it sent.
let ahead: number | null = null;
let heardAt = 0;
// What it takes a word to come, at most, and what it is short of that by.
const ON_ITS_WAY = 1_000;

/** Notes that the line said something just now; now: what time it is there, where that says so. */
export function noteHeard(now?: number) {
  heardAt = Date.now();
  if (now) ahead = now - heardAt;
}

/** What time it is by the server's clock (ms), which its messages are timed by; this device's own till it said so. */
export const serverNow = (): number => Date.now() + (ahead ?? 0);

/** Until when everything that was sent here was heard, by the server's clock, as a message's time is written; null where it never said its own. */
export const heardThrough = (): string | null => (ahead === null ? null : `${((heardAt + ahead + ON_ITS_WAY) / 1000).toFixed(3)}000`);

let answeredAt = 0;

/** Notes what became of a call, or that one is wanted. */
export function noteReach(what: Reach) {
  if (what === "answered") answeredAt = Date.now();
  for (const hear of [...hearing]) hear(what);
}

/** When the server last answered a call, 0 for never. */
export const lastAnswered = (): number => answeredAt;

// The calls on their way, since when.
const going = new Map<AbortController, number>();

/** A call setting out: what ends it if it is given up, and that it is over. */
export function setOut(): { signal: AbortSignal; over: () => void } {
  const call = new AbortController();
  going.set(call, Date.now());
  return { signal: call.signal, over: () => void going.delete(call) };
}

/** Gives up the calls that set out by then, the server having said nothing since: a browser waits minutes for an answer
 * on a connection that is gone, and until then what was done would look done. Each hears that no answer came. */
export function giveUp(by: number) {
  for (const [call, since] of [...going]) if (since <= by) call.abort();
}
