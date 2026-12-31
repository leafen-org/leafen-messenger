// A choice from a list in a window: the field shows what is chosen and opens
// its list under it (SelectList.tsx); one that searches is typed into, its list
// keeping to the items with the words. Arrows and more keys (selectKeys.ts) move
// through the list, Enter takes, Esc and a press beside close it — in a label
// too, which would otherwise open it again. What is typed only finds: left without a choice, the
// one before stays. A time is typed for itself (TimeField.tsx).
import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";

import { fieldEnter, imeComposing } from "@leafen/shared-web/fieldKeyBoundary";
import { foundByName } from "@leafen/shared-web/soNamed";
import * as I from "./icons";
import { asTyped } from "./peopleNames";
import { SelectList, type Choice, type Foot, type Lies } from "./SelectList";
import { useSelectKeys } from "./selectKeys";
import { InPlace } from "./Under";

export type { Choice, Foot } from "./SelectList";

export function SelectField(props: Omit<Lies, "times"> & {
  id?: string;
  label: string;
  value: string;
  options: Choice[];
  onChange: (value: string) => void;
  search?: boolean;
  disabled?: boolean;
  // What the field says while nothing is chosen; and of what is, where that isn't its name in the list (a reminder's time).
  placeholder?: string;
  said?: string;
  // Drawn before it in the field, whatever is chosen (알림 정보's bell); a choice's own icon is the choice's.
  mark?: ReactNode;
  foot?: Foot;
  // Asked for by a press that already said what for: its list is open as it appears.
  opened?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [typed, setTyped] = useState("");
  const [at, setAt] = useState(0);
  const field = useRef<HTMLDivElement>(null);
  const chosen = props.options.find((one) => one.value === props.value);
  const shown = open && props.search ? foundByName(props.options, typed, (one) => asTyped(one.label), (one) => one.part) : props.options;
  const openList = () => {
    setTyped("");
    setAt(Math.max(props.inMessage ? -1 : 0, props.options.findIndex((one) => one.value === props.value)));
    setOpen(true);
  };
  useEffect(() => {
    if (!props.opened) return;
    field.current?.querySelector<HTMLElement>("input, button")?.focus();
    openList();
  }, []);
  const pick = (one: Choice | undefined) => {
    if (one) props.onChange(one.value);
    setOpen(false);
  };
  const goTo = useSelectKeys();
  // A space that was one of the letters typed; its key let go is no press of the field.
  const spaced = useRef(false);
  const keys = (event: KeyboardEvent) => {
    // An input method's own keys, words still in the making.
    if (imeComposing(event)) return;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      if (!open) return openList();
      setAt((now) => Math.max(0, Math.min(shown.length - 1, now + (event.key === "ArrowDown" ? 1 : -1))));
    } else if (fieldEnter(event) && open) {
      event.preventDefault();
      pick(shown[at]);
    } else if (event.key === "Escape" && open) {
      // The list alone goes; the window it is in stays.
      event.preventDefault();
      setOpen(false);
    } else if (open) {
      const to = goTo(event, shown.map((one) => one.label), at, Boolean(props.search));
      if (to === null) return;
      event.preventDefault();
      spaced.current = event.key === " ";
      setAt(to);
    }
  };
  const expanded = { role: "combobox", "aria-expanded": open, "aria-haspopup": "listbox" as const, "aria-label": props.label, disabled: props.disabled };
  return (
    // In a label, a press in the list or beside it would go on to the field
    // and open the list again: only the field's own press is its.
    <div ref={field} className={`m-select${props.small ? " m-select-small" : ""}${open ? " m-select-open" : ""}`}
      onClickCapture={(event) => event.target !== field.current?.firstElementChild && event.preventDefault()}>
      {props.search ? (
        <input
          id={props.id}
          {...expanded}
          value={open ? typed : (chosen?.label ?? "")}
          placeholder={chosen?.label ?? props.placeholder}
          onClick={() => !open && openList()}
          onChange={(event) => {
            if (!open) openList();
            setTyped(event.target.value);
            setAt(0);
          }}
          onKeyDown={keys}
        />
      ) : (
        <button id={props.id} type="button" {...expanded} onClick={() => (open ? setOpen(false) : openList())} onKeyDown={keys}
          onKeyUp={(event) => event.key === " " && spaced.current && ((spaced.current = false), event.preventDefault())}>
          {(props.mark ?? chosen?.icon) && <span className="m-select-icon" aria-hidden="true">{props.mark ?? chosen?.icon}</span>}
          {props.said ?? chosen?.label ?? props.placeholder ?? ""}
        </button>
      )}
      {props.search && !open && chosen?.icon && <span className="m-select-icon" aria-hidden="true">{chosen.icon}</span>}
      <span className="m-select-caret" aria-hidden="true"><I.Caret size={16} /></span>
      {open && (
        // By its control, not the line it stands on.
        <InPlace onClose={() => setOpen(false)}>{() => (
          <SelectList label={props.label} by={() => field.current?.firstElementChild ?? field.current} options={shown} value={props.value} at={at} onAt={setAt} onPick={pick}
            small={props.small} inMessage={props.inMessage} listWidth={props.listWidth} listLeast={props.listLeast}
            foot={props.foot && { ...props.foot, onPick: () => (setOpen(false), props.foot?.onPick()) }} />
        )}</InPlace>
      )}
    </div>
  );
}
