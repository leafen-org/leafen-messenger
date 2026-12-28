// A day or a clock written by hand, read as the reader's own language writes
// it — in its digits, its calendar, its words for a month and for a part of the
// day — and as it is written anywhere: 2026-12-30, 20:00, 8 PM. What can't be
// read for sure is null and never a guess: whoever asked says so.

/** One way of writing it: 0 to 9 for any script's digits, one width, one case, nothing unseen in it. */
const plain = (text: string) =>
  text.normalize("NFKC").replace(/\p{Cf}/gu, "").replace(/(?![0-9])\p{Nd}/gu, (digit) => {
    // Each script's ten stand together, its zero first.
    const at = digit.codePointAt(0)!;
    let zero = at;
    while (/\p{Nd}/u.test(String.fromCodePoint(zero - 1))) zero--;
    return String((at - zero) % 10);
  }).toLowerCase().trim();

type YearDay = { year: number; month: number; day: number };
type DayWords = {
  // The reader's own calendar where it isn't the common one: the year, month and day it calls a day.
  own?: (at: Date) => YearDay;
  // Its months' names with their numbers, the longest first.
  months: [string, number][];
  // How it orders a day, a month and a year in numbers.
  order: (keyof YearDay)[];
};
const dayWords = new Map<string, DayWords>();
function dayWordsOf(language: string): DayWords {
  const known = dayWords.get(language);
  if (known) return known;
  const numbers = new Intl.DateTimeFormat(`${language}-u-nu-latn`, { year: "numeric", month: "numeric", day: "numeric" });
  const parts = (at: Date) => numbers.formatToParts(at).filter((part): part is { type: keyof YearDay; value: string } => /^(year|month|day)$/.test(part.type));
  const called = (at: Date) => Object.fromEntries(parts(at).map((part) => [part.type, parseInt(part.value, 10)])) as YearDay;
  // As a whole date says a month ("30 мая") and as it is said by itself ("май").
  const shapes: Intl.DateTimeFormatOptions[] = [{ dateStyle: "long" }, { dateStyle: "medium" }, { month: "long" }, { month: "short" }];
  const months = shapes.flatMap((shape) => {
    const said = new Intl.DateTimeFormat(language, shape);
    return Array.from({ length: 12 }, (_, i): [string, number] => {
      const at = new Date(2026, i, 15);
      return [plain(said.formatToParts(at).find((part) => part.type === "month")?.value ?? "").replace(/\.$/, ""), called(at).month];
    });
  });
  const made = {
    own: numbers.resolvedOptions().calendar === "gregory" ? undefined : called,
    months: months.filter(([name]) => name && !/\d/.test(name)).sort(([one], [other]) => other.length - one.length),
    order: parts(new Date(2026, 11, 22)).map((part) => part.type),
  };
  dayWords.set(language, made);
  return made;
}

/** A day written by hand — its whole date, "12/22", "2026-12-22", a month's
 * name; null for none. A year left out is this one; ahead, for a day still to
 * come, the next where this one's has gone by, as "/remind" has it. */
export function readDay(text: string, language: string, ahead = false): Date | null {
  const words = plain(text);
  const numbers = (words.match(/\d+/g) ?? []).map((digits) => ({ value: Number(digits), long: digits.length >= 3 }));
  const { own, months, order } = dayWordsOf(language);
  const today = new Date();
  const now = own?.(today).year ?? today.getFullYear();
  const wrote: Partial<YearDay> = {};
  const named = months.find(([name]) => words.includes(name))?.[1];
  if (named !== undefined) {
    const yearAt = numbers.findIndex((one) => one.long);
    Object.assign(wrote, { month: named, year: numbers[yearAt]?.value, day: numbers.find((_, i) => i !== yearAt)?.value });
  } else if (numbers.length === 3 && numbers[0].long) {
    Object.assign(wrote, { year: numbers[0].value, month: numbers[1].value, day: numbers[2].value });
  } else if (numbers.length === 2 || numbers.length === 3) {
    order.filter((part) => numbers.length === 3 || part !== "year").forEach((part, i) => (wrote[part] = numbers[i].value));
    // Its last two figures, of this century.
    if (wrote.year !== undefined && wrote.year < 100) wrote.year += now - (now % 100);
  }
  const { month, day } = wrote;
  if (month === undefined || day === undefined) return null;
  const on = (year: number): Date | null => {
    // A year only the common calendar has now, in figures, is that one's.
    if (!own || (named === undefined && Math.abs(year - today.getFullYear()) < 100)) {
      const at = new Date(year, month - 1, day);
      return at.getMonth() === month - 1 && at.getDate() === day ? at : null;
    }
    for (let i = 0; i < 900; i++) {
      const at = new Date(year + today.getFullYear() - now - 1, 0, 1 + i), is = own(at);
      if (is.year === year && is.month === month && is.day === day) return at;
    }
    return null;
  };
  if (wrote.year !== undefined) return on(wrote.year);
  const at = on(now);
  return ahead && at && at < new Date(today.getFullYear(), today.getMonth(), today.getDate()) ? on(now + 1) : at;
}

