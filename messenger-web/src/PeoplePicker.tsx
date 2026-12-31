// Picking some of a list by name: a field whose words list who matches below it
// — over the window it is in, never cut off by its edge or its scrolling —,
// each pick kept as a chip with its ✕ (Enter takes the marked one; the chips by
// their keys, chipPick.ts).
import { useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { fieldEnter, imeComposing } from "@leafen/shared-web/fieldKeyBoundary";
import { sidesOf } from "@leafen/shared-web/readingSides";

import * as I from "./icons";
import type { Words } from "./words";
import { useChipPick } from "./chipPick";
import { apartIn, calledBy, soCalledFirst } from "./peopleNames";

// place is the workspace a channel is of, or what tells a direct message's
// person from another of the name, said after the name in the list and on its
// chip. shut is why one isn't picked: it stands in the list with it, and stays
// where it is pressed.
export type Choice = { id: string; name: string; icon?: ReactNode; note?: string; place?: string; shut?: string };

// The most a list opened before a name is typed shows, scrolled through.
const LISTED = 50;

export function PeoplePicker(props: {
  t: Words;
  label: string;
  placeholder: string;
  choices: Choice[];
  picked: string[];
  autoFocus?: boolean;
  onPick: (ids: string[]) => void;
  // Told what is typed, for choices found as it is (a page of them).
  onWords?: (words: string) => void;
  // The most that may be picked, and what is said when one more is.
  most?: number;
  tooMany?: string;
  // Lists who there is as it is come to or pressed, before anything is typed.
  opens?: boolean;
}) {
  const { t, choices, picked } = props;
  const [words, setWords] = useState("");
  const [marked, setMarked] = useState(0);
  const [open, setOpen] = useState(false);
  const wanted = words.trim().toLowerCase();
  // Two of one name are told apart, in the list and once picked.
  const apart = (one: Choice) => apartIn(one, choices);
  const found = soCalledFirst(choices.filter((one) => !picked.includes(one.id) && calledBy(one, wanted)), words).slice(0, props.opens ? LISTED : 8);
  const at = Math.min(marked, Math.max(found.length - 1, 0));
  const [full, setFull] = useState(false);
  // Where the list stands: under the field, or over it where the screen has no room below.
  const field = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState<CSSProperties | null>(null);
  // Nobody and nothing by what is typed is said; what finds them elsewhere as it is typed says so itself.
  const none = open && wanted !== "" && found.length === 0 && !props.onWords;
  const shown = (open && found.length > 0) || none;
  useLayoutEffect(() => {
    if (!shown) return;
    const put = () => {
      const box = field.current?.getBoundingClientRect();
      // A field not on the screen (its window hidden) lists nowhere.
      if (!box?.width) return setPlace(null);
      const below = window.innerHeight - box.bottom - 8;
      const up = below < 160 && box.top > below;
      const edge = up ? { top: "auto", bottom: window.innerHeight - box.top + 4 } : { top: box.bottom + 4, bottom: "auto" };
      setPlace({ position: "fixed", insetInlineStart: sidesOf(box).start, width: box.width, maxHeight: Math.min(260, (up ? box.top : below) - 4), ...edge });
    };
    put();
    window.addEventListener("scroll", put, true);
    window.addEventListener("resize", put);
    return () => (window.removeEventListener("scroll", put, true), window.removeEventListener("resize", put));
  }, [shown, picked.length]);
  const chips = useChipPick(picked.length, (at) => props.onPick(picked.filter((_, other) => other !== at)));
  const take = ({ id, shut }: Choice) => {
    if (shut) return;
    // One past the most isn't taken: why is said where it was picked.
    if (props.most !== undefined && picked.length >= props.most) {
      setFull(true);
      return;
    }
    setFull(false);
    props.onPick([...picked, id]);
    setWords("");
    props.onWords?.("");
    setMarked(0);
    // The list comes back as more is typed (or with ↓), so it covers nothing meanwhile.
    setOpen(false);
  };
  return (
    <div className="m-picker-field">
      <div ref={field} className="m-picker-box">
        {picked.map((id, index) => {
          const one = choices.find((choice) => choice.id === id);
          return (
            <span key={id} className="m-chip" {...chips.chip(index)}>
              {one?.icon}
              {one?.name ?? id}
              {one && (one.place || apart(one)) && <small>{one.place || apart(one)}</small>}
              <button type="button" aria-label={t("removeOne", { name: one?.name ?? id })} onClick={() => props.onPick(picked.filter((other) => other !== id))}><I.Close size={12} /></button>
            </span>
          );
        })}
        <input
          autoFocus={props.autoFocus}
          value={words}
          role="combobox"
          aria-expanded={open && found.length > 0}
          aria-label={props.label}
          placeholder={picked.length ? "" : props.placeholder}
          onFocus={() => props.opens && setOpen(true)}
          onClick={() => props.opens && setOpen(true)}
          {...chips.words}
          onBlur={() => (chips.leave(), setOpen(false))}
          onChange={(event) => {
            setWords(event.target.value);
            props.onWords?.(event.target.value);
            setMarked(0);
            setOpen(props.opens || Boolean(event.target.value.trim()));
          }}
          onKeyDown={(event) => {
            // Enter that ends a composed letter picks nothing.
            if (chips.keys(event) || imeComposing(event)) return;
            if (fieldEnter(event) && open && found[at]) {
              event.preventDefault();
              take(found[at]);
            } else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
              event.preventDefault();
              if (!open) setOpen(true);
              else if (found.length) setMarked((at + (event.key === "ArrowDown" ? 1 : -1) + found.length) % found.length);
            } else if (event.key === "Escape" && open) {
              event.stopPropagation();
              setOpen(false);
            }
          }}
        />
      </div>
      {shown && place && createPortal(
        <div className="m-menu m-picker-list m-picker-over" role="listbox" style={place}>
          {none && <p className="m-menu-note" role="status">{t("nothingFound")}</p>}
          {found.map((one, i) => (
            <button
              key={one.id}
              ref={i === at && i > 0 ? (row) => row?.scrollIntoView({ block: "nearest" }) : undefined}
              type="button"
              role="option"
              aria-selected={i === at}
              aria-disabled={one.shut ? true : undefined}
              onMouseDown={(event) => {
                event.preventDefault();
                take(one);
              }}
            >
              {one.icon}
              <span>{one.name}</span>
              {one.place && <small>{one.place}</small>}
              {[...new Set([one.shut, one.note, apart(one)])].map((words) => words && <small key={words}>{words}</small>)}
              {props.opens && i === at && !one.shut && <span className="m-suggest-enter">{t("enterKey")}</span>}
            </button>
          ))}
        </div>,
        document.body,
      )}
      {full && props.tooMany && <p className="m-start-error" role="status">{props.tooMany}</p>}
    </div>
  );
}
