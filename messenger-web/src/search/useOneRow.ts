// A search's filters in one row, whatever their words take in the reader's language and with the names in them: those that
// stand behind 더 보기 as well give way from the last where there is no room for them all. One that is on stays, so that
// it is seen and turned off.
import { useLayoutEffect, useRef, type RefObject } from "react";

function fit(given: HTMLElement) {
  const bar = given.parentElement!, beside = given.previousElementSibling as HTMLElement;
  const [line, ...chips] = [...given.children] as HTMLElement[];
  for (const one of [line!, ...chips]) one.hidden = false;
  for (const one of chips.reverse()) {
    if (bar.clientHeight < beside.offsetHeight * 1.5) break;
    if (one.getAttribute("aria-pressed") !== "true") one.hidden = true;
    line!.hidden = chips.every((each) => each.hidden);
  }
}

/** For what holds the filters that may give way: a line apart, then each. */
export function useOneRow(): RefObject<HTMLSpanElement | null> {
  const given = useRef<HTMLSpanElement>(null);
  // As they are drawn, any of them may be of other words.
  useLayoutEffect(() => void (given.current && fit(given.current)));
  useLayoutEffect(() => {
    const own = given.current, around = own?.parentElement?.parentElement;
    if (!own || !around) return;
    const sized = new ResizeObserver(() => fit(own));
    sized.observe(around);
    return () => sized.disconnect();
  }, []);
  return given;
}
