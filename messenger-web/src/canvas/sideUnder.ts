// What stands beside a canvas, a list or a list's version — its details, its history, its automations, an item — is 330
// wide at least. Where that would leave the canvas or the list less than a conversation keeps beside a pane, whatever the
// window's width, it stands under it, as on a phone (canvasSide.css, list/board.css).
import { useLayoutEffect, useRef, useState } from "react";

import { CONVERSATION } from "../paneRoom";
import { useNarrow } from "../phone";

const SIDE = 330;

/** What the box that holds both is given. */
export function useSideUnder() {
  const ref = useRef<HTMLDivElement>(null);
  const [tight, setTight] = useState(false);
  const phone = useNarrow();
  useLayoutEffect(() => {
    const box = ref.current;
    if (!box) return;
    // Hidden, it says nothing of its width.
    const measure = () => box.clientWidth > 0 && setTight(box.clientWidth < SIDE + CONVERSATION);
    const sized = new ResizeObserver(measure);
    sized.observe(box);
    measure();
    return () => sized.disconnect();
  }, []);
  return { ref, "data-under": phone || tight ? "" : undefined };
}
