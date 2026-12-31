// The sidebar's rows as one tree: Tab comes into it once — at the open
// conversation's row, else the first — and leaves it once; inside, ↑ and ↓ go
// from row to row (Home and End to the first and the last), ← folds a section's
// head or goes from a row up to its head, → unfolds a head or goes into it. A
// row's own buttons (a head's +, ⋮) are pressed, not tabbed to. The keys stay on
// their row as it goes to another section (treeFocus.ts).
import { useEffect, useLayoutEffect, useRef, type KeyboardEvent, type RefObject } from "react";
import { aheadKey, backKey } from "@leafen/shared-web/readingSides";

import { byKeys } from "./menuKeys";
import { drawnAgain, keepKeys, keysOn, treeItems } from "./treeFocus";

const ITEM = '[role="treeitem"]';

// Keeps one of the tree's items for Tab: the one the keys are in, for Tab to
// leave the tree from it; and to come to, the open conversation's, else the
// one the keys left it on, else the first.
function settle(tree: HTMLElement) {
  const all = treeItems(tree);
  const entry = all.find((item) => item === document.activeElement) ?? all.find((item) => item.getAttribute("aria-current") === "true")
    ?? all.find((item) => item.tabIndex === 0) ?? all[0];
  for (const item of all) if (item !== entry && item.tabIndex === 0) item.tabIndex = -1;
  if (entry && entry.tabIndex !== 0) entry.tabIndex = 0;
}

/** Settles where Tab comes to, looked at again as what is open or shown changes
 * (`shown`), not as each message comes, and as the keys come and go; and keeps
 * the keys on their row, drawn anew. */
export function useTreeEntry(tree: RefObject<HTMLElement | null>, shown: unknown[]) {
  // Whether the keys are in the tree, whatever became of the element they were on.
  const inside = useRef(false);
  useLayoutEffect(() => {
    const own = tree.current;
    if (!own) return;
    const came = (event: FocusEvent) => {
      const item = (event.target as HTMLElement).closest<HTMLElement>(ITEM);
      if (!item) return;
      inside.current = true;
      keepKeys(own, item);
      settle(own);
    };
    const left = (event: FocusEvent) => {
      if (event.relatedTarget instanceof Node && own.contains(event.relatedTarget)) return;
      // An element taken out of the page loses it too: looked at once that is known.
      queueMicrotask(() => {
        if (own.contains(document.activeElement) || !(event.target as HTMLElement).isConnected) return;
        inside.current = false;
        settle(own);
      });
    };
    // A window opened from a row has them now, and gives them back itself (dialogFocus.ts).
    const taken = (event: FocusEvent) => {
      if (event.target instanceof Element && event.target.closest(".m-modal-back")) inside.current = false;
    };
    own.addEventListener("focusin", came);
    own.addEventListener("focusout", left);
    document.addEventListener("focusin", taken);
    return () => (own.removeEventListener("focusin", came), own.removeEventListener("focusout", left), document.removeEventListener("focusin", taken));
  }, []);
  useLayoutEffect(() => {
    if (tree.current) settle(tree.current);
  }, shown);
  useLayoutEffect(() => {
    if (!inside.current || document.activeElement !== document.body) return;
    inside.current = false;
    // By the pointer nothing was on it.
    if (byKeys() && tree.current) go(drawnAgain(keysOn()));
  });
}

const HANDS = ["pointerdown", "wheel", "touchmove", "keydown"] as const;

/** Brings a row into sight where it isn't whole, another beyond it: clear of
 * what stands over the list's foot, the setup card, which the list's own scroll
 * padding leaves room for (onboarding.css). */
function bringIn(list: HTMLElement, row: HTMLElement) {
  const box = list.getBoundingClientRect(), at = row.getBoundingClientRect(), { scrollPaddingTop, scrollPaddingBottom } = getComputedStyle(list);
  const top = box.top + (parseFloat(scrollPaddingTop) || 0), bottom = box.bottom - (parseFloat(scrollPaddingBottom) || 0);
  if (at.top < top) list.scrollTop += at.top - top - row.offsetHeight;
  else if (at.bottom > bottom) list.scrollTop += at.bottom - bottom + row.offsetHeight;
}

