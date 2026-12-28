// Where a huddle's window stands (huddle.css): clear over the box messages are
// written in, as the corner's card does (earlyCard.ts), until it is moved; then
// where it was left — how far its end and its foot are from the screen's —, kept
// for the person. Its head drags it, and the arrows move it with the focus on its
// name, 20px a press and 100px with ⇧. A screen too small for the place draws it
// at that screen's edge, and it is back there as there is room again.
import { useRef, useState, type CSSProperties, type KeyboardEvent, type MouseEvent, type PointerEvent } from "react";
import { aheadKey, backKey, fromStart, sidesOf } from "@leafen/shared-web/readingSides";

import { keep, keptJSON } from "../kept";
import { narrow } from "../phone";

type Place = { end: number; foot: number };
const KEPT = "huddleWindow";
// How near the screen's edges it comes, and its top: under the bar along it (huddle.css has the same).
const EDGE = 8;
const TOP = 48;

const known = (place: Partial<Place> | null): Place | null => (Number.isFinite(place?.end) && Number.isFinite(place?.foot) ? (place as Place) : null);
const between = (least: number, value: number, most: number) => Math.round(Math.max(least, Math.min(value, most)));

/** A place as it can be taken by a box of this size on this screen. */
const on = (box: HTMLElement, place: Place): Place => ({
  end: between(EDGE, place.end, window.innerWidth - box.offsetWidth - EDGE),
  foot: between(EDGE, place.foot, window.innerHeight - box.offsetHeight - TOP),
});
const now = (box: HTMLElement): Place => {
  const at = box.getBoundingClientRect();
  return { end: window.innerWidth - sidesOf(at).end, foot: window.innerHeight - at.bottom };
};
const styleOf = (place: Place) => ({ "--huddle-end": `${place.end}px`, "--huddle-foot": `${place.foot}px` });

/** still: it fills the screen, and isn't moved. */
export function useWindowPlace(still: boolean) {
  const own = useRef<HTMLElement>(null);
  const [place, setPlace] = useState(() => known(keptJSON<Partial<Place> | null>(KEPT, null)));
  const leave = (at: Place) => {
    setPlace(at);
    keep(KEPT, JSON.stringify(at));
  };
  const stays = () => still || narrow();
  const pressed = (target: EventTarget) => target instanceof Element && target.closest("button:not(.m-huddle-move)");
  return {
    own,
    style: place ? (styleOf(place) as CSSProperties) : undefined,
    head: {
      // The caret stays in the box being written in, and no words are chosen as it goes.
      onMouseDown: (event: MouseEvent) => !pressed(event.target) && event.preventDefault(),
      onPointerDown: (event: PointerEvent<HTMLElement>) => {
        const box = own.current;
        if (!box || event.button !== 0 || stays() || pressed(event.target)) return;
        const head = event.currentTarget;
        const from = now(box);
        const [x, y] = [fromStart(event.clientX), event.clientY];
        let last: Place | null = null;
        const move = (next: globalThis.PointerEvent) => {
          last = on(box, { end: from.end - (fromStart(next.clientX) - x), foot: from.foot - (next.clientY - y) });
          for (const [name, value] of Object.entries(styleOf(last))) box.style.setProperty(name, value);
        };
        const up = () => {
          head.removeEventListener("pointermove", move);
          head.removeEventListener("pointerup", up);
          head.removeEventListener("pointercancel", up);
          if (last) leave(last);
        };
        // Held by the head, so what it passes over — a page of an app's — takes none of it.
        head.setPointerCapture(event.pointerId);
        head.addEventListener("pointermove", move);
        head.addEventListener("pointerup", up);
        head.addEventListener("pointercancel", up);
      },
    },
    onKeyDown: (event: KeyboardEvent) => {
      const step = event.shiftKey ? 100 : 20;
      const by = { ArrowUp: { end: 0, foot: step }, ArrowDown: { end: 0, foot: -step }, [aheadKey()]: { end: -step, foot: 0 }, [backKey()]: { end: step, foot: 0 } }[event.key];
      const box = own.current;
      if (!by || !box || stays() || event.altKey || event.ctrlKey || event.metaKey) return;
      event.preventDefault();
      const at = now(box);
      leave(on(box, { end: at.end + by.end, foot: at.foot + by.foot }));
    },
  };
}