// The hours a word for a part of the day is said of, the words before or after
// a clock: what the reader's language has for them, and English and Korean,
// which "/remind" reads on every screen too.
const SAID: [string, number, number][] = [
  ["a", 0, 11], ["p", 12, 23], ["새벽", 0, 6], ["아침", 4, 11], ["낮", 11, 17], ["점심", 11, 15], ["저녁", 15, 23], ["밤", 18, 23],
];
// What stands between the figures of a clock or after them.
const MARKS = ["h", "시", "분", "時", "时", "點", "点", "分"];
const bare = (words: string) => words.replace(/\./g, "").replace(/[\s:,]+/g, " ").trim();
type ClockWords = { halves: Map<string, Set<number>>; marks: Set<string> };
const clockWords = new Map<string, ClockWords>();
function clockWordsOf(language: string): ClockWords {
  const known = clockWords.get(language);
  if (known) return known;
  const halves = new Map<string, Set<number>>(), marks = new Set(MARKS);
  const put = (word: string, hour: number) => halves.set(word, (halves.get(word) ?? new Set()).add(hour));
  const shapes: Intl.DateTimeFormatOptions[] = [{ hour12: true }, { hour12: false }, { hour12: true, dayPeriod: "long" }, { hour12: true, dayPeriod: "short" }];
  for (const one of new Set([language, "en", "ko"])) {
    for (const shape of shapes) {
      const clock = new Intl.DateTimeFormat(one, { hour: "numeric", ...shape });
      for (let hour = 0; hour < 24; hour++) {
        for (const { type, value } of clock.formatToParts(new Date(2026, 0, 1, hour))) {
          const word = bare(plain(value));
          if (type === "dayPeriod") put(word, hour);
          else if (type === "literal" && word) marks.add(word);
        }
      }
    }
  }
  for (const [word, from, to] of SAID) for (let hour = from; hour <= to; hour++) put(word, hour);
  const made = { halves, marks };
  clockWords.set(language, made);
  return made;
}

/** A clock written by hand ("5:52", "오전 5:52", "5:52 PM", "저녁 8시 반", "17:05",
 * "1705"), by its hour and minute, and whether it says which half of the day it
 * is in ("5:52" alone is read as the morning's); null for none, and where a
 * word beside it isn't known: it may be the half it was meant in. */
export function readClock(text: string, language: string): { hour: number; minute: number; sure: boolean } | null {
  const words = plain(text).replace(/(\d\s*[시時时點点])\s*[반半]/, "$1 30");
  const figures = words.match(/\d+/g) ?? [];
  const [first = "", second] = figures;
  if (figures.length > 2 || (second !== undefined && (first.length > 2 || (second.length !== 2 && !/\d\s*[분分]/.test(words))))) return null;
  // "830", "2000": the last two are the minutes.
  const together = second === undefined && (first.length === 3 || first.length === 4);
  const hour = Number(together ? first.slice(0, -2) : first), minute = Number(together ? first.slice(-2) : (second ?? 0));
  if (!first || first.length > 4 || hour > 23 || minute > 59) return null;
  const { halves, marks } = clockWordsOf(language);
  const said = bare(words.replace(/\d+/g, " ")).split(" ").filter((word) => word && !marks.has(word)).join(" ");
  if (!said) return { hour, minute, sure: hour === 0 || hour >= 12 };
  const hours = halves.get(said);
  // Twelve at night is the end of the day it is said of, or its beginning: nobody but its writer knows.
  if (hour === 12 && hours?.has(23) && hours.has(0)) return null;
  const meant = (hour > 12 ? [hour] : [hour % 12, (hour % 12) + 12]).filter((one) => hours?.has(one));
  return meant.length === 1 ? { hour: meant[0], minute, sure: true } : null;
}
