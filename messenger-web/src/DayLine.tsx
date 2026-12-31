// The line over a day's messages, its name staying at the list's top while the
// day goes by, the line itself going with them; pressed, it leads to another
// day of the conversation. DayRows is a day: its line and what was said in it.
import { useState, type ReactNode } from "react";

import { MonthPicker, startOfDay } from "./Calendar";
import type { Day } from "./dayJump";
import * as I from "./icons";
import { dayLabel } from "./Message";
import { Under } from "./Under";
import type { Word, Words } from "./words";
import "./days.css";

/** day: when it begins, in seconds, for the keys that go from day to day (focusPlaces.ts). */
export const DayRows = ({ day, children }: { day?: number; children: ReactNode }) => <div className="m-day-rows" data-day={day}>{children}</div>;

/** A day's name alone, leading nowhere. */
export const DayName = ({ t, language, at }: { t: Words; language: string; at: Date }) => (
  <>
    <div className="m-day-rule" />
    <div className="m-day m-day-plain"><span>{dayLabel(t, language, at)}</span></div>
  </>
);

/** Where its menu leads beside the usual: yesterday, or the day nearest before it, and the very beginning, unless it is
 * known that there is nothing there or that it is where one is. */
export type DayWays = { yesterday: boolean; beginning: boolean };

export function DayLine({ t, language, at, ways, onDay }: { t: Words; language: string; at: Date; ways: DayWays; onDay: (day: Day) => void }) {
  const [open, setOpen] = useState<"" | "menu" | "month">("");
  const ago = (days: number, months = 0) => {
    const now = new Date();
    return new Date(now.getFullYear(), now.getMonth() - months, now.getDate() - days);
  };
  const from = (at: Date) => onDay({ from: at.getTime() / 1000 });
  const item = (word: Word, run: () => void) => <button type="button" role="menuitem" onClick={() => (setOpen(""), run())}><span>{t(word)}</span></button>;
  return (
    <>
    <div className="m-day-rule" />
    <div className="m-day">
      <span className="m-menu-holder">
        <button type="button" aria-haspopup="menu" aria-expanded={open !== ""} onClick={() => setOpen("menu")}>
          {dayLabel(t, language, at)}
          <I.Caret size={12} />
        </button>
        {open === "menu" && (
          <Under label={t("dayJump")} role="menu" onClose={() => setOpen("")}>
            <div className="m-menu-group">{t("dayJump")}</div>
            {item("dayNewest", () => onDay("newest"))}
            {ways.yesterday && item("yesterday", () => onDay({ before: ago(0).getTime() / 1000 }))}
            {item("dayLastWeek", () => from(ago(7)))}
            {item("dayLastMonth", () => from(ago(0, 1)))}
            {ways.beginning && item("dayBeginning", () => onDay("beginning"))}
            <div className="m-menu-line" role="separator" />
            <button type="button" role="menuitem" onClick={() => setOpen("month")}><span>{t("dayPick")}</span></button>
          </Under>
        )}
        {open === "month" && (
          <Under label={t("dayPick")} onClose={() => setOpen("")} plain>
            <MonthPicker t={t} language={language} value={startOfDay(at)} takesKeys onPick={(day) => (setOpen(""), from(day))} />
          </Under>
        )}
      </span>
    </div>
    </>
  );
}
