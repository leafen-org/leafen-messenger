// A day one may type, as a scheduled message's or a status's: out of use the
// field says today, tomorrow or the date, in use the whole date to type over,
// a month beside it to pick from. The month opens at a press, or at ↓ or
// Enter: come to by Tab, the field alone is there to type in, nothing of the
// window covered. ↓ goes into the month, to its day, for the arrows to go from
// day to day and Enter to pick; Esc there closes the month alone and gives the
// field the keys back. What is typed is taken at Enter and as the field is left
// (writtenTimes.tsx); Esc goes back to the day before. Nothing lies under the
// month, so a press beside it is what it is on.
import { useLayoutEffect, useRef, useState, type FocusEvent } from "react";
import { fieldEnter, fieldGivesUp, imeComposing } from "@leafen/shared-web/fieldKeyBoundary";

import { MonthPicker, sayDay, startOfDay } from "./Calendar";
import { HungMonth } from "./HungMonth";
import * as I from "./icons";
import { readDay } from "./readWhen";
import type { Words } from "./words";
import { useWritten, wasLeft, type WrittenTimes } from "./writtenTimes";

export function DayField(props: {
  t: Words;
  language: string;
  label: string;
  value: Date;
  // The first day that can be picked, and what is said of one typed before it where not that it is gone.
  min: Date;
  early?: string;
  // The last, where there is one, and what is said of one after it.
  max?: { day: Date; late: string };
  times: WrittenTimes;
  onPick: (day: Date) => void;
}) {
  const { t, language, min, max } = props;
  const [open, setOpen] = useState(false);
  // Whether the month was gone into by the keys.
  const [inside, setInside] = useState(false);
  const box = useRef<HTMLInputElement>(null);
  const whole = new Intl.DateTimeFormat(language, { dateStyle: "long" });
  const value = startOfDay(props.value);
  const written = useWritten(props.times, (words) => {
    const day = readDay(words, language, true);
    if (!day) return t("dayUnread", { example: whole.format(value) });
    if (day < startOfDay(min)) return props.early ?? t("dayPast");
    return max && day > startOfDay(max.day) ? max.late : day;
  }, props.onPick);
  // Whether the field has the keys: it says the whole date then.
  const [using, setUsing] = useState(false);
  // The whole of it is there to type over: as the keys come, and as the press that brought them ends.
  const pressed = useRef(false);
  useLayoutEffect(() => {
    if (using) box.current?.select();
  }, [using]);
  // A day pressed in the month leaves the field without taking what was typed.
  const picked = useRef(false);
  const take = (words: string) => {
    if (!words.trim() || words === whole.format(value)) written.drop();
    else written.take(words);
  };
  const shut = () => {
    setInside(false);
    setOpen(false);
  };
  const leave = () => {
    setUsing(false);
    shut();
  };
  // Left for its own month, or for the field from there, it is in use still.
  const left = (event: FocusEvent) => {
    if (!wasLeft(event.target) || event.currentTarget.contains(event.relatedTarget)) return;
    leave();
    if (!picked.current) take(box.current?.value ?? "");
    picked.current = false;
  };
  // A day picked by the keys leaves them in the field, all its words there to type over.
  const again = useRef(false);
  useLayoutEffect(() => {
    if (!again.current) return;
    again.current = false;
    box.current?.focus();
    box.current?.select();
  });
  return (
    <span className="m-date-field" onBlur={left}>
      <span className={`m-pick-field m-date-typed${written.wrong ? " m-wanting" : ""}`}>
        <I.Calendar size={16} />
        <input
          ref={box}
          aria-label={props.label}
          aria-haspopup="dialog"
          aria-invalid={written.wrong || undefined}
          placeholder={t("pickDate")}
          value={written.words ?? (using ? whole.format(value) : sayDay(t, language, value))}
          onFocus={() => {
            pressed.current = true;
            setUsing(true);
            setInside(false);
          }}
          onClick={(event) => {
            if (pressed.current) event.currentTarget.select();
            pressed.current = false;
            setOpen(true);
          }}
          onChange={(event) => written.write(event.target.value)}
          onKeyDown={(event) => {
            // An input method's own keys, words still in the making.
            if (imeComposing(event)) return;
            if (event.key === "ArrowDown" || (!open && written.words === null && fieldEnter(event))) {
              event.preventDefault();
              setOpen(true);
              if (event.key !== "ArrowDown") return;
              // The month begins at the day typed.
              if (written.words !== null) take(event.currentTarget.value);
              setInside(true);
            } else if (fieldEnter(event)) {
              event.preventDefault();
              take(event.currentTarget.value);
            } else if (fieldGivesUp(event) && (open || written.words !== null)) {
              // The month and what was typed go; the window it is in stays.
              event.preventDefault();
              setOpen(false);
              written.drop();
            }
          }}
        />
        <I.Caret size={14} />
      </span>
      {open && (
        // A press in the month keeps the field in use.
        <HungMonth by={() => box.current?.parentElement} toEnd keepFocus>
          <MonthPicker
            key={String(inside)}
            takesKeys={inside}
            onLeave={() => (shut(), box.current?.focus())}
            t={t}
            language={language}
            value={value}
            min={min}
            max={max?.day}
            beside
            onPick={(day) => {
              written.drop();
              props.onPick(day);
              if (inside && document.activeElement !== box.current) {
                again.current = true;
                return shut();
              }
              // Picked, the field is done with, and says the day as out of use.
              leave();
              picked.current = document.activeElement === box.current;
              box.current?.blur();
            }}
          />
        </HungMonth>
      )}
    </span>
  );
}
