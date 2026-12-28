// What a start on a schedule asks: the day and clock it first starts at, whose
// time that is, and how often it comes again — one of the ways offered for that
// day, or its maker's own: every so many days, weeks, months or years, on which
// of their days, and until when.
import { useState } from "react";
import { NumberBox } from "@leafen/shared-web/numberBox";

import { DateField } from "../Calendar";
import * as I from "../icons";
import { SelectField } from "../SelectField";
import { TimeField } from "../TimeField";
import { messengerLanguage, type Word } from "../words";
import type { WrittenTimes } from "../writtenTimes";
import { useZoneChoices } from "../zoneList";
import { useKnown } from "./context";
import type { Trigger } from "./model";
import { missedDate, monthDay, MOST_AGAIN, offered, offeredOne, sayOften, WEEK, weekOf, weeksOf } from "./often";
import { Said, useMark } from "./required";
import { firstStart, startPassed } from "./startWords";

const two = (part: number) => String(part).padStart(2, "0");
const dateOf = (at: Date) => `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())}`;
/** A day and a clock as a start keeps them, by the clock of its own time zone. */
const startsAt = (at: Date) => `${dateOf(at)}T${two(at.getHours())}:${two(at.getMinutes())}`;
/** When one begun now first starts, till a day is picked: tomorrow at eight. */
export const tomorrow = () => {
  const at = new Date();
  return startsAt(new Date(at.getFullYear(), at.getMonth(), at.getDate() + 1, 8, 0));
};

/** Where a last day begins: a month on from the first start. */
const monthOn = (at: Date) => new Date(at.getFullYear(), at.getMonth() + 1, at.getDate());

export function ScheduleAsks(props: { trigger: Trigger; set: (next: Partial<Trigger>) => void; times: WrittenTimes }) {
  const known = useKnown();
  const { t } = known;
  const { trigger, set, times } = props;
  const zones = useZoneChoices(trigger.tz ?? "UTC", known.language);
  const mark = useMark("start", !trigger.start);
  const at = firstStart(trigger) ?? new Date(tomorrow()), passed = startPassed(trigger);
  // One's own way, opened though what it says so far is one of those offered.
  const [own, setOwn] = useState(false);
  const now = own ? "" : offeredOne(trigger, at);
  // The day of the week a month's start goes by moves with the day it first starts on.
  // A last day that would come before it goes along: a month on from it, as one begun.
  const pick = (day: Date) =>
    set({ start: startsAt(day), ...(trigger.week ? { week: weekOf(day, trigger.week) } : {}), ...(trigger.until && trigger.until < dateOf(day) ? { until: dateOf(monthOn(day)) } : {}) });
  const choose = (way: string) => {
    const chosen = offered(at).find(([one]) => one === way);
    setOwn(!chosen);
    if (chosen) return set(chosen[1]);
    if (trigger.every === "weekdays") set({ every: "weekly", days: WEEK.slice(1, 6) });
    else if ((trigger.every ?? "once") === "once") set({ every: "daily" });
  };
  return (
    <>
      <div className="m-wf-field" aria-invalid={mark.said || passed || undefined} ref={mark.ref} onBlur={mark.onBlur}>
        <span>{t("wfStartTime")}</span>
        <div className="m-wf-row m-wf-when">
          <DateField t={t} language={known.language} label={t("wfStartTime")} icon value={at}
            onPick={(day) => pick(new Date(day.getFullYear(), day.getMonth(), day.getDate(), at.getHours(), at.getMinutes()))} />
          <TimeField t={t} language={known.language} label={t("timeWord")} value={at} step={15} times={times} onPick={pick} />
        </div>
        {mark.said && <Said t={t} />}
        {passed && !times.why && <small className="m-wf-said" role="alert"><I.Warning size={14} /> {t("why_start_passed")}</small>}
        {times.why && <small className="m-wf-said" role="alert"><I.Warning size={14} /> {times.why}</small>}
      </div>
      <label className="m-wf-field">
        <span>{t("timeZone")}</span>
        {/* The names of them, by their offsets, as a profile's time zone lists them. */}
        <select value={trigger.tz} onChange={(event) => set({ tz: event.target.value })}>
          {zones.map((zone) => <option key={zone.value} value={zone.value}>{zone.label}</option>)}
        </select>
      </label>
      <div className="m-wf-field">
        <span>{t("wfHowOften")}</span>
        <SelectField label={t("wfHowOften")} value={now || "own"} onChange={choose}
          options={[...offered(at).map(([way, sets]) => ({ value: way, label: sayOften(t, { ...trigger, ...sets }, at) })), { value: "own", label: t("wfOwnWay") }]} />
        {now && missedDate(trigger, at) && <small className="m-dim">{t("wfMissedDate")}</small>}
      </div>
      {!now && <OwnWay trigger={trigger} at={at} set={set} />}
    </>
  );
}

