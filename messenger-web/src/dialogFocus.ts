// A window opened over the screen takes the focus as it opens, and gives it
// back where it was as it closes: for those drawn on a window's ground of their
// own (.m-modal-back) rather than through Over (Confirm.tsx), which does the
// same for its own, and for a file opened large (ViewerFrame.tsx), so the keys
// are its own while it stands there. A small window under a button (Under.tsx: a picker, a
// filter) closed by a key gives it back too. Watched in one place, so every
// such window, now and later, keeps to it; Tab in them is tabStops.ts's.
import { boxComing } from "./focusPlaces";
import { followRing, giveBack } from "./focusRing";
import { byKeys } from "./menuKeys";
import { keepOnScreen } from "./menuOnScreen";
import { followTab } from "./tabStops";
import { keepTextInFront } from "./textInFront";
import { drawnAgain } from "./treeFocus";
import { STANDS, stepAway, stepIn } from "./windowSteps";

// What a window stands on; the workspaces' directory is its own.
const GROUND = ".m-modal-back, .m-viewer-back, .m-placedir";
const opened = new Map<Element, Before>();

// Where the focus last was outside a window just drawn: one whose field takes
// it by itself has it already when the window is seen to open.
let last: HTMLElement | null = null;
// And outside every menu and small window too: a row pressed in one goes with
// it, and what it was opened from stays.
let still: HTMLElement | null = null;

/** Where the focus was as a window opened, the nearest first, and whether a key opened it. */
export type Before = { at: HTMLElement | null; menuOf: HTMLElement | null; keys: boolean };

// Where the focus was as each window opened, kept once it is gone too.
const wasBefore = new WeakMap<Element, Before>();

/** What a window gives the focus back to as it closes: what had it as it opened, or that drawn again, or what the window is
 * of where it says (of). Opened from a window that went as it came — a section named, then what goes in it —, what that one
 * would have given it back to. */
export function focusBack(before: Before, of?: () => HTMLElement | null | undefined): HTMLElement | null {
  if (before.at?.isConnected) return before.at;
  const to = of?.() ?? drawnAgain(before.menuOf);
  if (to) return to;
  const from = [before.at, before.menuOf].map((one) => one?.closest(GROUND)).find((one) => one && !one.isConnected);
  const earlier = from && wasBefore.get(from);
  return earlier ? focusBack(earlier) : null;
}

/** Where the focus was as a window just drawn opened. */
export function focusBefore(back: Element | null): Before {
  const now = document.activeElement;
  const at = back?.contains(now) ? last : now instanceof HTMLElement && now !== document.body ? now : null;
  return { at, menuOf: still, keys: byKeys() };
}

function took(back: Element) {
  if (opened.has(back) || back.classList.contains("m-modal-front")) return;
  const before = focusBefore(back);
  opened.set(back, before);
  wasBefore.set(back, before);
  // After what it holds has taken the focus by itself (a field's autofocus), on the next frame.
  requestAnimationFrame(() => {
    const shown = back.matches("[role=dialog]") ? (back as HTMLElement) : back.querySelector<HTMLElement>("[role=dialog], [role=alertdialog]");
    if (!shown || !back.isConnected || shown.contains(document.activeElement)) return;
    if (!shown.hasAttribute("tabindex")) shown.tabIndex = -1;
    shown.focus({ preventScroll: true });
  });
}

function gone(back: Element) {
  const before = opened.get(back);
  opened.delete(back);
  // Given back only where nothing else has taken it (the page has it), nor is about to.
  requestAnimationFrame(() => {
    if (boxComing()) return;
    if (before && (document.activeElement === document.body || document.activeElement === null)) giveBack(focusBack(before), before.keys);
  });
}

// A small window stands right after what is under it (Under.tsx's Catch). Its opener is the button just pressed,
// where the press left the focus in a box beside it, or what had the focus.
const smalls = new Map<Element, { to: HTMLElement | null; keys: boolean }>();
let pressed: { at: HTMLElement; when: number } | null = null;
function smallTook(under: Element) {
  keepOnScreen(under.nextElementSibling);
  smalls.set(under, { to: pressed && performance.now() - pressed.when < 1000 ? pressed.at : still, keys: byKeys() });
}
function smallGone(under: Element) {
  const from = smalls.get(under);
  smalls.delete(under);
  if (from && byKeys()) requestAnimationFrame(() => !boxComing() && document.activeElement === document.body && giveBack(drawnAgain(from.to), from.keys));
}

/** Starts watching the screens for windows opening and closing, and decides where Tab goes. */
export function followDialogFocus(): void {
  followTab();
  followRing();
  keepTextInFront();
  document.addEventListener("focusin", (event) => {
    if (!(event.target instanceof HTMLElement)) return;
    const back = event.target.closest(GROUND);
    if (back && !opened.has(back)) return;
    last = event.target;
    if (!last.closest('[role="menu"], .m-menu-catch + *')) still = last;
  }, true);
  document.addEventListener("pointerdown", (event) => {
    const at = event.target instanceof Element ? event.target.closest<HTMLElement>("button") : null;
    pressed = at && { at, when: performance.now() };
  }, true);
  document.addEventListener("keydown", () => (pressed = null), true);
  const each = (nodes: NodeList, kind: string, act: (one: Element) => void) => {
    for (const node of nodes) {
      if (!(node instanceof Element)) continue;
      if (node.matches(kind)) act(node);
      node.querySelectorAll(kind).forEach(act);
    }
  };
  new MutationObserver((records) => {
    for (const { removedNodes, addedNodes } of records) {
      each(removedNodes, STANDS, stepAway);
      each(removedNodes, GROUND, gone);
      each(removedNodes, ".m-menu-catch", smallGone);
      each(addedNodes, STANDS, stepIn);
      each(addedNodes, GROUND, took);
      each(addedNodes, ".m-menu-catch", smallTook);
    }
  }).observe(document.body, { childList: true, subtree: true });
}
