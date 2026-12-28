// The keys of every menu in the messenger — an element of role "menu" —, kept
// here once for them all rather than by each menu: a menu that opens takes the
// focus, so ↓ goes to its first item and ↑ to its last; ↓ ↑ move between its
// items, round from the last to the first and back; Home and End go to the
// first and the last; Enter and Space choose, as the item's own press. Once
// they are on an item, the pointer moved over another takes them there: one is
// lit at a time (menuAt.css). Esc
// closes it (useShortcuts.ts), and one closed by a key gives the focus back to
// what opened it. A menu whose opening something in it took the focus for (a
// field to search), or that opens over a box being written in (the formatting
// menus over a message), leaves the focus where it is; one that takes nothing of
// what is written there asks for it (AttachMenu.tsx). A submenu's keys are its
// row's (Submenu.tsx).
import { giveBack } from "./focusRing";
import { drawnAgain } from "./treeFocus";

const ITEMS = '[role="menuitem"], [role="menuitemradio"], [role="menuitemcheckbox"]';
// A menu of plain buttons, with no item roles, moves between those.
const PLAIN = "button, a[href]";

/** A menu's own items that can be chosen, in order — not those of a submenu in it. */
export function menuItems(menu: Element | null | undefined): HTMLElement[] {
  if (!menu) return [];
  const own = (selector: string) => [...menu.querySelectorAll<HTMLElement>(selector)]
    .filter((item) => item.closest('[role="menu"]') === menu && !item.matches(":disabled") && item.getClientRects().length > 0);
  const items = own(ITEMS);
  return items.length ? items : own(PLAIN);
}

/** Focuses a menu's first item. */
export function focusFirstItem(menu: Element | null | undefined) {
  menuItems(menu)[0]?.focus();
}

const writing = (element: Element | null): boolean =>
  element instanceof HTMLElement && (element.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(element.tagName));

// Whether what the person did last was a key, not a press of the pointer.
let byKey = false;
export const byKeys = () => byKey;
// The menus open now, each with what had the focus as it opened, and whether a key opened it.
const open = new Map<HTMLElement, { before: HTMLElement | null; keys: boolean }>();

function opened(menu: HTMLElement) {
  if (open.has(menu) || menu.parentElement?.closest('[role="menu"]')) return;
  const before = document.activeElement instanceof HTMLElement && document.activeElement !== document.body ? document.activeElement : null;
  open.set(menu, { before, keys: byKey });
  if ((before && menu.contains(before)) || writing(before)) return;
  takeKeys(menu);
}

/** Gives a menu the keys, none of its items being on yet. */
export function takeKeys(menu: HTMLElement | null | undefined) {
  if (!menu) return;
  if (!menu.hasAttribute("tabindex")) menu.tabIndex = -1;
  menu.focus({ preventScroll: true });
}

function closed() {
  for (const [menu, { before, keys }] of open) {
    if (menu.isConnected) continue;
    open.delete(menu);
    const now = document.activeElement;
    if (byKey && (!now || now === document.body)) giveBack(drawnAgain(before), keys);
  }
}

function move(event: KeyboardEvent) {
  if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
  const target = event.target instanceof Element ? event.target : null;
  const menu = target?.closest('[role="menu"]');
  if (!menu || writing(target)) return;
  const items = menuItems(menu);
  if (!items.length) return;
  const at = items.indexOf(target as HTMLElement);
  const last = items.length - 1;
  const next = event.key === "ArrowDown" ? (at < 0 || at === last ? 0 : at + 1)
    : event.key === "ArrowUp" ? (at <= 0 ? last : at - 1)
    : event.key === "Home" ? 0
    : event.key === "End" ? last
    : -1;
  if (next < 0) return;
  event.preventDefault();
  items[next].focus();
}

function pointed(event: PointerEvent) {
  const on = document.activeElement;
  if (!on?.matches(ITEMS)) return;
  const item = event.target instanceof Element ? event.target.closest<HTMLElement>(ITEMS) : null;
  if (item && item !== on && !item.matches(":disabled") && item.closest(".m-menu")) item.focus({ preventScroll: true });
}

/** Follows every menu that opens in the page, once, for good. */
export function followMenuKeys() {
  document.addEventListener("keydown", () => (byKey = true), true);
  document.addEventListener("pointerdown", () => (byKey = false), true);
  document.addEventListener("keydown", move);
  document.addEventListener("pointermove", pointed);
  new MutationObserver((changes) => {
    for (const change of changes) {
      for (const node of change.addedNodes) {
        if (!(node instanceof HTMLElement)) continue;
        if (node.matches('[role="menu"]')) opened(node);
        node.querySelectorAll<HTMLElement>('[role="menu"]').forEach(opened);
      }
      if (change.removedNodes.length) closed();
    }
  }).observe(document.body, { childList: true, subtree: true });
}
