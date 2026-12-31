// A day to pick: a button that says today, tomorrow or the date and opens a
// month (« a year back, ‹ a month back, › and » ahead; days outside those
// allowed are dim, today ringed). Its keys: the arrows go from day to day and
// week to week, Home and End to the week's ends, Page Up and Down from month to
// month, Enter takes. One may type it in DayField.tsx, and a clock beside it in
// TimeField.tsx.
import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { fieldGivesUp } from "@leafen/shared-web/fieldKeyBoundary";
import { aheadKey, backKey } from "@leafen/shared-web/readingSides";

import { HungMonth } from "./HungMonth";
import * as I from "./icons";
import { InPlace } from "./Under";
import type { Words } from "./words";

const DAY = 86_400_000;

/** Midnight of a day. */
export function startOfDay(at: Date): Date {
  return new Date(at.getFullYear(), at.getMonth(), at.getDate());
}

/** A time's day as a date field writes it (YYYY-MM-DD), in the reader's own
 * time zone — as a list beside it shows the day, both ways one zone. */
export function dayField(seconds: number): string {
  if (!seconds) return "";
  const at = new Date(seconds * 1000);
  return `${at.getFullYear()}-${String(at.getMonth() + 1).padStart(2, "0")}-${String(at.getDate()).padStart(2, "0")}`;
}

/** The second a date field's day begins — or ends, its last — in the
 * reader's own time zone; 0 for none. */
export function fromDayField(day: string, end = false): number {
  const [year, month, date] = day.split("-").map(Number);
  if (!year || !month || !date) return 0;
  return Math.round(new Date(year, month - 1, date, end ? 23 : 0, end ? 59 : 0, end ? 59 : 0).getTime() / 1000);
}

/** A day as a field says it: today, tomorrow, or its whole date. */
export function sayDay(t: Words, language: string, day: Date): string {
  const days = Math.round((startOfDay(day).getTime() - startOfDay(new Date()).getTime()) / DAY);
  return days === 0 ? t("today") : days === 1 ? t("tomorrow") : new Intl.DateTimeFormat(language, { dateStyle: "long" }).format(day);
}

// whole: the day as a date even today and tomorrow, as the pause window says it. A
// value of null is none picked yet: "날짜 선택" stands in it (or what the field asks
// for, empty), its month today's.
export function DateField(props: {
  t: Words;
  language: string;
  label: string;
  value: Date | null;
  min?: Date;
  // The last day that can be picked (a message scheduled, within how far ahead
  // it may be; a DM's history, today), and a calendar before the day's words.
  max?: Date;
  icon?: boolean;
  whole?: boolean;
  empty?: string;
  onPick: (day: Date) => void;
}) {
  const { t, language } = props;
  const [open, setOpen] = useState(false);
  const field = useRef<HTMLButtonElement>(null);
  // The keys go back to the field as its month goes.
  const close = () => {
    setOpen(false);
    field.current?.focus({ preventScroll: true });
  };
  const value = startOfDay(props.value ?? new Date());
  const words = !props.value ? (props.empty ?? t("pickDate")) : props.whole ? new Intl.DateTimeFormat(language, { dateStyle: "long" }).format(value) : sayDay(t, language, value);
  return (
    <span className="m-date-field">
      <button ref={field} type="button" className="m-pick-field" aria-label={`${props.label}: ${words}`} aria-haspopup="dialog" aria-expanded={open} onClick={() => setOpen(!open)}>
        {props.icon && <I.Calendar size={16} />}
        <span>{words}</span>
        <I.Caret size={14} />
      </button>
      {open && (
        <InPlace onClose={close}>{() => (
          <HungMonth by={() => field.current}>
            <MonthPicker t={t} language={language} value={props.value ? value : []} min={props.min} max={props.max} takesKeys onPick={(day) => (close(), props.onPick(day))} />
          </HungMonth>
        )}</InPlace>
      )}
    </span>
  );
}

