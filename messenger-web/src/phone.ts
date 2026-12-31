// On a phone one thing fills the screen at a time: a tab's list, or what was
// opened from it, with the way back to the list — the arrow at its top, the
// phone's own back — kept in the browser's history. What the reader opens,
// wherever from, comes to the front (goIn, called where a conversation, a page
// or a pane opens: App.tsx, useLayer); a list they go to does too (goToList).
// What a tab shows by itself, and a step back or forward, doesn't (staying).
import { useEffect, useRef, useSyncExternalStore, type TouchEvent } from "react";

import { writtenStays } from "./writtenInSight";

const PHONE = window.matchMedia("(max-width: 767px)");
const told = new Set<() => void>();

/** Whether the screen is a phone's width now. */
export const narrow = () => PHONE.matches;

let inside = false;
// The step just added for what is being opened, whose address comes next.
let fresh = false;
// Whether a wide page was inside something when it was loaded anew.
let left = false;

// Whether what opens now stays where it is (staying).
let still = false;

// over: how many stand over what is open (stand); listed: that they stand
// over the list; n: which step it is; left: what is opened there again
// (leave); again: how many it stands over then, and over what; named: its
// address is of what is open here, no longer what the page was sent to.
type Step = { inside?: boolean; over?: number; listed?: boolean; n?: number; left?: object; again?: Pick<Step, "over" | "listed">; named?: boolean };
const stepNow = () => (window.history.state as Step | null) ?? {};
let count = stepNow().n ?? 0, named = Boolean(stepNow().named || stepNow().inside);
// The last step there is to go forward to, and the one the browser is at.
let last = count, at = stepNow();
// What stands over what is open now, by its step's number of them.
const standing = new Map<number, () => boolean>();
// Whether a step is of something over what is open that stands there no more:
// the next step takes its place, and the way back goes through it.
const empty = (step: Step) => Boolean(step.over) && !standing.get(step.over!)?.();
function replace(step: object, path?: string): void {
  window.history.replaceState((at = { ...step, n: count, ...(named && { named }) }), "", path);
}
function push(step: object, path?: string): void {
  if (empty(stepNow())) return replace(step, path);
  window.history.pushState((at = { ...step, n: (last = count += 1), ...(named && { named }) }), "", path);
}

/** Whether the page was loaded anew (reloaded, or reopened by the browser)
 * at a step of what is open here, which stands as that step has it: in
 * front, its list a step back, or behind the list (useGoing.ts). */
export const loadedAnew = named;

// What stood over what was open is gone, its step left for the next to take
// (empty): over the list, the list is what shows. A wide screen has nothing
// in front, but where one thing shows at a time there too (oneAtATime).
if (at.inside) {
  const { inside: _, again: __, ...step } = at;
  inside = narrow() && !step.listed;
  left = !narrow() && !step.listed;
  replace({ ...step, ...(inside && { inside }) });
}

function set(next: boolean): void {
  if (inside === next) return;
  inside = next;
  for (const one of told) one();
}

// Whether a computer's screen shows one thing at a time too (oneAtATime.ts).
let simple = false;
const single = () => narrow() || simple;

/** Has a computer's screen show one thing at a time, or everything again. */
export function oneAtATime(on: boolean): void {
  if (simple === on) return;
  simple = on;
  // A computer's page loaded anew is where it was.
  if (on && left) (replace({ ...stepNow(), inside: true }), set(true));
  left = false;
  if (!single()) set(false);
}

export const useNarrow = () =>
  useSyncExternalStore((tell) => {
    PHONE.addEventListener("change", tell);
    return () => PHONE.removeEventListener("change", tell);
  }, narrow);

/** Whether what was opened fills the phone's screen, not the list. */
export const useInside = () =>
  useSyncExternalStore((tell) => {
    told.add(tell);
    return () => told.delete(tell);
  }, () => inside);

/** From the list into what it opens. */
export function goIn(): void {
  if (!single() || inside || still) return;
  push({ inside: true });
  fresh = true;
  set(true);
}

/** Runs what opens something by itself — what a tab was left at, behind its
 * list; what a step back or forward names —, which comes to no front. */
export function staying(run: () => void): void {
  const before = still;
  still = true;
  try {
    run();
  } finally {
    still = before;
  }
}

/** Back to the list. */
export function goOut(): void {
  const step = stepNow();
  // With what stands over what is open, whose steps are over its own.
  if (step.inside) go(-((step.over ?? 0) + (step.listed ? 0 : 1)));
  else set(false);
}

/** To a list from what is open, by a move of the reader's (a link to the
 * to-dos, a search): a step on, the way back through it. */
