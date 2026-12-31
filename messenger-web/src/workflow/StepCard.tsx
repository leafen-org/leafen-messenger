// A step on its workflow's page: its number and name, what it says of itself, its tools as it is pointed at, and
// under it what it brings — a form's questions, a message's words, a branch's ways on each in a box of its own.
import type { ReactNode } from "react";

import { EmojiWords } from "../EmojiFace";
import * as I from "../icons";
import { LOOKS } from "../kit/Elements";
import { messengerLanguage, type Word, type Words } from "../words";
import { appKind } from "./appSteps";
import { BRANCH_COLORS } from "./Branches";
import { Chips } from "./chips";
import { useKnown } from "./context";
import { Grip } from "./Grip";
import { called, kindOf, QUESTIONS, whole, type Branch, type Button, type Question, type Step, type Workflow } from "./model";
import { QuestionMark } from "./QuestionMark";
import { stepIcon, StepMark } from "./StepDialog";
import { waited } from "./WaitField";
import { WorkflowMark } from "./WorkflowMark";
import "./branches.css";

export function StepCard(props: {
  step: Step;
  at: string;
  says: string;
  /** The words of the message it sends, "" for a step that sends none; and whose they go out as. */
  message: string;
  /** Where that message goes, "" where its name doesn't say. */
  to: string;
  buttons: Button[];
  workflow: Workflow;
  // What is left to fill in on it, "" for none.
  left: string;
  onOpen: () => void;
  // None for one that stands alone in its list.
  onMove?: (by: number) => void;
  onCopy: () => void;
  onRemove: () => void;
  // A form last in its place: the steps offered after it ("제안된 단계"), by the kind each begins as.
  onSuggest?: (begin: string) => void;
  // A message whose buttons could each lead to a branch: makes them.
  onWays?: () => void;
  children?: ReactNode;
}) {
  const { t } = useKnown();
  const Icon = stepIcon(props.step.type);
  const kind = kindOf(props.step.type), app = appKind(props.step.type), ways = props.step.type === "branch";
  const done = props.left === "";
  const form = props.step.type === "form" && whole(props.step);
  const sent = props.to && t(props.step.type === "send_user" ? "wfSendToPerson" : "wfSendTo", { to: props.to });
  return (
    <div role="listitem" className="m-wf-item" data-moves>
      <div className="m-wf-card">
        <button type="button" className="m-wf-open" onClick={props.onOpen}>
          <StepMark type={props.step.type} Icon={Icon} />
          <span>
            <strong>{props.at}. {sent ? <Chips text={sent} /> : ways ? t("wfBranchCard") : called(t, kind ?? { word: "wfGoneStep" })}</strong>
            {app && <small>{app.app}</small>}
            {!done ? <small>{props.left}</small> : !form && !sent && <small><Chips text={ways ? t("wfBranchCardSays") : saysOf(t, props.step, props.says)} /></small>}
          </span>
        </button>
        <span className="m-wf-tools">
          {props.onMove && <Grip onMove={props.onMove} />}
          <button type="button" className="m-icon-button" aria-label={t("duplicate")} title={t("duplicate")} onClick={props.onCopy}><I.Copy size={16} /></button>
          <button type="button" className="m-icon-button" aria-label={t("delete")} title={t("delete")} onClick={props.onRemove}><I.Trash size={16} /></button>
          <button type="button" className="m-icon-button" aria-label={t("edit")} title={t("edit")} onClick={props.onOpen}><I.Edit size={16} /></button>
        </span>
        {form && <FormSays step={props.step} title={props.says} onOpen={props.onOpen} />}
        {props.message && done && (
          <button type="button" className="m-wf-form-says m-wf-message-says" onClick={props.onOpen}>
            <WorkflowMark workflow={props.workflow} size={36} />
            <span><strong>{props.workflow.title} <span className="m-bot-word">{t("wfWorkflowWord")}</span></strong><bdi><Chips text={props.message} /></bdi>
              {props.buttons.length > 0 && <span className="m-wf-said-buttons">{props.buttons.map((one) => <span key={one.id} className={`m-block-button${LOOKS[one.style ?? ""] ?? ""}`}><EmojiWords text={one.label} /></span>)}</span>}
            </span>
          </button>
        )}
      </div>
      {props.children}
      {form && props.onSuggest && (
        <div className="m-wf-suggest">
          <I.Workflow size={34} />
          <span>
            <strong>{t("wfSuggested")}</strong>
            <small>{t("wfSuggestedAbout")}</small>
            <span className="m-wf-suggest-steps">
              {SUGGESTED.map(([type, word]) => {
                const Mark = stepIcon(type);
                return <button key={type} type="button" className="m-plain m-small" onClick={() => props.onSuggest!(type)}><Mark size={18} /> {t(word)}</button>;
              })}
            </span>
          </span>
        </div>
      )}
      {done && props.onWays && (
        <div className="m-wf-suggest">
          <I.Workflow size={34} />
          <span>
            <strong>{t("wfButtonWays")}</strong>
            <small>{t("wfButtonWaysAbout")}</small>
            <span className="m-wf-suggest-steps"><button type="button" className="m-plain m-small" onClick={props.onWays}><I.Plus size={18} /> {t("wfButtonWaysAdd")}</button></span>
          </span>
        </div>
      )}
    </div>
  );
}

