// A clock to pick or to type: a list of half hours (quarters, step 15) under
// the field, whole while one types — what is typed is the time itself, one of
// the list's or not, in any way a clock is written (readWhen.ts). Enter and
// leaving the field take it, Esc goes back to the time before. Nothing lies
// under the list, so a press beside it is what it is on: the window's button,
// the field next to it.
import { useEffect, useRef, useState, type KeyboardEvent } from "react";

import { fieldEnter, fieldGivesUp, imeComposing } from "@leafen/shared-web/fieldKeyBoundary";
import { startOfDay } from "./Calendar";
import * as I from "./icons";
import { clockShape } from "./myPrefs";
import { readClock } from "./readWhen";
import { SelectList } from "./SelectList";
import type { Words } from "./words";
import { useWritten, wasLeft, type WrittenTimes } from "./writtenTimes";

const EIGHT = new Date(2026, 0, 1, 20);

export function TimeField(props: {
  t: Words;
  language: string;
  label: string;
  value: Date;
  // The first the list offers.
  min?: Date;
  step?: number;
  times: WrittenTimes;
  // Why a time typed can't be taken; "" where it can.
  refuse?: (at: Date) => string;
  onPick: (at: Date) => void;
}) {
  const { t, language, value } = props;
  const day = startOfDay(value);
  const on = (hour: number, minute: number) => new Date(day.getFullYear(), day.getMonth(), day.getDate(), hour, minute);
  const clock = new Intl.DateTimeFormat(language, clockShape());
  const step = props.step ?? 30, first = props.min?.getTime() ?? -Infinity;
  const listed = Array.from({ length: (24 * 60) / step }, (_, i) => on(0, i * step)).filter((at) => at.getTime() >= first);
  const [open, setOpen] = useState(false);
  const [at, setAt] = useState(-1);
  // Whether the arrows, rather than what is typed or where the pointer lies, say what Enter takes.
  const byArrows = useRef(false);
  const box = useRef<HTMLSpanElement>(null);
  const shown = clock.format(value);
  const written = useWritten(props.times, (words) => {
    const said = readClock(words, language);
    if (!said) return t("timeUnread", { example: clock.format(EIGHT) });
    const at = on(said.hour, said.minute), why = props.refuse?.(at);
    if (!why) return at;
    // "3:20" with this morning's gone is the afternoon's, where the reader's clock has two of them.
    const later = on(said.hour + 12, said.minute);
    return !said.sure && clock.resolvedOptions().hour12 && !props.refuse?.(later) ? later : why;
  }, props.onPick);
  // Set to another time from elsewhere, what was held here is over.
  const hands = value.getHours() * 60 + value.getMinutes(), was = useRef(hands);
  useEffect(() => {
    if (was.current !== hands && written.wrong) written.drop();
    was.current = hands;
  }, [hands]);
  const openList = (field: HTMLInputElement) => {
    byArrows.current = false;
    setAt(-1);
    setOpen(true);
    field.select();
  };
  const close = () => setOpen(false);
  // Left as it was, or emptied, it is the time it had.
  const take = (words: string) => {
    close();
    if (!words.trim() || words === shown) written.drop();
    else written.take(words);
  };
  const pick = (value: string) => {
    close();
    written.drop();
    props.onPick(new Date(Number(value)));
  };
  const keys = (event: KeyboardEvent<HTMLInputElement>) => {
    // An input method's own keys, words still in the making.
    if (imeComposing(event)) return;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      if (!open) return openList(event.currentTarget);
      byArrows.current = true;
      const from = at < 0 ? listed.findIndex((one) => one.getTime() === value.getTime()) : at;
      setAt(Math.max(0, Math.min(listed.length - 1, from + (event.key === "ArrowDown" ? 1 : -1))));
    } else if (fieldEnter(event) && (open || written.words !== null)) {
      event.preventDefault();
      const arrowed = open && byArrows.current ? listed[at] : undefined;
      if (arrowed) pick(String(arrowed.getTime()));
      else take(event.currentTarget.value);
    } else if (fieldGivesUp(event) && open) {
      // The list alone goes; the window it is in stays.
      event.preventDefault();
      close();
      written.drop();
    }
  };
  return (
    <span ref={box} className={`m-pick-field m-time-field${written.wrong ? " m-wanting" : ""}`}>
      <I.Clock size={16} />
      <span className="m-select">
        <input
          role="combobox"
          aria-expanded={open}
          aria-haspopup="listbox"
          aria-label={props.label}
          aria-invalid={written.wrong || undefined}
          value={written.words ?? shown}
          placeholder={shown}
          onClick={(event) => !open && openList(event.currentTarget)}
          onChange={(event) => {
            byArrows.current = false;
            setAt(-1);
            setOpen(true);
            written.write(event.target.value);
          }}
          onKeyDown={keys}
          onBlur={(event) => wasLeft(event.currentTarget) && take(event.currentTarget.value)}
        />
        <span className="m-select-caret" aria-hidden="true"><I.Caret size={16} /></span>
        {open && (
          <SelectList times label={props.label} by={() => box.current} options={listed.map((one) => ({ value: String(one.getTime()), label: clock.format(one) }))}
            value={String(value.getTime())} at={at} onAt={setAt} onPick={(one) => pick(one.value)} />
        )}
      </span>
    </span>
  );
}
