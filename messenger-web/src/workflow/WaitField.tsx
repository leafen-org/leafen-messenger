// How long a step waits, on one line: a number and what it counts — a day it
// is off to, last among them, takes the number's place. Going from one to
// another keeps what was written in each.
import { useContext, useRef, useState } from "react";
import { NumberBox } from "@leafen/shared-web/numberBox";
import { inUnits } from "@leafen/shared-web/typedNumber";

import * as I from "../icons";
import { SelectField } from "../SelectField";
import { messengerLanguage, type Word } from "../words";
import { useKnown } from "./context";
import { Values, VariableMenu } from "./Variables";

const DAY = 86400;
const UNITS: [string, Word, number][] = [["seconds", "wfSeconds", 1], ["minutes", "wfMinutes", 60], ["hours", "wfHours", 3600], ["days", "wfDayUnit", DAY]];
// The most it waits (the server's): a year, in days or in weekdays.
const MOST = 366, MOST_WEEKDAYS = 261;
export type Wait = { seconds?: string; weekdays?: string; until?: string };

/** The largest unit some seconds are a whole number of, and how many. */
export function waited(seconds: number): { unit: string; size: number; count: number } {
  const [unit, , size] = [...UNITS].reverse().find(([, , one]) => seconds > 0 && seconds % one === 0) ?? UNITS[seconds > 0 ? 0 : 1]!;
  return { unit, size, count: inUnits(seconds, size) };
}

export function WaitField(props: Wait & { onChange: (next: Wait) => void }) {
  const { t } = useKnown();
  const { values } = useContext(Values);
  const kept = waited(Number(props.seconds) || 0);
  const [unit, setUnit] = useState(() => (props.until ? "until" : props.weekdays ? "weekdays" : kept.unit));
  // The number and the day last written, for when the other is gone back from.
  const [count, setCount] = useState<number | null>(() => (Number(props.weekdays) || kept.count) || null);
  const day = useRef(props.until ?? "");
  const until = props.until ?? "";
  const size = UNITS.find(([one]) => one === unit)?.[2] ?? 1;
  const whole = unit === "weekdays";
  const put = (by: string, many: number | null) => {
    const seconds = UNITS.find(([one]) => one === by)?.[2];
    props.onChange({
      until: by === "until" ? day.current : undefined,
      weekdays: by === "weekdays" ? (many ? String(many) : "") : undefined,
      seconds: seconds ? (many ? String(Math.round(many * seconds)) : "") : undefined,
    });
  };
  const counted = (many: number | null) => (setCount(many), put(unit, many));
  const by = (next: string) => {
    const of = UNITS.find(([one]) => one === next)?.[2];
    // Kept to what the unit gone to takes.
    const many = count === null ? null : next === "weekdays" ? Math.min(MOST_WEEKDAYS, Math.ceil(count)) : of ? Math.min((MOST * DAY) / of, Math.max(1 / of, count)) : count;
    setUnit(next);
    setCount(many);
    put(next, many);
  };
  const write = (words: string) => ((day.current = words), props.onChange({ until: words }));
  const picked = /^\{\{/.test(until);
  return (
    <div className="m-wf-wait">
      {unit !== "until" ? (
        <NumberBox least={whole ? 1 : 1 / size} most={whole ? MOST_WEEKDAYS : (MOST * DAY) / size} whole={whole || size === 1}
          language={messengerLanguage()} value={count} aria-label={t("wfWaitFor")} onNumber={counted} />
      ) : picked ? (
        <span className="m-chip">{`{} ${values.find((one) => `{{${one.name}}}` === until)?.label ?? t("wfGoneVariable")}`}<button type="button" aria-label={t("delete")} onClick={() => write("")}><I.Close size={12} /></button></span>
      ) : (
        <input type="datetime-local" value={until} aria-label={t("wfWaitUntil")} onChange={(event) => write(event.target.value)} />
      )}
      <SelectField label={t("wfUnit")} value={unit} onChange={by}
        options={[...UNITS.map(([value, word]) => ({ value, label: t(word) })), { value: "weekdays", label: t("wfWeekdayUnit") }, { value: "until", label: t("wfWaitUntil") }]} />
      {unit === "until" && <VariableMenu of={["time", "text"]} onPick={(value) => write(`{{${value.name}}}`)} />}
    </div>
  );
}
