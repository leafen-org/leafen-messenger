// On a phone, and where one thing at a time fills a computer's screen, each
// window and menu open has a step of the browser's history of its own: the
// phone's back closes the one in front alone, not what is under it, as Esc does
// (useShortcuts.ts). What each stands on is watched in one place
// (dialogFocus.ts), so every one, now and later, keeps to it.
import { singly, stand } from "./phone";

/** What a window, the quick switcher and a menu stand on, and what stands by itself: the workspaces' directory, an app's
 * item. One nothing closes has no step. */
export const STANDS = ":is(.m-modal-back, .m-quick-back, .m-menu-catch, .m-placedir, .m-wo-pane):not([data-fixed])";

/** Closes what stands on a ground as a press beside it does: so one that asks first asks, and one that must not go on a
 * stray press stays. */
export function pressBeside(ground: HTMLElement): void {
  ground.dispatchEvent(new MouseEvent("mousedown", { bubbles: true }));
  ground.click();
}

const held = new Map<Element, () => void>();

/** A window or a menu has come. */
export function stepIn(ground: Element): void {
  if (!singly() || held.has(ground) || !(ground instanceof HTMLElement)) return;
  // Where a window has a way back of its own in it (a part's list, what a press beside it leaves alone), that is the way.
  const close = () => {
    const own = ground.querySelector<HTMLElement>("[data-back]");
    if (own) own.click();
    else pressBeside(ground);
  };
  held.set(ground, stand(close, { there: () => ground.isConnected }));
}

/** It has gone. */
export function stepAway(ground: Element): void {
  held.get(ground)?.();
  held.delete(ground);
}
