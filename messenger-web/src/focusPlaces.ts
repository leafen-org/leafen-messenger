// Moving about the screen by the keys: into the box of the conversation a key
// led to; and from one part of the screen to the next (F6: what the rail has
// at its foot, the bar at the top, the workspace, the rail's tabs, the list
// beside it, the conversation, the pane beside that, a huddle's window).
// useShortcuts.ts hears the keys and says which.
import { fieldEnter } from "@leafen/shared-web/fieldKeyBoundary";

import { caretToEnd, isEmpty } from "./boxWords";
import { rowOf } from "./listPlaces";
import { byKeys } from "./menuKeys";
import { boxUnder, MESSAGE_ROWS, rowsOver, rowsWith, rowWith } from "./messageRows";
import { narrow } from "./phone";
import { windowOver } from "./textInFront";

// The parts F6 goes round, in its order; one within another is a part by itself.
const SECTIONS = [".m-rail-end", ".m-top", ".m-workspace-holder", ".m-rail", ".m-sidebar, .m-list-pane", ".m-view", ".m-thread", ".m-huddle-window"];
// What of a part has the keys as they come to it: the rail's tab and the list's row that are open, a conversation's box,
// else its first.
const CHOSEN = '.m-rail-tab[aria-selected="true"], :is(.m-sidebar, .m-list-pane) [aria-current="true"]';
const ENTRY = '.m-editor, .m-make-new, [role="listitem"][tabindex="0"], [role="treeitem"][tabindex="0"]';
const CAN_FOCUS = 'button:not(:disabled), a[href], input:not(:disabled), textarea:not(:disabled), select, [contenteditable="true"], [tabindex]:not([tabindex="-1"])';
const shown = (element: Element) => element.getClientRects().length > 0 && getComputedStyle(element).visibility !== "hidden";

// The open conversation's own box, not a reply's on a page of threads; and the open thread's.
const BOX = ".m-view > .m-composer .m-editor", REPLY_BOX = ".m-thread .m-editor", SPLIT_BOX = ".m-split-pane .m-editor";

const held = (event: KeyboardEvent) => {
  if (event.type === "keydown" && event.repeat && fieldEnter(event)) return (event.preventDefault(), event.stopImmediatePropagation());
  for (const kind of ["keydown", "keyup"] as const) window.removeEventListener(kind, held, true);
};
/** The Enter that led somewhere, held down, does nothing there till it is let go: its repeats would send the words a box
 * already has, or answer a window before it is read. */
export const letEnterGo = () => (["keydown", "keyup"] as const).forEach((kind) => window.addEventListener(kind, held, true));

// The caret goes into the box's last line, never after it: a Korean, Chinese or Japanese word begun there is broken off
// after its first letter (하나 coming out as ㅎ나).
function intoBox(editor: HTMLElement) {
  letEnterGo();
  editor.focus({ preventScroll: true });
  caretToEnd(editor);
}

// Until when a box takes the focus as it comes: a window closing on the way there doesn't give it back to what opened it.
let coming = 0;
export const boxComing = () => performance.now() < coming;

/** Whether the reader is in the middle of writing: in a field of a window or a list's search, or words in the open conversation's
 * box — what they go on to write is meant for there, and is not to end up in the box of another. */
function writes(): boolean {
  const now = document.activeElement;
  if (!(now instanceof HTMLElement) || !(now.isContentEditable || now.matches("input, textarea"))) return false;
  return !now.closest(".m-view > .m-composer") || !isEmpty(now);
}

/** Whether anything has the focus. A list something is opened from, beside it, keeps the keys it has; pressed where it takes
 * none, what was opened has them. */
export const hasKeys = () => Boolean(document.activeElement && document.activeElement !== document.body);

/** Puts the focus on the conversation shown, in no field or button of it, where nothing has it: opened from a list that takes
 * no keys, or shown as what the reader wrote in went from the screen with where they were — they go on by the keys from
 * there, and what they go on to type is said nowhere. */
function focusHere() {
  const before = document.activeElement;
  const until = performance.now() + 1500;
  const look = () => {
    if (hasKeys() && document.activeElement !== before) return;
    const view = document.querySelector<HTMLElement>(".m-view");
    if (!hasKeys() && view) {
      // For now alone: a press on it later is on nothing, as before.
      view.tabIndex = -1;
      view.addEventListener("blur", () => view.removeAttribute("tabindex"), { once: true });
      view.focus({ preventScroll: true });
    } else if (performance.now() < until) requestAnimationFrame(look);
  };
  requestAnimationFrame(look);
}

