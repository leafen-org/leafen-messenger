// A name typed by hand that is several people's, groups' or channels' — or the words several of their names begin with —
// is framed in the box, a question at its corner: it calls on nobody as it stands, and pressed, it lists whom it may be
// (useSuggestions.tsx). The words stay the box's own, the frames drawn over them; one whose words change is gone.
import { useLayoutEffect, useRef, useState, type RefObject } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";

import type { Words } from "./words";

/** Where such a name stands in the box, and its words with their mark. */
export type Unsure = { range: Range; said: string };

type Frame = { of: Unsure; start: number; top: number; width: number; height: number };

export function UnsureNames({ t, editor, names, onAsk }: { t: Words; editor: RefObject<HTMLElement | null>; names: Unsure[]; onAsk: (one: Unsure) => void }) {
  const over = useRef<HTMLDivElement>(null), [frames, setFrames] = useState<Frame[]>([]);
  useLayoutEffect(() => {
    const box = editor.current, layer = over.current;
    if (!box || !layer || names.length === 0) return setFrames([]);
    const place = () => {
      Object.assign(layer.style, { left: `${box.offsetLeft}px`, top: `${box.offsetTop}px`, width: `${box.clientWidth}px`, height: `${box.clientHeight}px` });
      const from = layer.getBoundingClientRect(), edge = sidesOf(from).start;
      setFrames(names.filter(({ range, said }) => box.contains(range.startContainer) && range.toString() === said).flatMap((of) => {
        const at = [...of.range.getClientRects()].at(-1);
        return at ? [{ of, start: Math.abs(sidesOf(at).start - edge), top: at.top - from.top, width: at.width, height: at.height }] : [];
      }));
    };
    place();
    const watch = new MutationObserver(place), sized = new ResizeObserver(place);
    watch.observe(box, { childList: true, characterData: true, subtree: true });
    sized.observe(box);
    box.addEventListener("scroll", place, { passive: true });
    return () => {
      watch.disconnect();
      sized.disconnect();
      box.removeEventListener("scroll", place);
    };
  }, [names]);
  if (names.length === 0) return null;
  return <div ref={over} className="m-unsure-names">{frames.map(({ of, start, top, width, height }, at) => (
    <button key={at} type="button" tabIndex={-1} className="m-unsure" aria-label={t("nameFitsSeveral", { name: of.said })} style={{ insetInlineStart: start, top, width, height }}
      onMouseDown={(event) => event.preventDefault()} onClick={() => onAsk(of)}>
      <i aria-hidden="true">?</i>
    </button>
  ))}</div>;
}
