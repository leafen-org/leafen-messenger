// How often a schedule starts a workflow: the ways its window offers for the
// day it first starts on, and each said as that day has it ("every week on
// Saturday", "the last Friday of each month"), there and in the line that says
// what starts it.
import { weekdayName } from "../remindSay";
import { messengerLanguage, type Word, type Words } from "../words";
import type { Trigger } from "./model";

/** The days of the week as a schedule keeps them, 0 for Sunday. */
export const WEEK = ["sun", "mon", "tue", "wed", "thu", "fri", "sat"];
/** The most a schedule counts: apart its starts are, and in all (the server's MostAgain). */
export const MOST_AGAIN = 999;

/** What about how often it comes again a way of its own sets, all put back. */
export const PLAIN: Partial<Trigger> = { days: undefined, interval: undefined, week: undefined, until: undefined, times: undefined, week_start: undefined };

const lastOfMonth = (day: Date) => new Date(day.getFullYear(), day.getMonth() + 1, 0).getDate();
/** Which of its month's days of the week a day is: the first (1) to the fourth, or the last (-1) — of a day
 * that is both, the last, unless it was the fourth that was meant. */
export function weekOf(day: Date, meant?: number): number {
  const nth = Math.ceil(day.getDate() / 7), last = day.getDate() + 7 > lastOfMonth(day);
  return nth > 4 || last && meant !== 4 ? -1 : nth;
}
/** Every one of them it is. */
export const weeksOf = (day: Date): number[] => [...new Set([weekOf(day, 4), weekOf(day)])];

/** Whether some month, or year, is without the date a schedule starts on. */
export const missedDate = (trigger: Trigger, day: Date): boolean =>
  trigger.every === "monthly" && !trigger.week && day.getDate() > 28 || trigger.every === "yearly" && day.getMonth() === 1 && day.getDate() === 29;

const NTH: Record<number, Word> = { 1: "wfOnFirst", 2: "wfOnSecond", 3: "wfOnThird", 4: "wfOnFourth", [-1]: "wfOnLast" };
/** The day of a month it starts on: its date, or which of the month's days of the week. */
export const monthDay = (t: Words, week: number, day: Date): string =>
  (week ? t(NTH[week] ?? "wfOnLast", { weekday: weekdayName(day.getDay()) }) : t("wfOnDay", { day: day.getDate() }));

/** How often it starts, by the day it first does. */
export function sayOften(t: Words, trigger: Trigger, day: Date): string {
  const language = messengerLanguage(), count = Math.max(1, trigger.interval ?? 1), one = count === 1;
  const said = (() => {
    switch (trigger.every) {
      case "daily":
        return one ? t("wfDaily") : t("wfDaysEach", { count });
      case "weekdays":
        return t("wfWeekdays");
      case "weekly": {
        const on = trigger.days?.length ? trigger.days : [WEEK[day.getDay()]!];
        // In the order of a week, as the window's buttons and a calendar have them.
        const days = new Intl.ListFormat(language, { type: "conjunction" }).format([0, 1, 2, 3, 4, 5, 6].filter((at) => on.includes(WEEK[at]!)).map((at) => weekdayName(at)));
        return one ? t("wfWeeklyOn", { days }) : t("wfWeeksOn", { count, days });
      }
      case "monthly": {
        const on = monthDay(t, trigger.week ?? 0, day);
        return one ? t("wfMonthlyOn", { on }) : t("wfMonthsOn", { count, on });
      }
      case "yearly": {
        const date = new Intl.DateTimeFormat(language, { month: "long", day: "numeric" }).format(day);
        return one ? t("wfYearlyOn", { date }) : t("wfYearsOn", { count, date });
      }
    }
    return t("wfOnce");
  })();
  const until = trigger.until ? new Date(`${trigger.until}T00:00`) : null;
  if (until && !Number.isNaN(until.getTime())) return t("wfOftenUntil", { often: said, date: new Intl.DateTimeFormat(language, { dateStyle: "long" }).format(until) });
  return trigger.times ? t("wfOftenTimes", { often: said, count: trigger.times }) : said;
}

