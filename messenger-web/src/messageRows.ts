// The rows of a conversation's list one goes to by the keys: its messages and
// the messenger's own lines among them.
import type { MouseEvent } from "react";

import { narrow } from "./phone";

export const MESSAGE_ROWS = ".m-message[data-ts], .m-line-row[data-ts]";

/** Chooses the row that shows a message: its own, or a line that says it with others (data-holds). */
export const rowWith = (ts: string) => `[data-ts="${CSS.escape(ts)}"], [data-holds~="${CSS.escape(ts)}"]`;

// What messages stand in together: a conversation's list, a thread, one of the page of threads, a huddle's.
const LISTS = ".m-messages, .m-thread-body, .m-threads-card, .m-huddle-thread-body";

/** The rows of the list one is in, in order. */
export const rowsWith = (row: HTMLElement) => [...(row.closest(`[role="list"], ${LISTS}`)?.querySelectorAll<HTMLElement>(MESSAGE_ROWS) ?? [])];

// What a list and the box under it stand in.
const PARTS = ".m-threads-one, .m-huddle-thread, .m-thread, .m-view";
/** The rows of the list a box writes under, in order — all, or such of them alone (of). */
export function rowsOver(box: Element, of = MESSAGE_ROWS): HTMLElement[] {
  const part = box.closest(PARTS);
  return [...(part?.querySelectorAll<HTMLElement>(`:is(${LISTS}) :is(${of})`) ?? [])].filter((row) => row.closest(PARTS) === part);
}
/** The box under the list a row stands in, not one a message is edited in. */
export function boxUnder(row: Element): HTMLElement | undefined {
  const part = row.closest(PARTS);
  return [...(part?.querySelectorAll<HTMLElement>(".m-composer .m-editor") ?? [])].find((box) => box.closest(PARTS) === part && !box.closest(MESSAGE_ROWS));
}

/** Goes to the row above (-1) or below (1). */
export function stepRow(row: HTMLElement, step: 1 | -1) {
  const all = rowsWith(row);
  all[all.indexOf(row) + step]?.focus();
}

/** The row that has the keys once this one is gone: the one before it, else the one after. */
export function rowBeside(row: HTMLElement | null | undefined): HTMLElement | null {
  if (!row) return null;
  const all = rowsWith(row);
  const at = all.indexOf(row);
  return all[at - 1] ?? all[at + 1] ?? null;
}

/** Where a right-click asks for a row's own menu; null where the browser's is wanted — on words chosen, a link, a field — or a menu
 * of what was pressed on. */
export function menuAsked(event: MouseEvent<HTMLElement>): { x: number; y: number } | null {
  if (event.defaultPrevented || narrow() || window.getSelection()?.isCollapsed === false) return null;
  if ((event.target as Element).closest("a, input, textarea, video, audio, [contenteditable], [data-person], .m-tools, .m-menu, [role=dialog]")) return null;
  event.preventDefault();
  return { x: event.clientX, y: event.clientY };
}
