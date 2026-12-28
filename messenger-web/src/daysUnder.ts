// The days' names of a conversation's list, out of the way while a pill stands
// where they come to rest (the new messages', the search's): one that has come
// to the list's top, or passes there, isn't seen under it (days.css).
import { useEffect, type RefObject } from "react";

import { narrow } from "./phone";

// How far down the pill reaches.
const REACH = 40;

export function useDaysUnder(box: RefObject<HTMLElement | null>, pill: boolean, drawn: unknown) {
  useEffect(() => {
    const list = box.current;
    if (!list || !pill) return;
    const days = [...list.querySelectorAll<HTMLElement>(".m-day")];
    const watch = new IntersectionObserver((seen) => {
      for (const { target, boundingClientRect, rootBounds } of seen) target.toggleAttribute("data-under", boundingClientRect.top < (rootBounds?.top ?? 0));
    }, { root: list, rootMargin: `-${REACH}px 0px 0px 0px`, threshold: [0, 1] });
    for (const day of days) watch.observe(day);
    return () => {
      watch.disconnect();
      for (const day of days) day.removeAttribute("data-under");
    };
  }, [pill, drawn]);
}

// How long after a phone's list stops the name over its messages goes.
const RESTS = 1500;

/** On a phone, where a name at the list's top is over the words of whatever message stands there, it is there while the
 * list moves and gone once it rests; one in its own place, on its line, stays (days.css). */
export function useDaysRest(box: RefObject<HTMLElement | null>, drawn: unknown) {
  useEffect(() => {
    const list = box.current;
    if (!list) return;
    const days = () => list.querySelectorAll<HTMLElement>(".m-day");
    let timer = 0;
    const rests = () => {
      if (!narrow()) return;
      for (const day of days()) {
        const line = day.previousElementSibling?.getBoundingClientRect(), at = day.getBoundingClientRect();
        day.toggleAttribute("data-rests", Boolean(line && line.bottom < at.top + at.height / 2 - 2));
      }
    };
    const moves = () => {
      for (const day of list.querySelectorAll(".m-day[data-rests]")) day.removeAttribute("data-rests");
      window.clearTimeout(timer);
      timer = window.setTimeout(rests, RESTS);
    };
    timer = window.setTimeout(rests, RESTS);
    list.addEventListener("scroll", moves, { passive: true });
    return () => (window.clearTimeout(timer), list.removeEventListener("scroll", moves));
  }, [drawn]);
}
