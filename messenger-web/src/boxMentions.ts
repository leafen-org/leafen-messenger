// The people, groups, calls and channels named in a box look as they will once it is sent, while they are words there
// still (richtext.ts): their colors a highlight the browser paints, as the addresses' (boxAddresses.ts), and the round
// ground behind each drawn under the box, so its lines are left as they are under an input method and a name comes
// apart a letter at a time.
import { useEffect, useLayoutEffect, useRef, type RefObject } from "react";

import { namesIn } from "./richtext";

// By what they call on: someone, a group or a channel; and everyone who is here.
const NAMED = "m-named";
const CALLING = "m-calling";
type Named = { range: Range; calling: boolean };
const boxes = new Map<HTMLElement, Named[]>();

function paint() {
  const all = [...boxes.values()].flat();
  for (const [name, calling] of [[NAMED, false], [CALLING, true]] as const) {
    const ranges = all.filter((one) => one.calling === calling).map((one) => one.range);
    if (ranges.length > 0) CSS.highlights.set(name, new Highlight(...ranges));
    else CSS.highlights.delete(name);
  }
}

/** The names picked that stand in a box, where they are. */
function mentionsIn(box: HTMLElement, picked: Record<string, string>): Named[] {
  if (Object.keys(picked).length === 0) return [];
  const found: Named[] = [];
  const walker = document.createTreeWalker(box, NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    if (node.parentElement?.closest('a, [contenteditable="false"]')) continue;
    for (const { at, end, token } of namesIn(node.textContent ?? "", picked)) {
      const range = document.createRange();
      range.setStart(node, at);
      range.setEnd(node, end);
      found.push({ range, calling: /^<!(?!subteam)/.test(token) });
    }
  }
  return found;
}

/** Draws the names picked in a box while it is there. */
export function useBoxMentions(editor: RefObject<HTMLElement | null>, picked: Record<string, string>) {
  const now = useRef(picked);
  now.current = picked;
  const again = useRef<() => void>(undefined);
  useEffect(() => {
    const box = editor.current;
    if (!box) return;
    const painted = typeof Highlight !== "undefined" && Boolean(CSS.highlights);
    const ground = document.createElement("div");
    ground.className = "m-box-grounds";
    ground.setAttribute("aria-hidden", "true");
    let frame = 0;
    const place = () => {
      const named = boxes.get(box) ?? [];
      if (named.length === 0) return ground.remove();
      if (!ground.isConnected) box.before(ground);
      Object.assign(ground.style, { left: `${box.offsetLeft}px`, top: `${box.offsetTop}px`, width: `${box.clientWidth}px`, height: `${box.clientHeight}px` });
      const from = ground.getBoundingClientRect();
      ground.replaceChildren(...named.flatMap(({ range, calling }) => [...range.getClientRects()].map((at) => {
        const one = document.createElement("span");
        if (calling) one.className = "m-calling-ground";
        Object.assign(one.style, { left: `${at.left - from.left}px`, top: `${at.top - from.top}px`, width: `${at.width}px`, height: `${at.height}px` });
        return one;
      })));
    };
    const look = () => {
      frame = 0;
      const found = mentionsIn(box, now.current);
      if (found.length === 0 && !boxes.has(box)) return;
      if (found.length > 0) boxes.set(box, found);
      else boxes.delete(box);
      if (painted) paint();
      place();
    };
    const soon = () => void (frame ||= requestAnimationFrame(look));
    again.current = soon;
    const watch = new MutationObserver(soon);
    watch.observe(box, { childList: true, characterData: true, subtree: true });
    const sized = new ResizeObserver(place);
    sized.observe(box);
    box.addEventListener("scroll", place, { passive: true });
    look();
    return () => {
      watch.disconnect();
      sized.disconnect();
      box.removeEventListener("scroll", place);
      cancelAnimationFrame(frame);
      ground.remove();
      if (boxes.delete(box) && painted) paint();
    };
  }, []);
  useLayoutEffect(() => again.current?.(), [picked]);
}