export function goToList(): void {
  if (!inside || still) return;
  const { inside: _, over: __, listed: ___, ...spot } = stepNow();
  stepOut(spot);
}

/** Has what opens next take the place of what is open, in its step: a
 * conversation, that of the page its first message was written on. */
export function inItsPlace(): void {
  if (single() && inside) fresh = true;
}

/** A step to what is inside nothing, with what is kept beside it (spot); the
 * address of what shows there, coming next, is this step's. */
export function stepOut(spot: object): void {
  push(spot);
  fresh = true;
  set(false);
}

/** What is in front — a thread — is left for another place, by a step of its own: the way back opens it again, by what
 * is kept of it. */
export function leave(left: object): void {
  const { over, listed, again: _, ...step } = stepNow();
  // Over as many as now: what a menu closed there before it left under it is gone through, as it would have been.
  replace({ ...step, left, ...(over && { again: { over, listed } }) });
  push(step);
  fresh = true;
}

/** The step the browser came back to opens what was left there, once. */
export function takeUp(): void {
  const { left, ...step } = stepNow();
  if (left) replace(step);
}

/** Whether a step back on a phone came to the list. */
export const backAtList = () => single() && !stepNow().inside;

/** Has the step the browser is at now name what is open behind the list. */
export const nameStep = (path: string, spot: object) => replace(spot, path);

/** What the page was sent to is open: the step it is at, and each one from now on, is of what is open here. */
export function opened(): void {
  if (named) return;
  named = true;
  replace(stepNow());
}

/** Keeps the address with what is open, and what is kept beside it (spot):
 * a new step, but for the first and for the step just taken from the list. */
export function keepAddress(path: string, first: boolean, spot: object): void {
  const step = stepNow();
  // One of something gone from over what is open is that still, unless what opens takes its place.
  const over = step.over && (first || !empty(step));
  if (first || fresh) replace({ ...(step.inside && { inside: true }), ...(over && { over: step.over, listed: step.listed }), ...spot }, path);
  else push({ ...(inside && single() && { inside: true }), ...spot }, path);
  fresh = false;
  takeNow();
}

// With the keyboard up only the part of the screen above it shows: the
// messenger takes that height, as a phone's app does, its head kept in sight
// and the box written in just over the keys; what the browser slid up to
// show the box comes back, the box showing already, and the line written in
// low in what scrolls comes up (writtenInSight.ts). Zoomed in, the screen is
// left where the reader moved it.
const seen = window.visualViewport;
let foot = 0;
function fitSeen(): void {
  const root = document.documentElement.style;
  // The keys up, the tabs along the bottom stay under them, as an app's do.
  document.documentElement.toggleAttribute("data-keys-up", Boolean(seen && narrow() && document.documentElement.clientHeight - seen.height * seen.scale > 120));
  if (!seen || !narrow()) {
    root.removeProperty("--seen-height");
    return;
  }
  const tall = Math.round(seen.height * seen.scale), slid = seen.scale <= 1.01 && (seen.offsetTop > 0 || window.scrollY > 0);
  const stays = tall < foot || slid ? writtenStays(Math.max(foot, seen.offsetTop + seen.height)) : null;
  root.setProperty("--seen-height", `${tall}px`);
  if (slid) window.scrollTo(0, 0);
  foot = tall;
  stays?.(tall);
}
seen?.addEventListener("resize", fitSeen);
seen?.addEventListener("scroll", fitSeen);
PHONE.addEventListener("change", fitSeen);
fitSeen();

// A move of the messenger's own through the steps, told of later. One with nowhere to go is never told of.
let going = 0;
function go(by: number): void {
  window.clearTimeout(going);
  going = window.setTimeout(arrived, 400);
  window.history.go(by);
}
function arrived(): void {
  window.clearTimeout(going);
  going = 0;
  takeNow();
}

// What has come to stand over what is open waits for its step while such a move is on its way, and while the step under it
// has its address still to come (fresh).
const waiting: (() => void)[] = [];
const ADDRESS_MS = 150;
function takeNow(): void {
  if (!going) for (const take of waiting.splice(0)) take();
}

// Whether the reader's step back is still to be taken: they were where something had closed by itself, whose step alone went.
let owed = false;
window.addEventListener("popstate", (event) => {
  const step = (event.state as Step | null) ?? {}, on = (step.n ?? 0) > count;
  if (!going) owed = !on && empty(at);
  fresh = false;
  count = step.n ?? 0;
  at = step;
  // The one the page was sent to, under what it opened: the list's, by now.
  if (named && !step.named) replace(step);
  set(Boolean(step.inside));
  // A step of something that is over nothing now (a thread left for another
  // place) shows what is under it, which has a step of its own: gone through.
  if (empty(step)) return go(on && count < last ? 1 : -1);
  if (owed) return (owed = false), go(-1);
  // Told to all who hear of this step first.
  if (going) setTimeout(arrived);
});

