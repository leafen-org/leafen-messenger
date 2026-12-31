// A filter of the directory's channels that is found by typing, as the
// "워크스페이스" and "조직" filters are: its list opens under a field ("예:
// Acme Inc") whose words narrow it, the first one shown taken by Enter; a
// group's name stands over the choices it holds.
import { useState } from "react";

import { fieldEnter } from "@leafen/shared-web/fieldKeyBoundary";
import { foundByName } from "@leafen/shared-web/soNamed";
import * as I from "./icons";
import { Menu } from "./Under";
import type { Words } from "./words";

export type FindChoice = { value: string; label: string; group?: string };

export function FindPick(props: {
  t: Words;
  // What the button says when nothing narrows the list, and what it says
  // for the choice made (pressed).
  label: string;
  value: string;
  choices: FindChoice[];
  onPick: (value: string) => void;
}) {
  const { t } = props;
  const [open, setOpen] = useState(false);
  const [find, setFind] = useState("");
  const shown = foundByName(props.choices, find, (one) => one.label, (one) => one.group);
  const chosen = props.choices.find((one) => one.value === props.value && one.value !== "");
  const close = () => (setOpen(false), setFind(""));
  const pick = (value: string) => (close(), props.onPick(value));
  return (
    <span className="m-pick">
      <button type="button" className={`m-pick-button${chosen ? " m-pressed" : ""}`} aria-expanded={open} onClick={() => (open ? close() : setOpen(true))}>
        {chosen?.label ?? props.label}
        <I.Caret size={14} />
      </button>
      {open && (
        <Menu className="m-pick-menu m-find-pick" onClose={close}>{() => <>
          <label className="m-find-pick-field">
            <I.Search size={14} />
            <input
              autoFocus
              value={find}
              placeholder={t("findPickHint")}
              onChange={(event) => setFind(event.target.value)}
              onKeyDown={(event) => fieldEnter(event) && shown[0] && pick(shown[0].value)}
            />
          </label>
          {shown.map((one, at) => (
            <div key={one.value} role="none">
              {one.group && one.group !== shown[at - 1]?.group && <div className="m-menu-group">{one.group}</div>}
              <button type="button" role="menuitemradio" aria-checked={one.value === props.value} onClick={() => pick(one.value)}>
                <span className="m-pick-check">{one.value === props.value && <I.Check size={14} />}</span>
                <span>{one.label}</span>
                {at === 0 && <kbd>Enter</kbd>}
              </button>
            </div>
          ))}
        </>}</Menu>
      )}
    </span>
  );
}
