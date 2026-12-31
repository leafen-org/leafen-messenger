// Where the ring about what has the focus (windowFocus.css) is not the browser's to say. It draws one after
// a key and none after a press of the pointer, whatever was pressed since: a window opened by a press took
// its button's from it — Enter does it, and nothing said so —, and one so opened and closed with Esc left a
// ring about what had opened it. Decided here for every window and menu.
import { byKeys } from "./menuKeys";

const WORDED = ".m-modal :is(.m-green, .m-red, .m-plain, .m-outline)";
const writing = (at: HTMLElement) => at.isContentEditable || at.matches("input, textarea, select");

// Kept until the focus goes elsewhere: not as the browser's own window is left, and come back to.
function marked(at: HTMLElement, mark: "ring" | "quiet") {
  at.dataset[mark] = "";
  const off = () => {
    if (document.activeElement === at) return;
    delete at.dataset[mark];
    at.removeEventListener("blur", off);
  };
  at.addEventListener("blur", off);
}

/** Gives the focus back to what a window or a menu was opened from as it closes: with no ring there where that was by a
 * press of the pointer (keys: whether by a key), however it was closed. */
export function giveBack(to: HTMLElement | null | undefined, keys: boolean) {
  if (!to?.isConnected) return;
  if (!keys && !writing(to)) marked(to, "quiet");
  to.focus({ preventScroll: true });
}

/** Goes to a button by a key, its ring about it: a browser draws none after a key pressed with ⌃ or ⌘. */
export function goTo(to: HTMLElement | null | undefined) {
  if (!to) return;
  marked(to, "ring");
  to.focus({ preventScroll: true });
}

/** Rings a window's button that has the focus otherwise than by a press on it: as the window opened, or came to its next step. */
export function followRing() {
  let pressed: Element | null = null;
  let left: Element | null = null;
  document.addEventListener("pointerdown", (event) => (pressed = event.target instanceof Element ? event.target.closest("button") : null), true);
  document.addEventListener("keydown", () => (pressed = null), true);
  window.addEventListener("blur", () => (left = document.activeElement));
  document.addEventListener("focusin", ({ target }) => {
    const again = target === left;
    left = null;
    if (again || !(target instanceof HTMLElement) || target === pressed || "quiet" in target.dataset || !target.matches(WORDED)) return;
    if (!byKeys()) marked(target, "ring");
  }, true);
}
