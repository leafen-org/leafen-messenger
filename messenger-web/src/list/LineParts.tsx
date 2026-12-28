// What stands in a list's line beside its values: the circle of what is done,
// an empty cell's mark, and the name of an item being made.
import { fieldEnter, fieldGivesUp, imeComposing } from "@leafen/shared-web/fieldKeyBoundary";
import * as I from "../icons";
import type { Words } from "../words";
import { KINDS, kindOf } from "./fieldKinds";
import { HOLDS, type Column } from "./model";

/** The circle that says an item is done, pressed to say so; one of a version is only read. */
export function DoneMark({ t, on, chosen, onSet }: { t: Words; on: boolean; chosen?: boolean; onSet?: (on: boolean) => void }) {
  return (
    <button type="button" role="checkbox" className="m-list-done" data-chosen={chosen ? "" : undefined} aria-checked={on} disabled={!onSet} aria-label={t("markComplete")}
      onClick={(event) => (event.stopPropagation(), onSet?.(!on))}>
      {on && <I.Check size={12} />}
    </button>
  );
}

/** What an empty cell shows, faint: the kind of value it waits for. */
export function BlankMark({ column }: { column: Column }) {
  const Mark = HOLDS[column.type] === "user" ? I.Person : KINDS.find(([kind]) => kind === kindOf(column))?.[2];
  return Mark && HOLDS[column.type] ? <span className="m-cell-mark"><Mark size={16} /></span> : null;
}

/** The new item's name while the server makes it: Enter goes on to the
 * next, Esc leaves it unnamed, and leaving it keeps what was typed. */
export function NewItem({ t, typed, onType, onEnd }: { t: Words; typed: string; onType: (typed: string) => void; onEnd: (ended: "next" | "kept" | "dropped") => void }) {
  return (
    <input
      autoFocus
      className="m-list-new"
      aria-label={t("untitledItem")}
      placeholder={t("untitledItem")}
      value={typed}
      onChange={(event) => onType(event.target.value)}
      onBlur={() => onEnd("kept")}
      onKeyDown={(event) => {
        event.stopPropagation();
        if (imeComposing(event)) return;
        if (fieldEnter(event)) (event.preventDefault(), onEnd("next"));
        else if (fieldGivesUp(event)) onEnd("dropped");
      }}
    />
  );
}