// value: the day picked, or those picked (a span's two ends); month: the
// month shown, where its window keeps it (onMonth told of each turn); max:
// the last day that can be picked; turns: the arrows of its head — all four,
// or only those back or ahead where two months stand side by side; beside, by a
// field the day is typed in: Tab goes on from the field past it; takesKeys,
// the keys go to its day as it opens; onLeave, Esc in it closes it alone.
// Today is ringed.
export function MonthPicker(props: {
  t: Words;
  language: string;
  value: Date | Date[];
  min?: Date;
  max?: Date;
  month?: Date;
  turns?: "both" | "back" | "ahead";
  beside?: boolean;
  // What stands under the days: "지우기" of the day it has.
  foot?: ReactNode;
  takesKeys?: boolean;
  onLeave?: () => void;
  onMonth?: (month: Date) => void;
  onPick: (day: Date) => void;
}) {
  const { t, language } = props;
  const picks = (Array.isArray(props.value) ? props.value : [props.value]).map((day) => startOfDay(day).getTime());
  const [own, setOwn] = useState(() => new Date(...firstOfMonth(Array.isArray(props.value) ? (props.value[0] ?? new Date()) : props.value)));
  const month = props.month ?? own;
  const first = props.min ? startOfDay(props.min).getTime() : -Infinity;
  const last = props.max ? startOfDay(props.max).getTime() : Infinity;
  const today = startOfDay(new Date()).getTime();
  const move = (months: number) => {
    const next = new Date(month.getFullYear(), month.getMonth() + months, 1);
    if (!props.month) setOwn(next);
    props.onMonth?.(next);
  };
  // Sunday first.
  const lead = month.getDay();
  const count = new Date(month.getFullYear(), month.getMonth() + 1, 0).getDate();
  // A language whose short names are whole words has them by a letter: they would run into each other.
  const names = (weekday: "short" | "narrow") => Array.from({ length: 7 }, (_, i) => new Intl.DateTimeFormat(language, { weekday }).format(new Date(2023, 0, 1 + i)));
  const short = names("short"), weekdays = short.some((name) => name.length > 6) ? names("narrow") : short;
  const full = new Intl.DateTimeFormat(language, { dateStyle: "full" });
  const turns = props.turns ?? "both";
  const stop = props.beside ? -1 : undefined;
  // Tab stops at one of its days: the one the arrows are at, else the one picked, today, or the first allowed.
  const [near, setNear] = useState(0);
  const days = Array.from({ length: count }, (_, i) => new Date(month.getFullYear(), month.getMonth(), i + 1).getTime());
  const allowed = days.filter((at) => at >= first && at <= last);
  const stops = [near, ...picks, today].find((at) => allowed.includes(at)) ?? allowed[0];
  const grid = useRef<HTMLDivElement>(null);
  const goes = useRef(props.takesKeys);
  useEffect(() => {
    if (!goes.current) return;
    goes.current = false;
    grid.current?.querySelector<HTMLElement>(`[data-day="${stops}"]`)?.focus({ preventScroll: true });
  });
  const keys = (event: KeyboardEvent) => {
    if (props.onLeave && fieldGivesUp(event)) {
      event.preventDefault();
      return props.onLeave();
    }
    const from = new Date(Number((event.target as HTMLElement).dataset.day));
    if (Number.isNaN(from.getTime()) || event.altKey || event.ctrlKey || event.metaKey) return;
    const by = (add: number) => new Date(from.getFullYear(), from.getMonth(), from.getDate() + add);
    // A month without the day has it on its last.
    const months = (add: number) => new Date(from.getFullYear(), from.getMonth() + add, Math.min(from.getDate(), new Date(from.getFullYear(), from.getMonth() + add + 1, 0).getDate()));
    const to = event.key === backKey() ? by(-1) : event.key === aheadKey() ? by(1) : event.key === "ArrowUp" ? by(-7) : event.key === "ArrowDown" ? by(7)
      : event.key === "Home" ? by(-from.getDay()) : event.key === "End" ? by(6 - from.getDay()) : event.key === "PageUp" ? months(-1) : event.key === "PageDown" ? months(1) : null;
    if (!to) return;
    event.preventDefault();
    const at = new Date(Math.min(last, Math.max(first, to.getTime())));
    goes.current = true;
    setNear(at.getTime());
    const turned = (at.getFullYear() - month.getFullYear()) * 12 + at.getMonth() - month.getMonth();
    if (turned) move(turned);
  };
  const turn = (label: string, words: string, months: number, shown: boolean) =>
    shown ? <button type="button" className="m-icon-button" tabIndex={stop} aria-label={label} onClick={() => move(months)}>{words}</button> : <span className="m-month-turn-room" />;
  return (
    <div className="m-menu m-month" role="dialog" aria-label={t("date")}>
      <div className="m-month-head">
        {turns === "both" && turn(t("yearBefore"), "«", -12, true)}
        {turn(t("monthBefore"), "‹", -1, turns !== "ahead")}
        <strong>{new Intl.DateTimeFormat(language, { year: "numeric", month: "long" }).format(month)}</strong>
        {turn(t("monthAfter"), "›", 1, turns !== "back")}
        {turns === "both" && turn(t("yearAfter"), "»", 12, true)}
      </div>
      <div ref={grid} className="m-month-grid" onKeyDown={keys}>
        {weekdays.map((name, i) => <span key={i} className="m-month-name">{name}</span>)}
        {Array.from({ length: lead }, (_, i) => <span key={`lead${i}`} />)}
        {days.map((at, i) => {
          const day = new Date(at);
          const picked = picks.includes(at);
          return (
            <button
              key={i}
              type="button"
              data-day={at}
              className={`m-month-day${picked ? " m-picked" : ""}${at === today ? " m-today" : ""}`}
              aria-label={full.format(day)}
              aria-pressed={picked}
              aria-current={at === today ? "date" : undefined}
              tabIndex={stop ?? (at === stops ? 0 : -1)}
              disabled={at < first || at > last}
              onClick={() => props.onPick(day)}
            >
              {i + 1}
            </button>
          );
        })}
      </div>
      {props.foot && <div className="m-month-foot">{props.foot}</div>}
    </div>
  );
}

const firstOfMonth = (day: Date): [number, number, number] => [day.getFullYear(), day.getMonth(), 1];
