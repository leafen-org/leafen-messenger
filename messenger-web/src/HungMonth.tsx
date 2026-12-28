// Where a month to pick a day from lies by its field: under it, or over it
// where there is more room, whole or scrolled there. It lies over whatever the
// field is in — a window whose fields scroll cuts none of it off — and goes
// with the field as that scrolls (byField.ts).
import { useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";

import { seenFoot, stayByField } from "./byField";

export function HungMonth(props: {
  // The field as it shows.
  by: () => Element | null | undefined;
  // Its end at the field's, over the field's last few points, as a field typed in has it; else its start at the field's, clear of it.
  toEnd?: boolean;
  // A press in it leaves the keys where they are, in the field.
  keepFocus?: boolean;
  children: ReactNode;
}) {
  const month = useRef<HTMLSpanElement>(null);
  const [place, setPlace] = useState<CSSProperties>({});
  useLayoutEffect(() => {
    const own = month.current;
    if (!own) return;
    const gap = props.toEnd ? -4 : 4;
    const lie = () => {
      const at = props.by()?.getBoundingClientRect();
      if (!at) return;
      const below = seenFoot() - at.bottom - gap, above = at.top - gap;
      const up = below < own.scrollHeight && above > below, room = up ? above : below;
      const { start, end } = sidesOf(at), widest = window.innerWidth - 8;
      setPlace({
        insetInlineStart: Math.max(8, props.toEnd ? Math.min(end, widest) - own.offsetWidth : Math.min(start, widest - own.offsetWidth)),
        maxHeight: room,
        overflowY: own.scrollHeight > room ? "auto" : "visible",
        ...(up ? { bottom: window.innerHeight - at.top + gap } : { top: at.bottom + gap }),
      });
    };
    lie();
    // Its weeks may be more as it is turned.
    const sized = new ResizeObserver(lie);
    if (own.firstElementChild) sized.observe(own.firstElementChild);
    const end = stayByField(own, lie);
    return () => (sized.disconnect(), end());
  }, []);
  return <span ref={month} className="m-hung-month" style={place} onMouseDown={props.keepFocus ? (event) => event.preventDefault() : undefined}>{props.children}</span>;
}
