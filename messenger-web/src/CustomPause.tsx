// Pausing until a day and a clock of one's own ("사용자 지정..."): the
// notifications', or a focus's.
import { useState } from "react";

import { DateField } from "./Calendar";
import { Over } from "./Confirm";
import * as I from "./icons";
import { TimeField } from "./TimeField";
import type { Words } from "./words";
import { useWrittenTimes, WrittenWhy } from "./writtenTimes";

/** Minutes until a time, never ending before it, at least one. */
export function minutesUntil(at: Date): number {
  return Math.max(1, Math.ceil((at.getTime() - Date.now()) / 60000));
}

export function CustomPause(props: { t: Words; language: string; title?: string; onClose: () => void; onPause: (minutes: number) => void }) {
  const { t, language } = props;
  const title = props.title ?? t("pauseNotifications");
  const [at, setAt] = useState(() => new Date(Math.ceil((Date.now() + 1) / 1800000) * 1800000));
  const times = useWrittenTimes();
  const refuse = (at: Date) => (at.getTime() <= Date.now() ? t("timePast") : "");
  const why = times.why || refuse(at);
  const keep = () => {
    if (times.stops()) return;
    // The window stood open until its time was gone: it says so now.
    if (refuse(at)) setAt(new Date(at));
    else props.onPause(minutesUntil(at));
  };
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-edit-dialog m-pause-dialog" role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <p className="m-field-label">{t("pauseUntil")}</p>
        <div className="m-pause-until">
          <DateField
            t={t}
            language={language}
            label={t("pauseUntil")}
            value={at}
            min={new Date()}
            whole
            onPick={(day) => setAt(new Date(day.getFullYear(), day.getMonth(), day.getDate(), at.getHours(), at.getMinutes()))}
          />
          <p className="m-field-label">{t("time")}</p>
          <TimeField t={t} language={language} label={t("time")} value={at} min={new Date()} times={times} refuse={refuse} onPick={setAt} />
        </div>
        <WrittenWhy why={why} />
        <div className="m-modal-buttons">
          <button type="button" className="m-outline" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" aria-disabled={Boolean(why) || undefined} onClick={keep}>{t("save")}</button>
        </div>
      </div>
    </Over>
  );
}