/** Puts the focus in the box of the conversation being gone to — or, of a
 * thread opened from its message, in the reply's — once it is there: what comes on may be drawn a moment after the key. A screen that
 * takes the focus for a field of its own keeps it, and so does the reader
 * who goes on to something else. */
export function focusBox(where: "conversation" | "thread" | "split" = "conversation") {
  if (narrow()) return;
  const before = document.activeElement;
  const until = performance.now() + 1500;
  coming = until;
  let put: HTMLElement | null = null;
  const look = () => {
    // Asked for elsewhere since, or let go of (closeThread).
    if (coming !== until) return;
    const now = document.activeElement;
    // What had it as they went: gone back to once the box has had it, it keeps it.
    const free = !now || now === document.body || now === (put ?? before);
    if (!free) return void (coming = 0);
    const editor = document.querySelector<HTMLElement>(where === "thread" ? REPLY_BOX : where === "split" ? SPLIT_BOX : BOX);
    // A window still over the screen keeps it until it goes, the keys in it yet or not.
    if (editor && now !== editor && !windowOver(editor)) intoBox((put = editor));
    if (performance.now() < until) requestAnimationFrame(look);
  };
  requestAnimationFrame(look);
}

/** Gives the focus as a conversation is opened. Its box is written in next — but not at a message gone to (jumps), nor beside
 * a list gone through (listed), nor as the messenger opens (begins), nor where the reader was taken on (taken) in the middle
 * of writing; they are on the conversation itself then, where nothing else has the keys. */
export function focusOpened(how: { jumps: boolean; listed: boolean; begins: boolean; taken: boolean }) {
  const cut = how.taken && writes();
  if (!(how.jumps || how.listed || how.begins || cut)) focusBox();
  else if (cut || (how.listed && !how.jumps && !hasKeys())) focusHere();
}

/** A message's window having done what it was opened for, one goes on to write where the message stands: the focus goes
 * to the box under it — the conversation's, or its thread's — from the next frame on, not to the message, whose keys are
 * letters. With no box there to write in, the window gives it back to the message. */
export function focusBoxUnder(row: HTMLElement | null | undefined) {
  const editor = row && !narrow() ? boxUnder(row) : undefined;
  if (!editor || !shown(editor)) return;
  coming = performance.now() + 200;
  requestAnimationFrame(() => {
    coming = 0;
    const now = document.activeElement;
    if (editor.isConnected && !windowOver(editor) && (!now || now === document.body || now === row)) intoBox(editor);
  });
}

// Where a message gone to may stand; a reply gone to in its thread stands there alone.
const ANYWHERE = ":is(.m-thread, .m-view)";
export const standsIn = (ts: string, thread = "") => (thread && thread !== ts ? ".m-thread" : ANYWHERE);

// The row that shows a message, as the screen comes to show it, for a while.
function onceShown(ts: string, within: string, found: (row: HTMLElement) => void, still = () => true) {
  const until = performance.now() + 5000;
  const look = () => {
    if (!still()) return;
    const row = [...document.querySelectorAll<HTMLElement>(`${within} [role="listitem"]:is(${rowWith(ts)})`)].find(shown);
    if (row) found(row);
    else if (performance.now() < until) requestAnimationFrame(look);
  };
  requestAnimationFrame(look);
}

/** Puts the focus on a message gone to — in its conversation or its thread, or
 * in one of them alone (within) —, once it is there; the reader who goes on
 * meanwhile keeps it. */
export function focusMessage(ts?: string, within = ANYWHERE) {
  const before = document.activeElement;
  if (!ts) return;
  onceShown(ts, within, (row) => row.focus({ preventScroll: true }), () => {
    const now = document.activeElement;
    return !now || now === document.body || now === before;
  });
}

/** Closes a thread its reader is in, the keys going back to what it was opened from: its message in the conversation
 * (within), or what is open in the list it stands beside. */
export function closeThread(ts: string, close: () => void, within?: string) {
  const open = within ? null : document.querySelector<HTMLElement>(".m-list-pane [aria-current]");
  const from = open?.matches(CAN_FOCUS) ? open : open?.querySelector<HTMLElement>(CAN_FOCUS);
  coming = 0;
  close();
  if (within) focusMessage(ts, within);
  else window.requestAnimationFrame(() => document.activeElement === document.body && from?.focus());
}

/** A message just sent from further back than the newest, its list being read anew at its end: who went up into the list by
 * the keys meanwhile, to a message that goes from it, goes on from the one sent. */
