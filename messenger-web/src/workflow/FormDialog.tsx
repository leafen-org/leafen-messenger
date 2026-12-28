// The form a workflow waits on, in a window: its questions, sent in or left.
import { useEffect, useRef, useState } from "react";

import { acted } from "../act";
import { ApartButton } from "../apart/ApartButton";
import { channelChoice } from "../channelMark";
import { Confirm, Over } from "../Confirm";
import { halfWritten } from "../halfWritten";
import * as I from "../icons";
import type { Words } from "../words";
import { begunAnswers, FormFields } from "./FormFields";
import type { Run } from "./model";

// onSent: sent in — here, or found sent in already from elsewhere.
// onLeave: closed unsent — by 닫기, ✕, Esc or a press beside it —, its run
// canceled; with answers given, once asked whether to leave them.
// written: what was answered in it before, elsewhere (a window taken out of
// its page); onApart: takes it out, its answers along; onWritten hears whether
// there are any to lose.
export function FormDialog(props: {
  t: Words; run: Run; people: { id: string; name: string }[]; channels: { id: string; name: string }[]; onSent: (here: boolean) => void; onLeave: () => void;
  written?: Record<string, unknown>; onApart?: (answers: Record<string, unknown>) => void; onWritten?: (any: boolean) => void;
}) {
  const { t, run } = props;
  const form = run.form!;
  const [begun] = useState(() => ({ ...begunAnswers(form.questions), ...form.answers }));
  const [answers, setAnswers] = useState<Record<string, unknown>>(props.written ?? begun);
  const [missing, setMissing] = useState<Set<string>>(new Set());
  const [going, setGoing] = useState(false);
  const [asking, setAsking] = useState(false);
  // The keys start in its first question.
  const own = useRef<HTMLDivElement>(null);
  useEffect(() => own.current?.querySelector<HTMLElement>(".m-wf-form-fields :is(input:not([type=file]), textarea, select, [role=combobox], [contenteditable=true])")?.focus(), []);
  const any = JSON.stringify(answers) !== JSON.stringify(begun);
  useEffect(() => void props.onWritten?.(any), [any]);
  const close = () => (any ? setAsking(true) : props.onLeave());
  const empty = (value: unknown) => value === undefined || value === null || (typeof value === "string" && !value.trim()) || (Array.isArray(value) && value.length === 0);
  const submit = async () => {
    if (halfWritten(own.current)) return;
    const left = new Set(form.questions.filter((one) => one.required && empty(answers[one.id])).map((one) => one.id));
    setMissing(left);
    if (left.size > 0) return;
    setGoing(true);
    const went = await acted("workflows.steps.submit", { run_id: run.id, step: form.step, answers: JSON.stringify(answers) });
    setGoing(false);
    if (went.ok || went.error === "already_answered") props.onSent(went.ok);
  };
  if (asking) return <Confirm t={t} title={t("wfFormLeaveTitle")} help={t("wfFormLeaveHelp")} no={t("wfFormKeepEditing")} yes={t("wfFormLeave")} danger stay onClose={() => setAsking(false)} onYes={props.onLeave} />;
  return (
    <Over onClose={close}>
      <div ref={own} className="m-modal m-wf-form" role="dialog" aria-label={form.title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{form.title}</h2>
          {props.onApart && <ApartButton t={t} onPress={() => props.onApart!(answers)} />}
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={close}><I.Close size={18} /></button>
        </div>
        {form.description && <p>{form.description}</p>}
        <FormFields
          t={t}
          questions={form.questions}
          answers={answers}
          missing={missing}
          people={props.people}
          channels={props.channels.map(channelChoice)}
          onAnswer={(id, value) => (setAnswers((now) => ({ ...now, [id]: value })), setMissing((now) => new Set([...now].filter((one) => one !== id))))}
        />
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={close}>{t("close")}</button>
          <button type="button" className="m-green" disabled={going} onClick={() => void submit()}>{form.submit_label || t("wfSubmit")}</button>
        </div>
      </div>
    </Over>
  );
}
