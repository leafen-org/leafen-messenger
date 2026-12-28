// How long a guest stays one: for good, some days, or till a day picked, whose
// end (11:59 p.m.) the field says — as they are invited (InviteDialog.tsx) and
// as a member is made one (admin/RoleDialog.tsx).
import { dayField } from "./Calendar";
import { SelectField } from "./SelectField";
import type { Word, Words } from "./words";

const TIMES: [string, Word][] = [["", "guestNoLimit"], ["7", "guestDays7"], ["30", "guestDays30"], ["60", "guestDays60"], ["custom", "guestCustom"]];

/** What is chosen: one of the times' names, and the day of "custom". */
export type GuestTime = { until: string; day: string };

/** How a time kept reads: 0 for good, else the day it ends on. */
export const guestTimeOf = (ends: number): GuestTime => (ends ? { until: "custom", day: dayField(ends) } : { until: "", day: "" });

/** Whether it says when: a day of one's own has to be picked. */
export const saysWhen = ({ until, day }: GuestTime) => until !== "custom" || Boolean(day);

/** When a guest stops being one: the end of the day some days on, or of the day picked; 0 for never. */
export function guestUntil({ until, day }: GuestTime): number {
  const end = until === "custom" ? (day ? new Date(`${day}T23:59:00`) : null) : until ? new Date() : null;
  if (!end) return 0;
  if (until !== "custom") end.setDate(end.getDate() + Number(until));
  end.setHours(23, 59, 0, 0);
  return Math.floor(end.getTime() / 1000);
}

export function GuestTimeField({ t, value, onChange }: { t: Words; value: GuestTime; onChange: (value: GuestTime) => void }) {
  return (
    <div className="m-invite-field m-invite-until">
      <span className="m-invite-label"><strong>{t("guestUntilLabel")}</strong></span>
      <SelectField label={t("guestUntilLabel")} value={value.until} options={TIMES.map(([time, word]) => ({ value: time, label: t(word) }))} onChange={(until) => onChange({ ...value, until })} />
      {value.until === "custom" && (
        <input type="date" className="m-invite-day" aria-label={t("guestUntilDay")} value={value.day} min={dayField(Date.now() / 1000)} onChange={(event) => onChange({ ...value, day: event.target.value })} />
      )}
      <small>{t("guestUntilHelp")}</small>
    </div>
  );
}