// What is offered after a form, where its answers may go.
const SUGGESTED: [string, Word][] = [["list_add", "lists"], ["sheet_add_row", "wfSheets"], ["send_channel", "wfChannelMessage"], ["branch", "wfBranch"]];

/** A saved form, as its card shows under the step: its title, then its questions each by its kind's mark. */
function FormSays(props: { step: Step; title: string; onOpen: () => void }) {
  const { t } = useKnown();
  const questions = (props.step.inputs?.questions as Question[] | undefined) ?? [];
  return (
    <button type="button" className="m-wf-form-says" onClick={props.onOpen}>
      <strong><Chips text={props.title} /></strong>
      {questions.map((question) => {
        return <span key={question.id} title={t(QUESTIONS.flat().find(([type]) => type === question.type)?.[1] ?? "wfShort")}><QuestionMark type={question.type} /> <bdi>{question.label}</bdi></span>;
      })}
    </button>
  );
}

/** How long a delay waits, or until when. */
function waitSays(t: Words, step: Step): string {
  const until = String(step.inputs?.until ?? "");
  if (until) {
    const at = new Date(until);
    return Number.isNaN(at.getTime()) ? t("wfWaitUntil") : new Intl.DateTimeFormat(messengerLanguage(), { dateStyle: "medium", timeStyle: "short" }).format(at);
  }
  if (step.inputs?.weekdays) return t("wfWeekdaysFor", { count: Number(step.inputs.weekdays) });
  const { unit, count } = waited(Number(step.inputs?.seconds) || 0);
  return t(({ days: "wfDaysFor", hours: "wfHoursFor", minutes: "wfMinutesFor", seconds: "wfSecondsFor" } as const)[unit] ?? "wfSecondsFor", { count });
}

/** What a step does with what it was given, where that alone says too little: how long it waits, how often it goes round. */
function saysOf(t: Words, step: Step, says: string): string {
  if (step.type === "delay") return waitSays(t, step);
  if (step.type !== "repeat") return says;
  const count = Number(step.inputs?.times) || 0;
  return count ? t("wfRepeatsTimes", { count }) : t("wfRepeatsEach", { items: says });
}

/** One of a branch step's ways on: its letter, its name and what must hold for it over the steps it goes by, and its own window. */
export function BranchBox(props: { branch: Branch; at: number; says: string; left: boolean; onOpen: () => void; onMove?: (by: number) => void; onRemove?: () => void; children: ReactNode }) {
  const { t } = useKnown();
  const { branch, at } = props;
  const letter = t("wfBranchNumber", { at: String.fromCharCode(65 + at) });
  return (
    <section className="m-wf-branch" data-color={branch.color ?? BRANCH_COLORS[at % BRANCH_COLORS.length]} aria-label={[letter, branch.name].filter(Boolean).join(" ")} data-moves={props.onMove && ""}>
      <div className="m-wf-branch-head">
        <button type="button" onClick={props.onOpen}>
          <h4><span className="m-wf-branch-letter">{letter}</span> {branch.name && <EmojiWords text={branch.name} />}</h4>
          <p className={props.left ? "m-wf-branch-if m-wf-missing" : "m-wf-branch-if"}>{props.left ? t("wfStepUnfinished") : <Chips text={props.says} />}</p>
        </button>
        <span className="m-wf-tools">
          {props.onMove && <Grip onMove={props.onMove} />}
          {props.onRemove && <button type="button" className="m-icon-button" aria-label={t("delete")} title={t("delete")} onClick={props.onRemove}><I.Trash size={16} /></button>}
          <button type="button" className="m-icon-button" aria-label={t("edit")} title={t("edit")} onClick={props.onOpen}><I.Edit size={16} /></button>
        </span>
      </div>
      {props.children}
    </section>
  );
}