/** The list is scrolled to where the open conversation's row is in sight, and no
 * more than that, as that one is opened — wherever from — and as the list is
 * drawn anew; then, as what stands over the row comes in, again till the reader's
 * first press, key or turn of the wheel. From then on the list stands where they
 * have it, whatever comes, until another is opened. */
export function useOpenInSight(tree: RefObject<HTMLElement | null>) {
  const follows = useRef(true);
  const stood = useRef("");
  const last = useRef<string | null>(null);
  useEffect(() => {
    const hand = () => (follows.current = false);
    for (const kind of HANDS) document.addEventListener(kind, hand, { capture: true, passive: true });
    return () => HANDS.forEach((kind) => document.removeEventListener(kind, hand, { capture: true }));
  }, []);
  useLayoutEffect(() => {
    const list = tree.current;
    const row = list?.querySelector<HTMLElement>(`${ITEM}[aria-current="true"]`);
    if (!list || !row) return;
    const open = row.dataset.item ?? "", goes = open !== last.current;
    last.current = open;
    if (!goes && !follows.current) return;
    const stands = [row.offsetTop, list.scrollHeight, list.clientHeight].join();
    if (!goes && stands === stood.current) return;
    stood.current = stands;
    bringIn(list, row);
  });
}

/** What stands beside the tree for a while — its notice (of), the bulk
 * managing's bar — closed with the keys in it: they go back to the tree, where
 * they were. */
export function useBackToTree(own: RefObject<HTMLElement | null>, of = true) {
  useLayoutEffect(() => {
    const box = of ? own.current : null;
    return () => {
      if (!byKeys() || !box?.contains(document.activeElement)) return;
      requestAnimationFrame(() => {
        if (document.activeElement !== document.body) return;
        go(drawnAgain(keysOn()) ?? document.querySelector<HTMLElement>(`.m-sidebar-list ${ITEM}[tabindex="0"]`));
      });
    };
  }, [of]);
}

function go(item: HTMLElement | null | undefined) {
  item?.focus();
  item?.scrollIntoView({ block: "nearest" });
}

/** The tree's keys, on its list. */
export function onTreeKey(event: KeyboardEvent<HTMLElement>) {
  const tree = event.currentTarget;
  const item = (event.target as HTMLElement).closest<HTMLElement>(ITEM);
  // A section's menu is drawn in its head: its keys are its own (menuKeys.ts).
  if ((event.target as HTMLElement).closest('[role="menu"]')) return;
  if (!item || !tree.contains(item) || event.altKey || event.metaKey || event.ctrlKey) return;
  const shown = treeItems(tree);
  const at = shown.indexOf(item);
  const head = item.getAttribute("aria-level") === "1" && item.hasAttribute("aria-expanded");
  const open = item.getAttribute("aria-expanded") === "true";
  let next: HTMLElement | undefined;
  switch (event.key) {
    case "ArrowDown":
      next = shown[at + 1];
      break;
    case "ArrowUp":
      next = shown[at - 1];
      break;
    case "Home":
      next = shown[0];
      break;
    case "End":
      next = shown[shown.length - 1];
      break;
    case backKey():
      if (head && open) {
        event.preventDefault();
        item.querySelector<HTMLElement>(".m-section-head")?.click();
        return;
      }
      if (item.getAttribute("aria-level") === "2") next = shown.slice(0, at).reverse().find((one) => one.getAttribute("aria-level") === "1");
      break;
    case aheadKey():
      if (head && !open) {
        event.preventDefault();
        item.querySelector<HTMLElement>(".m-section-head")?.click();
        return;
      }
      if (head) next = shown[at + 1]?.getAttribute("aria-level") === "2" ? shown[at + 1] : undefined;
      break;
    default:
      return;
  }
  event.preventDefault();
  go(next);
}
