// What stands in the place beside what is open: a profile, a group or a
// workflow, a file's details, what a search found here, the keyboard shortcuts,
// a thread, an app's thing. One at a time, and the one asked for last is before
// the others: closed, the one it came over is there again.
import { useLayoutEffect, useSyncExternalStore, type ReactNode } from "react";

import { useKeysBack } from "./paneKeys";
import { useLayer } from "./phone";

let turns: readonly string[] = [];
const watching = new Set<() => void>();
function put(next: readonly string[]) {
  turns = next;
  for (const look of watching) look();
}
const without = (name: string) => turns.filter((one) => one !== name);
const hear = (look: () => void) => (watching.add(look), () => void watching.delete(look));

/** One that may be open behind another is asked for again: it comes before it. */
export const askedAgain = (name: string) => void (turns.includes(name) && turns.at(-1) !== name && put([...without(name), name]));

/** Has one of them take its turn as it opens, and as it opens for another (at; undefined while it is closed). Closed, the
 * keys it had go back to what it was opened from — a thread's to its message (paneKeys.ts). */
export function useTurn(name: string, at: string | undefined) {
  const thread = name === "thread" && at ? { ts: at, within: ".m-view" } : undefined;
  useKeysBack(at, thread && "thread", thread);
  useLayoutEffect(() => {
    if (at === undefined) return;
    put([...without(name), name]);
    return () => put(without(name));
  }, [name, at]);
}

// One that opened this moment hasn't taken its turn yet: it is the last.
const turnOf = (name: string, now: readonly string[]) => (now.includes(name) ? now.indexOf(name) : now.length);

/** Whether an open one stands before the others. */
export function useBefore(name: string): boolean {
  const now = useSyncExternalStore(hear, () => turns);
  return turnOf(name, now) >= now.length - 1;
}

/** One of the panes the conversation's own screen puts there. at: what it is of; again: opens it as it is, once it is closed. */
export type BesidePane = { name: string; pane: ReactNode; at?: string; close: () => void; again?: () => void };

/** The one before the others among some, always the same ones, undefined while none is open. */
export function useBesidePane(panes: readonly BesidePane[]): BesidePane | undefined {
  for (const one of panes) {
    useTurn(one.name, one.pane ? (one.at ?? "") : undefined);
    // Each is a step back of its own, where one thing is shown at a time.
    useLayer(Boolean(one.pane), one.close);
  }
  const now = useSyncExternalStore(hear, () => turns);
  return panes.filter((one) => one.pane).reduce<BesidePane | undefined>((before, one) => (before && turnOf(before.name, now) > turnOf(one.name, now) ? before : one), undefined);
}
