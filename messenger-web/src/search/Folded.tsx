// The words of a found message as its card shows them: their first line alone, "… 더 보기" right after
// it where they go on, all of them once asked for.
import { useLayoutEffect, useRef, useState, type ReactNode, type RefObject } from "react";

import { sidesOf } from "@leafen/shared-web/readingSides";
import type { Words } from "../words";

// The room its "…" takes after a first line shorter than those under it.
const DOTS = 18;

// How far the words of a box's first line reach, from where its lines begin.
function firstLine(box: HTMLElement): number {
  const words = document.createTreeWalker(box, NodeFilter.SHOW_TEXT), drawn: DOMRect[] = [];
  for (const each = new Range(); words.nextNode(); ) {
    each.selectNodeContents(words.currentNode);
    drawn.push(...[...each.getClientRects()].filter((one) => one.width > 0));
  }
  if (drawn.length === 0) return 0;
  const top = Math.min(...drawn.map((one) => one.top));
  const line = drawn.filter((one) => one.top < top + 14).map(sidesOf);
  return Math.max(...line.map((one) => one.end)) - sidesOf(box.getBoundingClientRect()).start;
}

export function Folded({ t, text, children }: { t: Words; text: RefObject<HTMLSpanElement | null>; children: ReactNode }) {
  const [whole, setWhole] = useState(false);
  const [more, setMore] = useState(false);
  const line = useRef<HTMLSpanElement>(null);
  useLayoutEffect(() => {
    const box = text.current;
    if (!line.current || !box || whole) return;
    const look = () => {
      box.style.width = "";
      const goesOn = box.scrollHeight > box.clientHeight + 2;
      setMore(goesOn);
      if (goesOn) box.style.width = `${Math.ceil(firstLine(box)) + DOTS}px`;
    };
    look();
    // Another width folds elsewhere.
    const sized = new ResizeObserver(look);
    sized.observe(line.current);
    return () => (sized.disconnect(), void (box.style.width = ""));
  }, [whole, children, more]);
  return (
    <span ref={line} className="m-search-said" data-folded={whole ? undefined : ""}>
      <span ref={text} className="m-search-text">{children}</span>
      {(more || whole) && <button type="button" className="m-link-button m-search-more" aria-expanded={whole} onClick={() => setWhole(!whole)}>{t(whole ? "cardLess" : "showMore")}</button>}
    </span>
  );
}