// The step just added is the address of the move that added it alone: what
// was open already, chosen again, keeps its address, and the next move is a
// step of its own — the way back goes through it.
for (const kind of ["pointerdown", "keydown"] as const) document.addEventListener(kind, () => void (fresh = false), true);

/** Whether the keys are a phone's: its return starts a new line, and its send button sends. */
export const phoneKeys = () => narrow() && window.matchMedia("(pointer: coarse)").matches;

// A row that leads somewhere leads there on a phone too, the place already
// open behind the list among them.
document.addEventListener(
  "click",
  (event) => {
    const at = event.target as Element | null;
    if (at?.closest?.("[data-leads]")) goIn();
  },
  true,
);

/** A step for something that has come to stand over what is open: the phone's back closes it alone (close). What fills the
 * screen is in front of the list too (front); what is only drawn over it (there says whether it still is) leaves behind it
 * what shows, and has a step again if it stays all the same — it asks first, or lets nobody leave yet. Answers what to call
 * once it is gone. */
export function stand(close: () => void, o: { front?: boolean; there?: () => boolean }): () => void {
  let mine = 0, ended = false;
  const there = () => !ended && (o.there?.() ?? true);
  const comes = () => {
    if (!going && (o.front || !fresh)) return take();
    waiting.push(take);
    window.setTimeout(takeNow, ADDRESS_MS);
  };
  const take = () => {
    if (mine || !there()) return;
    const { again, ...step } = stepNow(), over = empty(step), back = o.front ? again?.over : undefined;
    mine = back ?? (step.over ?? 0) + (over ? 0 : 1);
    const listed = back ? again!.listed : mine === 1 && !over ? !step.inside : Boolean(step.listed);
    const inside = o.front || (over && mine === 1 ? !listed : Boolean(step.inside));
    // Opened again where it was left, it is that step's.
    (back ? replace : push)({ ...step, inside, over: mine, listed });
    standing.set(mine, there);
    set(inside);
  };
  const back = (event: PopStateEvent) => {
    if (!mine || ((event.state as Step | null)?.over ?? 0) >= mine) return;
    standing.delete(mine);
    mine = 0;
    close();
    // Looked at once what it does is drawn, before what it asks takes a step of its own.
    if (o.there) queueMicrotask(comes);
  };
  window.addEventListener("popstate", back);
  comes();
  return () => {
    ended = true;
    window.removeEventListener("popstate", back);
    if (!mine) return;
    if (standing.get(mine) === there) standing.delete(mine);
    // Closed by its own button: its step goes, unless another was taken. A window's stays for the next to take, but where a
    // pane under it has gone from over the list.
    setTimeout(() => {
      const step = stepNow();
      if (!going && empty(step) && (o.front || (step.inside && step.listed))) go(-1);
    });
  };
}

/** Whether one thing at a time fills the screen: a phone's, or a computer's laid out so. */
export const singly = () => single();

/** Something over what is open, or over the list (a thread, a pane, a file
 * opened large): it is in front, and the phone's back closes it alone. What
 * covers the phone's whole screen by itself (a call) is over, not in front. */
export function useLayer(open: boolean, close: () => void, front = true): void {
  const now = useRef(close);
  now.current = close;
  useEffect(() => (open && single() ? stand(() => now.current(), { front }) : undefined), [open]);
}

/** A finger held on something for a moment: what it can do opens, where a
 * pointer's hovering would show it. Lifted, it presses nothing: a browser may
 * take it for a tap still, on what has opened under it. */
export function useHold(run: () => void) {
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  const ran = useRef(false);
  const stop = () => clearTimeout(timer.current);
  useEffect(() => stop, []);
  return {
    onTouchStart: (event: TouchEvent) => {
      stop();
      ran.current = false;
      if (!narrow() || event.touches.length !== 1 || (event.target as Element).closest("button, a, input, textarea, video, audio, [contenteditable]")) return;
      timer.current = setTimeout(() => {
        navigator.vibrate?.(10);
        ran.current = true;
        run();
      }, 450);
    },
    onTouchMove: stop,
    onTouchEnd: (event: TouchEvent) => {
      stop();
      if (ran.current) event.preventDefault();
    },
    onTouchCancel: stop,
  };
}