/** When a schedule next starts after a time, both as the clock of its own time zone has them, first when it first
 * does; null where it starts no more: the server's Next. */
export function nextStart(trigger: Trigger, first: Date, after: Date): Date | null {
  const month = first.getMonth(), day = first.getDate(), { week, times } = trigger;
  const on = (month: number, day: number) => new Date(first.getFullYear(), month, day, first.getHours(), first.getMinutes());
  // The date in a month, its last where it is without it.
  const dated = (month: number) => on(month, Math.min(day, lastOfMonth(on(month, 1))));
  const weekly = (days: string[]) => (turn: number) => {
    const lead = (first.getDay() - Math.max(0, WEEK.indexOf(trigger.week_start ?? "mon")) + 7) % 7;
    return Array.from({ length: 7 }, (_, add) => on(month, day - lead + turn * 7 + add)).filter((at) => days.includes(WEEK[at.getDay()]!));
  };
  const nth = (month: number) => {
    const last = lastOfMonth(on(month, 1)), away = (from: number, to: number) => (to - from + 7) % 7;
    return on(month, week! < 0 ? last - away(first.getDay(), on(month, last).getDay()) : 1 + away(on(month, 1).getDay(), first.getDay()) + (week! - 1) * 7);
  };
  // Of each way, about how many days a turn of it is, and when it starts in one.
  const ways: Record<string, [number, (turn: number) => Date[]]> = {
    daily: [1, (turn) => [on(month, day + turn)]],
    weekdays: [7, weekly(WEEK.slice(1, 6))],
    weekly: [7, weekly(trigger.days?.length ? trigger.days : [WEEK[first.getDay()]!])],
    monthly: [31, (turn) => [(week ? nth : dated)(month + turn)]],
    yearly: [366, (turn) => [dated(month + turn * 12)]],
  };
  const [days, starts] = ways[trigger.every ?? ""] ?? [1, (turn) => (turn ? [] : [first])], apart = Math.max(1, trigger.interval ?? 1), end = trigger.until ? new Date(`${trigger.until}T23:59:59`) : null;
  // Those gone by are passed over at once, but where they are counted.
  const gone = times ? 0 : Math.max(0, Math.floor((after.getTime() - first.getTime()) / 864e5 / days / apart) - 1);
  for (let turn = gone, count = 0; turn < gone + MOST_AGAIN + 2; turn++) {
    for (const at of starts(turn * apart)) {
      if (at < first) continue;
      if (times && ++count > times || end && at > end) return null;
      if (at > after) return at;
    }
  }
  return null;
}

/** The ways offered, by their names here, each with what it sets. */
export const offered = (day: Date): [string, Partial<Trigger>][] => [
  ["once", { ...PLAIN, every: "once" }],
  ["daily", { ...PLAIN, every: "daily" }],
  ["weekdays", { ...PLAIN, every: "weekdays" }],
  ["weekly", { ...PLAIN, every: "weekly" }],
  ["nth", { ...PLAIN, every: "monthly", week: weekOf(day) }],
  ["monthly", { ...PLAIN, every: "monthly" }],
  ["yearly", { ...PLAIN, every: "yearly" }],
];
/** Which of those a schedule is; "" for one of its maker's own. */
export function offeredOne(trigger: Trigger, day: Date): string {
  const { days, week } = trigger;
  if ((trigger.interval ?? 1) > 1 || trigger.until || trigger.times) return "";
  switch (trigger.every ?? "once") {
    case "weekly":
      return !days?.length || days.length === 1 && days[0] === WEEK[day.getDay()] ? "weekly" : "";
    case "monthly":
      return !week ? "monthly" : week === weekOf(day) ? "nth" : "";
  }
  return trigger.every || "once";
}
