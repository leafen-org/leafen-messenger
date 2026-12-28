// A cell chosen in a list's table has its own field waiting in it, unseen, with the focus: what is typed goes on after
// what the cell says, or finds in its picker, from the first key on, in the one field it is written in. The table itself
// takes no text, and an input method makes letters only in what does: its first key came as a letter of its own, and the
// syllable was apart ("바로" read "ㅂㅏ로"). Until something is typed the table's keys are the table's.
import { useLayoutEffect, useRef, type RefObject } from "react";

import { takesWordsAlone } from "@leafen/shared-web/waitingWords";

type Field = HTMLInputElement | HTMLTextAreaElement;
/** The table it waits in, where the table finds it, and what it does as it is typed in. */
export type Waiting = { grid: RefObject<HTMLElement | null>; field: RefObject<Field | null>; typed: () => void };

/** Keeps a cell's field waiting while `wait` is given: it takes the focus from the table alone, and gives it back as it goes. */
export function useWaiting(field: RefObject<Field | null>, wait: Waiting | undefined) {
  const now = useRef(wait);
  now.current = wait;
  useLayoutEffect(() => {
    const own = field.current;
    if (!wait || !own) return;
    const place = wait.field;
    place.current = own;
    const atEnd = () => own.setSelectionRange(own.value.length, own.value.length);
    const itsOwn = takesWordsAlone(own);
    const chosen = () => own.selectionStart !== own.value.length && atEnd();
    own.addEventListener("select", chosen);
    if (document.activeElement === wait.grid.current) own.focus({ preventScroll: true });
    return () => {
      itsOwn();
      own.removeEventListener("select", chosen);
      if (place.current === own) place.current = null;
    };
  }, [Boolean(wait)]);
  useLayoutEffect(() => {
    const own = field.current;
    return () => void (now.current && document.activeElement === own && now.current.grid.current?.focus({ preventScroll: true }));
  }, []);
}
