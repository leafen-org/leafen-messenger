// A list and what stands at its end: beside it, or under it where that would leave it too little room (canvas/sideUnder.ts).
import { useLayoutEffect, type ReactNode } from "react";

import { useSideUnder } from "../canvas/sideUnder";

export function ListPage(props: { opened: string; children: ReactNode }) {
  const side = useSideUnder(), isUnder = side["data-under"] !== undefined;
  // Come up from under it, an item's window doesn't cover the line it is of.
  useLayoutEffect(() => {
    const line = props.opened && isUnder && side.ref.current?.querySelector<HTMLElement>(".m-list-line[data-open]");
    const table = line && line.closest<HTMLElement>(".m-list-table");
    if (!line || !table) return;
    const at = line.getBoundingClientRect(), box = table.getBoundingClientRect(), heads = table.querySelector<HTMLElement>(".m-list-heads")?.offsetHeight ?? 0;
    if (at.bottom > box.bottom) table.scrollTop += at.bottom - box.bottom + at.height / 2;
    else if (at.top < box.top + heads) table.scrollTop += at.top - box.top - heads;
  }, [props.opened, isUnder]);
  return <div className="m-list-page" {...side}>{props.children}</div>;
}
