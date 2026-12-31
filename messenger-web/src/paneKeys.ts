// Where the keys go as what stands beside closes. A thread, a profile, the keyboard shortcuts, the split view, the half
// beside a list: closed by its ✕ or its ←, the button pressed goes with it, and nothing on the screen would have the
// keys. They go back to what it was opened from, as a window's do (dialogFocus.ts): a thread's to its message, what a
// list led to to its row there. Kept in one place, however it is closed; what has taken them since keeps them.
import { useLayoutEffect, useRef } from "react";
import { fieldEnter } from "@leafen/shared-web/fieldKeyBoundary";

import { focusBack, focusBefore, type Before } from "./dialogFocus";
import { boxComing, focusHere, focusMessage, hasKeys, letBoxGo, type Boxes } from "./focusPlaces";
import { giveBack } from "./focusRing";
import { byKeys } from "./menuKeys";
import { MESSAGE_ROWS, rowWith } from "./messageRows";
import { phoneKeys } from "./phone";

// The row of a list whose own is open beside it, and any of its rows.
const CHOSEN = ':is([aria-current="true"], .m-todo-picked)';
const ROW = ':is([data-key], [role="listitem"], .m-search-card)';

// A list's row takes the keys, one that is no stop of theirs for now alone: Enter opens it again as a press does. Pressed,
// it has none, as before: they go to what it opens.
function restOn(row: HTMLElement) {
  if (!row.hasAttribute("tabindex")) {
    const enter = (event: KeyboardEvent) => {
      if (event.target === row && fieldEnter(event) && !event.repeat) (event.preventDefault(), row.click());
    };
    const pressed = () => row.blur();
    row.tabIndex = -1;
    row.addEventListener("keydown", enter);
    row.addEventListener("pointerdown", pressed);
    row.addEventListener("blur", () => {
      row.removeAttribute("tabindex");
      row.removeEventListener("keydown", enter);
      row.removeEventListener("pointerdown", pressed);
    }, { once: true });
  }
  giveBack(row, byKeys());
}

const lost = () => !boxComing() && !hasKeys() && !phoneKeys();

/** Closes what a list led to beside it: with nothing beside the list then, the keys are on the row it was opened from, or
 * the list's first where that one is no longer shown. */
export function closeBeside(close: () => void) {
  const row = document.querySelector<HTMLElement>(`.m-list-pane ${CHOSEN}`);
  letBoxGo();
  close();
  const alone = () => lost() && !document.querySelector(".m-panel :is(.m-view, .m-thread)");
  requestAnimationFrame(() => {
    if (row?.isConnected && alone()) return restOn(row);
    // What it was opened from comes first (useKeysBack).
    requestAnimationFrame(() => {
      const first = alone() && document.querySelector<HTMLElement>(`.m-list-pane ${ROW}`);
      if (first) restOn(first);
    });
  });
}

// What a search found here is read anew as it is gone back to: the one opened from it is there once that is.
function onceRead() {
  const until = performance.now() + 3000;
  const look = () => {
    if (!lost()) return;
    const row = document.querySelector<HTMLElement>(`.m-search-here ${CHOSEN}`);
    if (row) restOn(row);
    else if (document.querySelector(".m-search-here") && performance.now() < until) requestAnimationFrame(look);
  };
  look();
}

// The message what had the keys was on, drawn anew since: a thread is as a pane over it closes.
function rowAgain(was: HTMLElement | null): HTMLElement | null {
  const ts = was?.closest<HTMLElement>(MESSAGE_ROWS)?.dataset.ts;
  return ts ? document.querySelector<HTMLElement>(`${was!.closest(".m-thread") ? ".m-thread" : ".m-view"} :is(${rowWith(ts)})`) : null;
}

let opens = 0;

/** open: what a pane shows, undefined while it is closed — not while another stands over it. box: the one of it that takes
 * the keys as it opens. of: the message a thread is of, and what that stands in: the keys go back to it there. */
export function useKeysBack(open: string | undefined, box?: Boxes, of?: { ts: string; within: string }) {
  const now = useRef<string>(undefined);
  const from = useRef<{ open: string; before: Before; of: typeof of }>(undefined);
  // Before what it draws takes them for a field of its own.
  if (open !== undefined && from.current?.open !== open) from.current = { open, before: focusBefore(null), of };
  useLayoutEffect(() => {
    now.current = open;
    if (open === undefined) return;
    opens += 1;
    const { before, of: message } = from.current!;
    return () => {
      now.current = undefined;
      // Opened for another already, that one's stays.
      if (from.current?.open === open) from.current = undefined;
      const then = opens;
      requestAnimationFrame(() => {
        if (now.current !== undefined) return;
        if (box) letBoxGo(box);
        if (!lost()) return;
        // Another came in its place: what a search found here, gone back to, has the one it was opened from.
        if (opens !== then) return onceRead();
        if (message) return focusMessage(message.ts, message.within, focusHere);
        // Opened from a small window over it, a name's card or a menu: what that was opened from, where it is there and seen.
        const under = before.menuOf?.isConnected && before.menuOf.checkVisibility({ visibilityProperty: true, opacityProperty: true }) ? before.menuOf : null;
        giveBack(focusBack(before, () => under ?? rowAgain(before.at) ?? rowAgain(before.menuOf)), before.keys);
        if (!hasKeys()) focusHere();
      });
    };
  }, [open]);
}
