// The presses of the buttons in the messages of a time a workflow started: under
// "모든 실행 › … 님이 시작함", a line for each — how the run it went on with
// stands, who pressed which, and when. A line pressed says that run beside them
// (RunLog.tsx).
import { callMethod } from "../api";
import * as I from "../icons";
import { ReadEnd } from "../ReadEnd";
import { Avatar } from "../ui";
import { useRead } from "../useRead";
import type { Words } from "../words";
import type { Run } from "./model";
import { LastCell, Stands } from "./RunStands";
import { startedSays } from "./RunSteps";

export function RunPresses(props: {
  t: Words; run: Run; names: Record<string, string>;
  // The run said beside them; how a time and why a run stopped are said.
  open?: string; when: (at: number) => string; why: (run: Run) => string;
  onOpen: (run: Run) => void; onBack: () => void;
}) {
  const { t, run, names, when, why } = props;
  const read = useRead<Run>(run.id, async (cursor) => {
    const answer = await callMethod("workflows.runs.list", { workflow_id: run.workflow_id, run_id: run.id, ...(cursor ? { cursor } : {}) });
    return answer.ok ? { items: answer.runs, next: answer.response_metadata.next_cursor } : { why: answer.error };
  });
  const lines = read.items.flatMap((one) => (one.presses ?? []).map((press) => ({ one, press }))).sort((a, b) => b.press.at - a.press.at);
  return (
    <div className="m-wf-log-runs">
      <div className="m-wf-log-bar">
        <span className="m-wf-log-path">
          <button type="button" onClick={props.onBack}>{t("wfLogAllRuns")}</button> <I.CaretRight size={14} /> <span>{run.user ? t("wfLogStartedBy", { name: names[run.user] ?? run.user }) : startedSays(t, run)}</span>
        </span>
      </div>
      <div className="m-wf-log-body">
        <table>
          <thead><tr><th>{t("wfStands")}</th><th>{t("wfWhoPressed")}</th><th>{t("wfPressedButton")}</th><th>{t("wfLogPressedAt")}</th><th>{t("wfErrorWord")}</th></tr></thead>
          <tbody>
            {lines.map(({ one, press }, at) => (
              <tr key={`${one.id} ${at}`} aria-selected={one.id === props.open} onClick={() => props.onOpen(one)}>
                <td><button type="button" onClick={() => props.onOpen(one)}><Stands t={t} run={one} /></button></td>
                <td><span className="m-wf-log-who"><Avatar name={names[press.user] ?? press.user} size={20} id={press.user} /> {names[press.user] ?? press.user}</span></td>
                <td><bdi>{press.label}</bdi></td>
                <td>{when(press.at)}</td>
                <td><LastCell t={t} value={why(one) || "—"} /></td>
              </tr>
            ))}
          </tbody>
        </table>
        <ReadEnd t={t} read={read} words={t("wfRunsFailed")} />
        {read.known && !read.left && !read.why && lines.length === 0 && <p className="m-empty">{t("wfNoRuns")}</p>}
      </div>
    </div>
  );
}
