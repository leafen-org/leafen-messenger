// Where the reader is in the conversations and threads they scrolled up in: the message at
// the top of the list, and how far from the top it stands. Kept as they
// scroll, in this page's memory, so a conversation gone back to with nothing
// new in it shows where they were (useListPlace.ts, useReadStart.ts); one left
// at its end has none. It comes back too with a tab that rested in the Leafen
// app's window (shared-web tabRest.ts).
import { onTabRests, takeTabSeen } from "@leafen/shared-web/tabRest";

import { rowWith } from "./messageRows";

/** newest: the newest message there was, but for those that came below and weren't seen; "" where newer ones were left to read. */
export type ListPlace = { ts: string; top: number; newest: string };

/** A message the list goes to: at its middle, or at its top (top), a day's first under that day's name (day). near: the
 * conversation it was asked of, which has it no more — the list stands where it was. */
export type Jump = { ts: string; n: number; top?: boolean; day?: boolean; near?: string };

const PLACES = "leafen.messenger.places";
// How many conversations' places are kept.
const CONVERSATIONS = 60;

const places = new Map<string, ListPlace>(takeTabSeen<[string, ListPlace][]>(PLACES) ?? []);
onTabRests(() => (places.size > 0 ? { [PLACES]: JSON.stringify([...places]) } : null));

const rowsOf = (list: HTMLElement) => list.querySelectorAll<HTMLElement>('[role="listitem"][data-ts]');

/** The row that shows a message — with others, where a line says them together —, or, near, the one after it, else the last. */
export function rowOf(list: Element | null, ts: string, near = false): HTMLElement | null | undefined {
  const own = list?.querySelector<HTMLElement>(rowWith(ts));
  if (own || !near || !(list instanceof HTMLElement)) return own;
  const rows = [...rowsOf(list)];
  return rows.find((row) => Number(row.dataset.ts) > Number(ts)) ?? rows.at(-1);
}

/** The first message in sight in a list; none in an empty one. */
export function firstInSight(list: HTMLElement): HTMLElement | undefined {
  const rows = rowsOf(list), top = list.getBoundingClientRect().top;
  // They stand one under another: halved, not gone through, as this is asked at each scroll.
  let from = 0, to = rows.length;
  while (from < to) {
    const half = (from + to) >> 1;
    if (rows[half]!.getBoundingClientRect().bottom > top) to = half;
    else from = half + 1;
  }
  return rows[from];
}

/** Keeps where the reader is now in a conversation's list; newest: none where it is as it was. */
export function keepPlace(conversation: string, list: HTMLElement, newest?: string) {
  const row = firstInSight(list);
  if (!row) return;
  const place = { ts: row.dataset.ts!, top: row.getBoundingClientRect().top - list.getBoundingClientRect().top, newest: newest ?? places.get(conversation)?.newest ?? "" };
  // The one kept now is the last to go.
  places.delete(conversation);
  places.set(conversation, place);
  if (places.size > CONVERSATIONS) places.delete(places.keys().next().value!);
}

/** Where the reader left a thread (its conversation and first message), whatever came since (threadEnd.ts). */
export const keptPlace = (thread: string): ListPlace | undefined => places.get(thread);

/** Where the reader left a conversation, which then shows at its end. */
export const letGoOfPlace = (conversation: string) => void places.delete(conversation);

/** Where the reader left a conversation, by what its newest message is now, as far as is known of a list with the
 * message left at in it; none, and none kept, where it came since. */
export function placeIn(conversation: string, newestWith: (ts: string) => string | undefined): ListPlace | undefined {
  const place = places.get(conversation);
  if (!place?.newest || Number(newestWith(place.ts) ?? 0) <= Number(place.newest)) return place;
  letGoOfPlace(conversation);
  return undefined;
}

/** Brings a list to a place in it — to the message after it where that one is gone; whether it is there. */
export function goToPlace(list: HTMLElement, place: ListPlace): boolean {
  const rows = [...rowsOf(list)], at = rows.findIndex((row) => Number(row.dataset.ts) >= Number(place.ts));
  const row = rows[at];
  if (!row || (at === 0 && row.dataset.ts !== place.ts)) return false;
  list.scrollTop += row.getBoundingClientRect().top - list.getBoundingClientRect().top - place.top;
  return true;
}