export function focusSent(ts: string, within: string) {
  onceShown(ts, within, (row) => {
    const now = document.activeElement;
    if (byKeys() && (!now || now === document.body || (now.matches(MESSAGE_ROWS) && now.closest(within)))) row.focus({ preventScroll: true });
  });
}

/** Shows which message a conversation was opened at: lit a while (sentTime.css) as it comes on. */
export function lightMessage(ts: string, thread = "") {
  onceShown(ts, standsIn(ts, thread), (row) => {
    // Gone to again while it is lit, it is lit anew.
    row.removeAttribute("data-landed");
    void row.offsetWidth;
    row.setAttribute("data-landed", "");
    const ended = (event: AnimationEvent) => {
      if (event.target !== row) return;
      row.removeAttribute("data-landed");
      row.removeEventListener("animationend", ended);
    };
    row.addEventListener("animationend", ended);
  });
}

/** Puts the focus on a message in a conversation's list, scrolled to — its day's name over it (day) —, where it is read here. */
export function dayHere(within: string, ts: string, day: boolean): boolean {
  const row = rowOf(document.querySelector(`${within} .m-messages`), ts);
  (day ? row?.closest(".m-day-rows") : row)?.scrollIntoView({ block: day ? "start" : "center" });
  row?.focus({ preventScroll: true });
  return Boolean(row);
}

// Where the focus was last in each part, to come back to while what is chosen in the part is the same.
const last = new Map<string, { at: WeakRef<HTMLElement>; chosen: Element | null }>();

/** F6 and ⇧F6: the next part of the screen, or the one before. */
export function stepSection(by: number) {
  // A thread over the conversation and a pane beside it are two.
  const parts = SECTIONS.flatMap((name) =>
    [...document.querySelectorAll<HTMLElement>(name)].filter(shown).slice(0, name === ".m-thread" ? undefined : 1).map((at, nth) => ({ name: `${name} ${nth}`, at })));
  if (parts.length === 0) return;
  const now = document.activeElement;
  // The innermost it is in.
  const here = parts.reduce((found, one, at) => (one.at.contains(now) && (found < 0 || parts[found]!.at.contains(one.at)) ? at : found), -1);
  const within = (part: HTMLElement, names: string) =>
    [...part.querySelectorAll<HTMLElement>(names)].find((one) => shown(one) && !parts.some((other) => other.at !== part && part.contains(other.at) && other.at.contains(one))) ?? null;
  if (here >= 0 && now instanceof HTMLElement) last.set(parts[here]!.name, { at: new WeakRef(now), chosen: within(parts[here]!.at, CHOSEN) });
  // A pane with nothing in it yet is passed by.
  for (let step = 0, next = here < 0 ? (by > 0 ? 0 : parts.length - 1) : here + by; step < parts.length; step += 1, next += by) {
    const { name, at: own } = parts[(next + parts.length * 2) % parts.length]!;
    const was = last.get(name), kept = was?.at.deref(), chosen = within(own, CHOSEN);
    const target = (kept?.isConnected && own.contains(kept) && shown(kept) && was!.chosen === chosen ? kept : null)
      ?? chosen ?? within(own, ENTRY) ?? within(own, CAN_FOCUS);
    if (!target) continue;
    if (target.matches(".m-editor")) intoBox(target);
    else target.focus();
    return;
  }
}

/** ↓ on the last of a list's messages goes into the box under it: for the list, after the message had the key. */
export function pastLast(event: { key: string; altKey: boolean; metaKey: boolean; ctrlKey: boolean; target: EventTarget }) {
  const row = event.target;
  if (event.key !== "ArrowDown" || event.altKey || event.metaKey || event.ctrlKey || !(row instanceof HTMLElement) || !row.matches(MESSAGE_ROWS)) return;
  const editor = rowsWith(row).at(-1) === row && boxUnder(row);
  if (editor) intoBox(editor);
}

/** ↑ in a box with nothing before the caret: the last message over it has the keys, in a conversation and in a thread
 * alike — or (edit) one's own last is edited, coming back to the box as it ends (Message.tsx); whether there is one. */
export function upFromBox(box: HTMLElement | null, edit: boolean): boolean {
  const last = box ? rowsOver(box, edit ? ".m-message[data-edits]" : MESSAGE_ROWS).at(-1) : undefined;
  if (!last) return false;
  if (edit) (last.scrollIntoView({ block: "nearest" }), last.dispatchEvent(new KeyboardEvent("keydown", { key: "e", bubbles: true })));
  else last.focus();
  return true;
}
