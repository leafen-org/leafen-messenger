// What is dragged in the sidebar: a row to another section, let go over any of
// it (SectionBlock.tsx), and a section by its head to another place among them.
// By the mouse's own presses — pressed, moved past a few pixels, let go — not
// the browser's drag and drop, so a press and a move however they come drag it
// alike. While it is dragged a copy of the row or the head follows the pointer
// by where it was pressed, the section a row would go into is lit, a line
// stands where a section would, and the list goes on under it near its ends; let
// go, the click that ends it opens nothing. Esc puts it back where it was.
import { useRef, type PointerEvent as Press } from "react";

/** What letting a conversation go does there; none where it can't be. */
export type Takes = (id: string) => (() => void) | undefined;
// Where it may be let go: what is lit (a section whole, or its edge), and what that does.
type Spot = { on: Element; edge: "" | "before" | "after"; drop: () => void };
// held: how far in from the row's corner it was pressed.
type Dragging = { x: number; y: number; held: { x: number; y: number }; row: HTMLElement; find: (x: number, y: number) => Spot | undefined; ghost?: HTMLElement; over?: Spot; scrolled?: number };

// Where a row may be let go, each with what it does then.
const targets = new Map<Element, () => Takes | undefined>();
let dragging: Dragging | null = null;
const PAST = 5;
// How near an end of the list it scrolls on, and by how much each frame.
const NEAR = 24;
const STEP = 6;

/** A ref for where a dragged row may be let go. */
export function useDropTarget(takes: Takes | undefined) {
  const latest = useRef(takes);
  latest.current = takes;
  return (node: HTMLElement | null) => {
    if (!node) return;
    targets.set(node, () => latest.current);
    return () => void targets.delete(node);
  };
}

/** What a row listens to to be dragged: its conversation's ID, none for one that is not. */
export function dragFrom(id: string | undefined) {
  if (!id) return {};
  return dragged((row) => row, () => (x, y) => {
    const under = document.elementFromPoint(x, y);
    if (!under) return undefined;
    for (const [on, takes] of targets) {
      const drop = on.contains(under) && takes()?.(id);
      if (drop) return { on, edge: "", drop };
    }
    return undefined;
  });
}

const PLACE = ".m-section-place";
const listOf = (part: Element) => part.closest<HTMLElement>(".m-sidebar-list");

/** What a section's head listens to to be dragged, place putting it beside another (that one's ID): after it, else before it. */
export function dragSection(place: (beside: string, after: boolean) => void) {
  return dragged((head) => head.closest<HTMLElement>(".m-section") ?? head, (head) => (x, y) => {
    const [own, list] = [head.closest(PLACE), listOf(head)];
    const box = list?.getBoundingClientRect();
    if (!own || !list || !box || x < box.left || x > box.right) return undefined;
    const places = [...list.querySelectorAll<HTMLElement>(PLACE)].filter((one) => one.getClientRects().length > 0 && one.offsetHeight > 0);
    const from = places.indexOf(own as HTMLElement);
    // Over the first half of a section it goes before it.
    const to = places.filter((one) => ((at) => y > at.top + at.height / 2)(one.getBoundingClientRect())).length;
    if (to === from || to === from + 1) return undefined;
    const last = to === places.length;
    const on = places[last ? to - 1 : to]!;
    return { on, edge: last ? "after" : "before", drop: () => place(on.dataset.section ?? "", last) };
  });
}

function dragged(whole: (pressed: HTMLElement) => HTMLElement, find: (row: HTMLElement) => Dragging["find"]) {
  return {
    onPointerDown: (event: Press<HTMLElement>) => {
      if (event.pointerType !== "mouse" || event.button !== 0 || dragging) return;
      const row = whole(event.currentTarget);
      const at = row.getBoundingClientRect();
      dragging = { x: event.clientX, y: event.clientY, held: { x: event.clientX - at.left, y: event.clientY - at.top }, row, find: find(row) };
      window.addEventListener("pointermove", move);
      window.addEventListener("pointerup", end);
      window.addEventListener("pointercancel", cancel);
      window.addEventListener("blur", cancel);
      // Before the page's own keys, whose Esc reads the open conversation.
      window.addEventListener("keydown", onKey, true);
    },
  };
}

function light(spot: Spot | undefined) {
  if (!dragging) return;
  const was = dragging.over;
  dragging.over = spot;
  if (was?.on === spot?.on && was?.edge === spot?.edge) return;
  was?.on.removeAttribute("data-drop-over");
  spot?.on.setAttribute("data-drop-over", spot.edge);
}

function move(event: PointerEvent) {
  const now = dragging;
  if (!now) return;
  const begun = !now.ghost;
  if (begun && Math.hypot(event.clientX - now.x, event.clientY - now.y) < PAST) return;
  [now.x, now.y] = [event.clientX, event.clientY];
  if (!now.ghost) {
    const ghost = now.row.cloneNode(true) as HTMLElement;
    ghost.classList.add("m-drag-ghost");
    ghost.setAttribute("aria-hidden", "true");
    ghost.removeAttribute("tabindex");
    ghost.style.width = `${now.row.offsetWidth}px`;
    (now.row.closest(".m-sidebar") ?? document.body).append(ghost);
    now.ghost = ghost;
    document.documentElement.classList.add("m-row-dragging");
  }
  window.getSelection()?.removeAllRanges();
  now.ghost.style.transform = `translate(${now.x - now.held.x}px, ${now.y - now.held.y}px)`;
  light(now.find(now.x, now.y));
  if (begun) goOn();
}

// The list goes on as what is dragged nears its end, or as the wheel turns it.
function goOn() {
  const now = dragging;
  const list = now?.ghost && document.querySelector<HTMLElement>(".m-sidebar-list");
  if (!now || !list) return;
  const box = list.getBoundingClientRect();
  if (now.x >= box.left && now.x <= box.right) list.scrollTop += now.y < box.top + NEAR ? -STEP : now.y > box.bottom - NEAR ? STEP : 0;
  if (now.scrolled !== undefined && now.scrolled !== list.scrollTop) light(now.find(now.x, now.y));
  now.scrolled = list.scrollTop;
  requestAnimationFrame(goOn);
}

function stop() {
  window.removeEventListener("pointermove", move);
  window.removeEventListener("pointerup", end);
  window.removeEventListener("pointercancel", cancel);
  window.removeEventListener("blur", cancel);
  window.removeEventListener("keydown", onKey, true);
  const was = dragging;
  dragging = null;
  if (!was?.ghost) return null;
  was.ghost.remove();
  was.over?.on.removeAttribute("data-drop-over");
  document.documentElement.classList.remove("m-row-dragging");
  swallowClick();
  return was;
}

// The click a drag ends with opens nothing; one that never comes lets the next through.
function swallowClick() {
  const swallow = (event: MouseEvent) => (event.stopPropagation(), event.preventDefault());
  window.addEventListener("click", swallow, { capture: true, once: true });
  setTimeout(() => window.removeEventListener("click", swallow, { capture: true }), 0);
}

function onKey(event: KeyboardEvent) {
  if (event.key !== "Escape" || !dragging?.ghost) return;
  event.preventDefault();
  event.stopPropagation();
  stop();
  // The button is down still: its click comes as it is let go.
  window.addEventListener("pointerup", swallowClick, { capture: true, once: true });
}

function end() {
  stop()?.over?.drop();
}

function cancel() {
  stop();
}
