// How a run stands, as the log of its workflow says it: a sign and a word.
import * as I from "../icons";
import type { Word, Words } from "../words";
import type { Run } from "./model";

// How a run stands. One that only leaves a button standing for whoever presses it next has done what it does: it isn't
// told as one that waits for someone; nor is one done whose buttons were pressed no more until the last was off.
export type Standing = Run["status"] | "open" | "expired";
export const standing = (run: Run): Standing => (run.status === "waiting" && run.waiting_for?.stays ? "open" : run.status === "completed" && run.error === "expired" ? "expired" : run.status);
export const STANDS: Record<Standing, Word> = { running: "wfRunning", waiting: "wfWaiting", open: "wfButtonOpen", completed: "wfCompleted", expired: "wfExpired", failed: "wfFailed", canceled: "wfCanceled" };
const MARKS: Record<Standing, typeof I.Close> = { running: I.Clock, waiting: I.Clock, open: I.CheckCircle, completed: I.CheckCircle, expired: I.CheckCircle, failed: I.Warning, canceled: I.Close };

export function Stands({ t, run }: { t: Words; run: Run }) {
  const now = standing(run), Mark = MARKS[now];
  return <span className="m-wf-stands" data-status={now}><Mark size={16} /> <strong>{t(STANDS[now])}</strong></span>;
}

/** The last cell of a line in the log: what stopped it, and that a press tells more, shown as the line is pointed at. */
export function LastCell({ t, value }: { t: Words; value: string }) {
  return <div className="m-wf-log-last"><span>{value}</span><span className="m-wf-log-more">{t("wfLogDetails")} <I.CaretRight size={14} /></span></div>;
}
