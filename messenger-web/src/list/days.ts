// A list's days in words, wherever one is shown: its cells, its filters, the
// card of a link to it. And the days a view is filtered by, some of which go
// on with the calendar — today, this week —, by the same rules as the server's
// (messenger/listdoc/days.go): the reader's day, and weeks from Sunday on, as
// a month is drawn (Calendar.tsx).
import { useEffect, useState } from "react";

import type { Word } from "../words";

// Its numbers in the order the language puts them: 2026/12/28, 12/28/2026.
const orders = new Map<string, Intl.DateTimeFormat>();
function numbered(language: string): Intl.DateTimeFormat {
  let order = orders.get(language);
  if (!order) orders.set(language, (order = new Intl.DateTimeFormat(language, { year: "numeric", month: "2-digit", day: "2-digit", calendar: "gregory", numberingSystem: "latn" })));
  return order;
}

/** A day as a column shows it ("2026-12-13", or the first and last of several). */
export function dayWords(language: string, day: string, format?: string): string {
  return day
    .split(":")
    .map((one) => {
      const [year, month, date] = one.split("-").map(Number);
      if (!year || !month || !date) return one;
      const at = new Date(year, month - 1, date);
      const two = (n: number) => String(n).padStart(2, "0");
      switch (format) {
        case "DD/MM/YYYY":
          return `${two(date)}/${two(month)}/${year}`;
        case "MM/DD/YYYY":
          return `${two(month)}/${two(date)}/${year}`;
        case "YYYY/MM/DD":
          return `${year}/${two(month)}/${two(date)}`;
        case "MMMM DD, YYYY":
        case "DD MMMM YYYY":
          return new Intl.DateTimeFormat(language, { dateStyle: "long" }).format(at);
        default:
          return numbered(language).formatToParts(at).filter(({ type }) => type !== "literal").map(({ value }) => value).join("/");
      }
    })
    .join(" – ");
}

/** A day as a cell and a filter hold it. */
export const written = (at: Date) => `${at.getFullYear()}-${String(at.getMonth() + 1).padStart(2, "0")}-${String(at.getDate()).padStart(2, "0")}`;

/** The day it is, as a cell holds one. */
export const today = () => written(new Date());

/** The day it is, told anew once it is another. */
export function useToday(): string {
  const [day, setDay] = useState(today);
  useEffect(() => {
    const timer = window.setInterval(() => setDay(today()), 60_000);
    return () => window.clearInterval(timer);
  }, []);
  return day;
}

/** The days that go on with the calendar, what each is called, and its first and last from today on. */
export const RELATIVE: Record<string, { word: Word; from: (weekday: number) => number; to: (weekday: number) => number }> = {
  today: { word: "today", from: () => 0, to: () => 0 },
  yesterday: { word: "yesterday", from: () => -1, to: () => -1 },
  tomorrow: { word: "tomorrow", from: () => 1, to: () => 1 },
  this_week: { word: "thisWeek", from: (weekday) => -weekday, to: (weekday) => 6 - weekday },
  next_week: { word: "nextWeek", from: (weekday) => 7 - weekday, to: (weekday) => 13 - weekday },
  last_week: { word: "lastWeek", from: (weekday) => -7 - weekday, to: (weekday) => -1 - weekday },
};

const DAY = /^\d{4}-\d{2}-\d{2}$/;
/** The first and last of a day or a run of them ("2026-12-13:2026-12-15"); null for words that are none. */
function daysOf(word: string): [string, string] | null {
  const [from = "", to = from] = word.split(":");
  return DAY.test(from) && DAY.test(to) ? [from, to] : null;
}

function daysNamed(word: string, now: string): [string, string] | null {
  const relative = RELATIVE[word];
  if (!relative) return daysOf(word);
  const [year, month, date] = now.split("-").map(Number) as [number, number, number];
  const weekday = new Date(year, month - 1, date).getDay();
  return [relative.from(weekday), relative.to(weekday)].map((off) => written(new Date(year, month - 1, date + off))) as [string, string];
}

/** The operators days are compared by; the rest are asked of a cell's words. */
export const BY_DAY = ["is", "is_not", "less", "greater"];

/** The day a cell of a time (made, changed) stands on for the reader. */
export const dayAt = (seconds: number) => written(new Date(seconds * 1000));

/** Whether a cell's day, or run of them, is as a filter says: of the days it
 * names, before the first or after the last of them. */
export function fitsDay(cell: string, operator: string, word: string, now: string): boolean {
  const named = daysNamed(word, now), held = daysOf(cell);
  const among = Boolean(named && held && held[0] <= named[1] && held[1] >= named[0]);
  if (operator === "is") return among;
  if (operator === "is_not") return !among;
  return Boolean(named && held && (operator === "less" ? held[0] < named[0] : held[0] > named[1]));
}
