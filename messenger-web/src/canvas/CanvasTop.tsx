// What stands at a canvas's top in a conversation's tab: its state and its ⋮.
// Its lines go by beside them, and the buttons at the lines' ends under them,
// out of sight and out of reach there (canvasSide.css).
import { useEffect, useRef, useState, type ReactNode, type RefObject } from "react";

export function CanvasTop({ box, children }: { box: RefObject<HTMLDivElement | null>; children: ReactNode }) {
  const own = useRef<HTMLDivElement>(null);
  // Whether its lines have come up to it: its cover and its title have no such buttons.
  const [over, setOver] = useState(false);
  useEffect(() => {
    const page = box.current;
    if (!page) return;
    const look = () => {
      const title = page.querySelector(".m-canvas-words > :first-child");
      if (title && own.current) setOver(title.getBoundingClientRect().bottom < own.current.getBoundingClientRect().bottom);
    };
    look();
    page.addEventListener("scroll", look, { passive: true });
    return () => page.removeEventListener("scroll", look);
  }, [box]);
  return <div ref={own} className="m-canvas-top" data-over={over || undefined}>{children}</div>;
}
