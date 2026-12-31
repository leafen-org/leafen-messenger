// When a message's button is off from ("특정일에 버튼 비활성화"): so many days
// after a time — thirty after the workflow started, to begin with —, or a day
// and its clock; the time either is of, picked or a value that is one.
import { useContext } from "react";
import { NumberBox } from "@leafen/shared-web/numberBox";

import { DateField } from "../Calendar";
import * as I from "../icons";
import { SelectField } from "../SelectField";
import { TimeField } from "../TimeField";
import { messengerLanguage } from "../words";
import { Times } from "../writtenTimes";
import { useKnown } from "./context";
import type { Button } from "./model";
import { Said } from "./required";
import { clockOf, momentIn } from "./startWords";
import { Values, VariableMenu } from "./Variables";

const FIRST_DAYS = 30, MOST_DAYS = 999;
const HOUR = 60;

type Off = Pick<Button, "until" | "days" | "tz">;
const zone = () => Intl.DateTimeFormat().resolvedOptions().timeZone;
const at = (time: Date): Off => ({ until: clockOf(time), tz: zone() });

/** Off thirty days after the workflow started. */
export const thirtyDays = (): Off => ({ until: "{{trigger.time}}", days: FIRST_DAYS, tz: zone() });

export function ButtonOff(props: { button: Button; lacks: boolean; onChange: (next: Off) => void }) {
  const { t, language } = useKnown();
  const { values } = useContext(Values);
  const times = useContext(Times);
  const { button, onChange } = props;
  const until = button.until ?? "", after = button.days !== undefined;
  // One a zone's clock says, by the reader's; a day alone, from its beginning.
  const time = /^\d/.test(until) ? momentIn(new Date(until.includes("T") ? until : `${until}T00:00`), button.tz) : null;
  const picked = /^\{\{/.test(until);
  const from = after ? t("wfButtonOffFrom") : t("wfButtonUntil");
  const passed = time !== null && new Date(time.getFullYear(), time.getMonth(), time.getDate() + (button.days ?? 0), time.getHours(), time.getMinutes()).getTime() <= Date.now();
  return (
    <div className="m-wf-field" aria-invalid={props.lacks || passed || undefined}>
      <div className="m-wf-wait">
        <SelectField label={t("wfButtonUntil")} value={after ? "after" : "at"} onChange={(way) => (way === "after") !== after && onChange(way === "after" ? thirtyDays() : { ...at(new Date()), days: undefined })}
          options={[{ value: "after", label: t("wfButtonOffAfter") }, { value: "at", label: t("wfButtonOffAt") }]} />
        {after && (
          <>
            <NumberBox whole least={1} most={MOST_DAYS} language={messengerLanguage()} value={button.days || null} aria-label={t("wfButtonOffAfter")} onNumber={(days) => onChange({ days: days ?? 0 })} />
            <span>{t("wfDayUnit")}</span>
          </>
        )}
      </div>
      {after && <span>{from}</span>}
      <div className="m-wf-wait m-wf-off-from">
        {picked ? (
          <span className="m-chip">{`{} ${values.find((one) => `{{${one.name}}}` === until)?.label ?? t("wfGoneVariable")}`}<button type="button" aria-label={t("delete")} onClick={() => onChange({ until: "" })}><I.Close size={12} /></button></span>
        ) : (
          <>
            <DateField t={t} language={language} label={from} icon value={time} min={after ? undefined : new Date()}
              onPick={(day) => onChange(at(new Date(day.getFullYear(), day.getMonth(), day.getDate(), (time ?? new Date()).getHours(), (time ?? new Date()).getMinutes())))} />
            {time && <TimeField t={t} language={language} label={t("timeWord")} value={time} step={HOUR} times={times} onPick={(one) => onChange(at(one))} />}
          </>
        )}
        <VariableMenu of={["time", "day"]} onPick={(value) => onChange({ until: `{{${value.name}}}`, tz: button.tz ?? zone() })} />
      </div>
      {props.lacks && <Said t={t} />}
      {passed && !times.why && <Said t={t} word="why_button_passed" />}
      {time && times.why && <small className="m-wf-said" role="alert"><I.Warning size={14} /> {times.why}</small>}
    </div>
  );
}
