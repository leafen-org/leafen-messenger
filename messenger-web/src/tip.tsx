// The dark bubble that says what something is as the pointer rests on it or the
// keys come to it: over it, its point at its middle, or under it where it is
// near the window's top, and beside a tab of the rail. A button's name is said
// by the page's one layer (Tips.tsx); what says more than words — who reacted —
// opens one of its own (useTip).
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type FocusEvent, type MouseEvent, type PointerEvent, type ReactNode, type TouchEvent } from "react";
import { createPortal } from "react-dom";
import { sidesOf } from "@leafen/shared-web/readingSides";

import { narrow } from "./phone";
import "./tips.css";

/** How long the pointer rests on something before it is said. */
export const RESTS = 500;
/** On what is looked over quickly: a reaction, the tools over a message. */
export const RESTS_SHORT = 300;
export const RESTS_TOOLS = 80;
// How long a finger is held on something, as on a message (phone.ts).
const HOLDS = 450;
// Between a tip and what it is of, and the least it keeps from the window's edges.
const GAP = 8;
const EDGE = 4;
// What stands this near the window's top has its tip under it: the bars at the top of a page and of its panes.
const TOP_BARS = 140;

type Place = { side: "over" | "under" | "beside"; box: CSSProperties; point: CSSProperties };

function placed(at: Element, box: HTMLElement): Place {
  const of = at.getBoundingClientRect(), width = box.offsetWidth, height = box.offsetHeight;
  const { start, end } = sidesOf(of), middle = (start + end) / 2;
  const keepsIn = (from: number, size: number, whole: number) => Math.max(EDGE, Math.min(from, whole - size - EDGE));
  if (at.closest(".m-rail")) {
    const top = keepsIn(of.top + of.height / 2 - height / 2, height, window.innerHeight);
    return { side: "beside", box: { insetInlineStart: end + GAP, top }, point: { top: of.top + of.height / 2 - top } };
  }
  const over = of.top - GAP - height >= EDGE, under = of.bottom + GAP + height <= window.innerHeight - EDGE;
  const bar = of.top < TOP_BARS && !at.closest(".m-tools, .m-tabs");
  const side = (bar ? under || !over : !over && under) ? "under" : "over";
  const from = keepsIn(middle - width / 2, width, window.innerWidth);
  // Where neither side has room for all of it (a long list of names in a low window), as much of it as there is.
  const top = side === "under" ? of.bottom + GAP : Math.max(EDGE, of.top - GAP - height);
  return { side, box: { insetInlineStart: from, top }, point: { insetInlineStart: Math.max(14, Math.min(middle - from, width - 14)) } };
}

/** The bubble at something, moved with its own size. One the pointer may go on to and press in is a window of its own (named). */
export function TipBubble({ at, id, className, named, children }: { at: Element; id?: string; className?: string; named?: string; children: ReactNode }) {
  const own = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState<Place | null>(null);
  useLayoutEffect(() => {
    const box = own.current;
    if (!box) return;
    const set = () => setPlace(placed(at, box));
    set();
    const sized = new ResizeObserver(set);
    sized.observe(box);
    return () => sized.disconnect();
  }, [at]);
  return createPortal(
    <div ref={own} id={id} role={named ? "group" : "tooltip"} aria-label={named} className={`m-tip${className ? ` ${className}` : ""}`} data-side={place?.side} style={place?.box ?? { visibility: "hidden" }}>
      {children}
      <span className="m-tip-point" style={place?.point} />
    </div>,
    document.body,
  );
}

/** Lets go of a tip as what it is of goes from the page or moves under it. */
export function useTipGone(at: Element | null, close: () => void) {
  useEffect(() => {
    if (!at) return;
    const looks = window.setInterval(() => !at.isConnected && close(), 200);
    const moved = (event: Event) => event.target instanceof Node && event.target.contains(at) && close();
    window.addEventListener("scroll", moved, { capture: true, passive: true });
    window.addEventListener("blur", close);
    return () => {
      window.clearInterval(looks);
      window.removeEventListener("scroll", moved, { capture: true });
      window.removeEventListener("blur", close);
    };
  }, [at]);
}

/** A tip of its own on something: as the pointer rests on it, as the keys come to it, and held by a finger on a phone,
 * where the press the hold ends in does nothing and the next touch anywhere takes it away. */
export function useTip(rests: number) {
  const [at, setAt] = useState<HTMLElement | null>(null);
  const timer = useRef(0);
  const held = useRef(false);
  const soon = (element: HTMLElement, wait: number, then?: () => void) => {
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => (setAt(element), then?.()), wait);
  };
  const close = useCallback(() => {
    window.clearTimeout(timer.current);
    setAt(null);
  }, []);
  useEffect(() => () => window.clearTimeout(timer.current), []);
  useTipGone(at, close);
  useEffect(() => {
    if (!at || !held.current) return;
    document.addEventListener("touchstart", close, { capture: true, passive: true });
    return () => document.removeEventListener("touchstart", close, { capture: true });
  }, [at]);
  return {
    at,
    close,
    on: {
      onPointerEnter: (event: PointerEvent<HTMLElement>) => event.pointerType === "mouse" && soon(event.currentTarget, rests),
      onPointerLeave: (event: PointerEvent<HTMLElement>) => event.pointerType === "mouse" && close(),
      onFocus: (event: FocusEvent<HTMLElement>) => event.currentTarget.matches(":focus-visible") && soon(event.currentTarget, rests),
      onBlur: () => !held.current && close(),
      onTouchStart: (event: TouchEvent<HTMLElement>) => {
        held.current = false;
        soon(event.currentTarget, HOLDS, () => {
          held.current = true;
          navigator.vibrate?.(10);
        });
      },
      onTouchMove: () => !held.current && window.clearTimeout(timer.current),
      onTouchEnd: () => !held.current && window.clearTimeout(timer.current),
      onTouchCancel: () => !held.current && window.clearTimeout(timer.current),
      onContextMenu: (event: MouseEvent<HTMLElement>) => narrow() && event.preventDefault(),
      // The press a hold ends in is the hold's.
      onClickCapture: (event: MouseEvent<HTMLElement>) => {
        if (!held.current) return;
        held.current = false;
        event.preventDefault();
        event.stopPropagation();
      },
    },
  };
}