const UNITS: [string, Word][] = [["daily", "wfDayUnit"], ["weekly", "wfWeekUnit"], ["monthly", "wfMonthUnit"], ["yearly", "wfYearUnit"]];
const ENDS: [string, Word][] = [["", "wfEndsNever"], ["until", "wfEndsOn"], ["times", "wfEndsAfter"]];

/** A way of one's own: how far apart, on which days, and until when. */
function OwnWay(props: { trigger: Trigger; at: Date; set: (next: Partial<Trigger>) => void }) {
  const { t, language } = useKnown();
  const { trigger, at, set } = props;
  const days = trigger.days?.length ? trigger.days : [WEEK[at.getDay()]!];
  const ends = trigger.until ? "until" : trigger.times ? "times" : "";
  const until = trigger.until ? new Date(`${trigger.until}T00:00`) : monthOn(at);
  const toggle = (day: string) => {
    const next = days.includes(day) ? days.filter((one) => one !== day) : [...days, day];
    // One day at least: a week with none would start on none.
    if (next.length) set({ days: next });
  };
  return (
    <>
      <div className="m-wf-field">
        <span>{t("wfApart")}</span>
        <div className="m-wf-row m-wf-apart">
          <NumberBox whole least={1} most={MOST_AGAIN} language={messengerLanguage()} value={trigger.interval ?? 1} aria-label={t("wfApart")}
            onNumber={(count) => set({ interval: count && count > 1 ? count : undefined })} />
          <SelectField label={t("wfUnit")} value={trigger.every ?? "daily"} options={UNITS.map(([value, word]) => ({ value, label: t(word) }))}
            onChange={(every) => every !== trigger.every && set({ every, days: undefined, week: undefined })} />
        </div>
      </div>
      {trigger.every === "weekly" && (
        <div className="m-wf-field">
          <span>{t("wfOnDays")}</span>
          <div className="m-wf-days" role="group" aria-label={t("wfOnDays")}>
            {[...WEEK.slice(1), "sun"].map((one) => (
              <button key={one} type="button" aria-pressed={days.includes(one)} onClick={() => toggle(one)}>{t(`day_${one}` as Word)}</button>
            ))}
          </div>
        </div>
      )}
      {trigger.every === "monthly" && (
        <div className="m-wf-field">
          <span>{t("wfMonthOn")}</span>
          <SelectField label={t("wfMonthOn")} value={String(trigger.week ?? 0)} onChange={(week) => set({ week: Number(week) || undefined })}
            options={[0, ...weeksOf(at)].map((week) => ({ value: String(week), label: monthDay(t, week, at) }))} />
        </div>
      )}
      {missedDate(trigger, at) && <small className="m-dim">{t("wfMissedDate")}</small>}
      <div className="m-wf-field">
        <span>{t("wfEnds")}</span>
        <div className="m-wf-row m-wf-ends">
          <SelectField label={t("wfEnds")} value={ends} options={ENDS.map(([value, word]) => ({ value, label: t(word) }))}
            onChange={(next) => set({ until: next === "until" ? dateOf(until) : undefined, times: next === "times" ? 10 : undefined })} />
          {ends === "until" && <DateField t={t} language={language} label={t("wfEndsOn")} icon whole value={until} min={at} onPick={(day) => set({ until: dateOf(day) })} />}
          {ends === "times" && (
            <NumberBox whole least={1} most={MOST_AGAIN} language={messengerLanguage()} value={trigger.times ?? null} aria-label={t("wfRepeatTimes")}
              onNumber={(count) => count && set({ times: count })} />
          )}
        </div>
      </div>
    </>
  );
}
