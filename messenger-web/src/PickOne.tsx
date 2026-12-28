// One chosen of a few that stand in a row — a page's tabs, the pills over a
// list —: each a button of its own, or, where the row has no room for them,
// the chosen one alone, the others in the menu under it ("전체 ▾").
import { useLayoutEffect, useRef, useState, type ReactNode, type RefObject } from "react";

import * as I from "./icons";
import { Under } from "./Under";

/** Whether a box is narrower than `than` now. */
export function useSlim(box: RefObject<HTMLElement | null>, than: number): boolean {
  const [slim, setSlim] = useState(false);
  useLayoutEffect(() => {
    const own = box.current;
    if (!own) return;
    const look = () => own.clientWidth > 0 && setSlim(own.clientWidth < than);
    look();
    const sized = new ResizeObserver(look);
    sized.observe(own);
    return () => sized.disconnect();
  }, [than]);
  return slim;
}

/** Whether a row folds its choice: narrower than `least`, or than all that stands in it takes in the reader's
 * language, which is measured as it is drawn whole, anew for other words (`said`). */
export function useFold(row: RefObject<HTMLElement | null>, least: number, said: string): boolean {
  const [folded, setFolded] = useState(false);
  const taken = useRef({ said: "", room: 0 });
  useLayoutEffect(() => {
    const own = row.current;
    if (!own) return;
    const look = () => {
      if (!own.clientWidth) return;
      if (taken.current.said !== said) {
        if (folded) return setFolded(false);
        // As wide as all of it on a line makes the row, for a moment nothing is drawn in.
        const { width, maxWidth } = own.style;
        Object.assign(own.style, { width: "max-content", maxWidth: "none" });
        taken.current = { said, room: Math.ceil(own.getBoundingClientRect().width) };
        Object.assign(own.style, { width, maxWidth });
      }
      setFolded(own.clientWidth < least || own.clientWidth < taken.current.room);
    };
    look();
    const sized = new ResizeObserver(look);
    sized.observe(own);
    return () => sized.disconnect();
  }, [least, said, folded]);
  return folded;
}

export function PickOne<Key extends string>({ picks, on, onPick, folded, tabs, className, label }: {
  picks: readonly (readonly [Key, string])[];
  on: Key | undefined;
  onPick: (key: Key) => void;
  folded: boolean;
  // Tabs of a page, rather than pills.
  tabs?: boolean;
  className?: string;
  // What its menu is called.
  label: string;
}) {
  const [open, setOpen] = useState(false);
  const said = tabs ? (one: Key) => ({ role: "tab", "aria-selected": on === one }) : (one: Key) => ({ "aria-pressed": on === one });
  if (!folded || picks.length < 2)
    return picks.map(([key, words]) => <button key={key} type="button" className={className} {...said(key)} onClick={() => onPick(key)}>{words}</button>) as ReactNode;
  return (
    <span className="m-menu-holder m-pick-one">
      <button type="button" className={className} aria-pressed={tabs ? undefined : "true"} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>
        {picks.find(([key]) => key === on)?.[1] ?? label} <I.Caret size={12} />
      </button>
      {open && (
        <Under label={label} onClose={() => setOpen(false)}>
          {picks.map(([key, words]) => (
            <button key={key} type="button" role="menuitemradio" aria-checked={on === key} onClick={() => (setOpen(false), onPick(key))}>
              <span className="m-menu-check">{on === key && <I.Check size={14} />}</span>
              <span className="m-menu-words">{words}</span>
            </button>
          ))}
        </Under>
      )}
    </span>
  );
}

/** A page's tabs, with what stands after them. Narrow, the one open stands alone (PickOne). */
export function PageTabs<Key extends string>({ label, tabs, on, onPick, className = "m-tabs", tabClass, children }: {
  label: string; tabs: readonly (readonly [Key, string])[]; on: Key | undefined; onPick: (key: Key) => void; className?: string; tabClass?: string; children?: ReactNode;
}) {
  const row = useRef<HTMLDivElement>(null);
  const folded = useFold(row, 480, tabs.map(([, words]) => words).join("|"));
  const pick = <PickOne tabs label={label} picks={tabs} on={on} onPick={onPick} folded={folded} className={tabClass} />;
  return <div className={className} role={folded && tabs.length > 1 ? undefined : "tablist"} ref={row}>{pick}{children}</div>;
}
