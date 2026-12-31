// A workflow's builder: its picture, name and what it says of itself at the top
// with publishing beside it; below, what starts it and its steps one under
// another, each opened by a press, branches and repeats with their own steps
// within. What is changed is kept at once as a draft; what runs stays as it was
// published.
import { useEffect, useMemo, useRef, useState } from "react";

import { acted, sayDone, sayWhy } from "../act";
import { callMethod } from "../api";
import { broadcast } from "../liveBus";
import { Confirm } from "../Confirm";
import { ReadFailed, refusalWords } from "../FailedLine";
import * as I from "../icons";
import { onLeaving } from "../leaving";
import type { Words } from "../words";
import { aboutWorkflow } from "./aboutWorkflow";
import { keptWays, waysToMake, withEachWay, withWays } from "./buttonWays";
import { chip } from "./chips";
import { conditionsSaid, isRest, MOST_BRANCHES, whenSaid, withBranch } from "./Branches";
import { KnownHere, useKnown } from "./context";
import { called, copyStep, inBlock, kindOf, started, through, valuesAt, whole, type Branch, type Button, type Definition, type Problem, type Step, type Workflow } from "./model";
import { DetailsDialog, PermissionsDialog, PublishDialog } from "./PublishDialog";
import { Published, publishedAt } from "./Published";
import type { Kept } from "./ShutOut";
import { BranchBox, StepCard } from "./StepCard";
import { messageSaid, StepDialog, stepSays } from "./StepDialog";
import { startLine } from "./startWords";
import { ready, STARTS, TriggerDialog } from "./TriggerDialog";
import { WorkflowMark } from "./WorkflowMark";
import { WorkflowMenu } from "./WorkflowMenu";

type Shared = {
  t: Words;
  language: string;
  people: { id: string; name: string }[];
  names: Record<string, string>;
  channels: { id: string; name: string; placeName?: string }[];
  say: (text: string) => void;
  // The workspace's name, as who may start one says it.
  place: string;
};

export function Builder(props: Shared & { id: string; onClose: () => void; onOpen: (id: string) => void; onLog: () => void }) {
  const { t, id } = props;
  const [workflow, setWorkflow] = useState<Workflow | null>(null);
  const [why, setWhy] = useState("");
  const load = async () => {
    setWhy("");
    const answer = await callMethod("workflows.info", { workflow_id: id });
    if (!answer.ok) return setWhy(answer.error);
    setWorkflow(answer.workflow as Workflow);
  };
  useEffect(() => {
    setWorkflow(null);
    void load();
  }, [id]);
  if (why) return <div className="m-page"><ReadFailed t={t} why={why} words={t("wfReadFailed")} onRetry={() => void load()} /></div>;
  if (!workflow) return <div className="m-page" aria-busy="true" />;
  // One who may use it but not change it sees it as its card does, to start it from.
  if (!workflow.definition) {
    const code = workflow.link?.split("/").at(-1);
    return (
      <div className="m-page m-wf-page">
        <div className="m-wf-none">
          <WorkflowMark workflow={workflow} size={72} />
          <p>{workflow.title}</p>
          {workflow.description && <span>{workflow.description}</span>}
          <span>{t("wfCannotEdit")}</span>
          {code && <button type="button" className="m-green" onClick={() => broadcast({ type: "start_workflow", workflow: workflow.id, title: workflow.title })}>{t("wfStart")}</button>}
          <button type="button" className="m-plain" onClick={props.onClose}>{t("wfBackToList")}</button>
        </div>
      </div>
    );
  }
  return (
    <KnownHere t={t} language={props.language} people={props.people} names={props.names} channels={props.channels} definition={workflow.definition}>
      <Editor {...props} workflow={workflow} onWorkflow={setWorkflow} reload={load} />
    </KnownHere>
  );
}

type Dialog =
  | { kind: "trigger" } | { kind: "step"; step: Step; branch?: string } | { kind: "add"; block: string; at: number; begin?: string } | { kind: "publish" } | { kind: "permissions" }
  | { kind: "details" } | { kind: "remove"; step: Step; branch?: string } | { kind: "republished"; at: ReturnType<typeof publishedAt> } | null;

function Editor(props: Shared & { workflow: Workflow; onWorkflow: (workflow: Workflow) => void; reload: () => Promise<void>; onClose: () => void; onOpen: (id: string) => void; onLog: () => void }) {
  const { t, workflow } = props;
  const known = useKnown();
  const definition = workflow.definition!;
  const [dialog, setDialog] = useState<Dialog>(null);
  const [saving, setSaving] = useState<"" | "going" | "failed">("");
  // What keeps it from being published, as the server last said of what it keeps.
  const [problem, setProblem] = useState<Problem | null>(workflow.problem ?? null);
  // How many things wait to be published, as the server last counted.
  const [changes, setChanges] = useState(workflow.changes);
  // What was changed on its way out: its button rests from the press on.
  const [going, setGoing] = useState(false);
  useEffect(() => setProblem(workflow.problem ?? null), [workflow.problem]);
  const [kept, setKept] = useState<Kept>(workflow);
  useEffect(() => setKept({ shut_out: workflow.shut_out, held_back: workflow.held_back }), [workflow.shut_out, workflow.held_back]);
  // Changes go to the server one after another, the newest last.
  const waiting = useRef<Record<string, string> | null>(null);
  const busy = useRef<Promise<boolean> | null>(null);
  const listed = useRef(Boolean(definition.trigger.type));
  const send = async (): Promise<boolean> => {
    if (busy.current) await busy.current;
    const args = waiting.current;
    if (!args) return true;
    waiting.current = null;
    setSaving("going");
    const sent = callMethod("workflows.update", { workflow_id: workflow.id, ...args }).then((answer) => {
      busy.current = null;
      if (answer.ok) {
        if (!waiting.current) setSaving("");
        // Among those edited lately once something starts it.
        if (!listed.current && args.definition && (JSON.parse(args.definition) as Definition).trigger.type) {
          listed.current = true;
          broadcast({ type: "workflows_changed" });
        }
        setProblem(("problem" in answer && answer.problem) || null);
        if ("problem" in answer) setKept({ shut_out: answer.shut_out, held_back: answer.held_back });
        if ("changes" in answer) setChanges(answer.changes);
        if (args.publish_trigger) {
          sayDone(t("wfStartChanged"));
          if (!waiting.current) void props.reload();
        }
        return true;
      }
      // A start changed in a workflow published meanwhile: it is read again as the server keeps it, and why said.
      if (answer.error === "trigger_fixed") return (setSaving(""), sayWhy(answer.error), void props.reload(), false);
      // A start that couldn't go out at once, as one who may not publish changed it, waits to be published as a step does.
      if (args.publish_trigger && answer.error !== "network") {
        const { publish_trigger: _, ...rest } = args;
        waiting.current = { ...rest, ...waiting.current };
        return (sayWhy(answer.error, typeof answer.detail === "string" ? answer.detail : ""), send());
      }
      // What wasn't kept waits for the next change, or for trying again.
      waiting.current = { ...args, ...waiting.current };
      setSaving("failed");
      return false;
    });
    busy.current = sent;
    return sent;
  };
  const keep = (next: Partial<Workflow>) => {
    props.onWorkflow({ ...workflow, ...next, is_changed: workflow.is_published && Boolean(next.definition) ? true : workflow.is_changed });
    waiting.current = {
      ...waiting.current,
      ...(next.definition ? { definition: JSON.stringify(next.definition) } : {}),
      ...(next.title !== undefined ? { title: next.title } : {}),
      ...(next.description !== undefined ? { description: next.description } : {}),
    };
    void send();
  };
  useEffect(() => onLeaving(async () => !waiting.current || (await send()), () => !waiting.current), []);
  const define = (next: Partial<Definition>) => keep({ definition: { ...definition, ...next } });
  // What starts one that runs goes out as it is changed, its steps waiting to be published.
  const restart = (trigger: Definition["trigger"]) => {
    waiting.current = { ...waiting.current, publish_trigger: "true" };
    define({ trigger });
  };
  const values = useMemo(() => valuesAt(t, definition, known.columns), [definition, known.columns, t]);
  const order = useMemo(() => numbered(definition.steps), [definition.steps]);
  const start = STARTS.find(([type]) => type === definition.trigger.type);
  // A place values come from, as the list of them names it: the start by its kind, a step by its number.
  const nameOf = (from: string) => {
    if (from === "trigger") return t(start?.[1] ?? "wfWhenStarts");
    const step = order.get(from);
    return step ? `${step.at}. ${called(t, kindOf(step.step.type) ?? { word: "wfGoneStep" })}` : "";
  };
  const labels = useMemo(() => new Map([...values.values()].flat().map((one) => [one.name, one.label])), [values]);
  const named = (value: string) => {
    known.wantFile(value);
    const place = props.names[value] ?? known.channels.find((one) => one.id === value)?.name ?? known.fileTitles[value];
    return place ?? value.replace(/\{\{([^}]+)\}\}/g, (_, name: string) => chip(labels.get(name) ?? t("wfGoneVariable")));
  };
  const change = (block: string, how: (steps: Step[]) => Step[]) => define({ steps: inBlock(definition.steps, block, how) });
  // The form nearest before a place, whose answers a message there starts with.
  const formBefore = (at: string) => {
    const from = [...(values.get(at) ?? [])].reverse().find((one) => order.get(one.from)?.step.type === "form")?.from;
    return from ? order.get(from)?.step : undefined;
  };
  // What is left to fill in, by the card it is on, as a workflow isn't published until it is whole: the start
  // (unset, or without what it asks), a step, or the workflow itself.
  const startLeft = !start || !ready(definition.trigger) || (problem?.step === "" && /^((no|invalid)_trigger|start_passed)$/.test(problem.code));
  const stepLeft = (step: Step) => {
    if (!whole(step)) return t("wfStepUnfinished");
    if (problem?.step !== step.id) return "";
    return (problem.code !== "missing_input" && refusalWords(t, problem.code)) || t("wfStepUnfinished");
  };
  const wholeLeft = problem && problem.step === "" && problem.code !== "no_steps" && !startLeft ? refusalWords(t, problem.code) : "";
  const unready = startLeft || definition.steps.length === 0 || [...order.values()].some(({ step }) => stepLeft(step) !== "") || Boolean(problem);
  // One published before goes out as it is now, who may start it staying as it was.
  const republish = async () => {
    setGoing(true);
    const answer = (await send()) ? await acted("workflows.publish", { workflow_id: workflow.id }) : null;
    setGoing(false);
    if (!answer?.ok) return;
    void props.reload();
    setDialog({ kind: "republished", at: publishedAt(answer) });
  };
  const put = (step: Step) => define({ steps: replaced(definition.steps, step.id, [step]) });
  // A branch goes at once while there is nothing in it, else once it is asked.
  const dropBranch = (step: Step, branch: Branch, asked = false) =>
    branch.steps?.length && !asked
      ? setDialog({ kind: "remove", step, branch: branch.id })
      : put({ ...step, branches: step.branches!.filter((one) => one.id !== branch.id) });
  const block = (id: string, steps: Step[]) => (
    <div className="m-wf-block" role="list">
      {steps.map((step, at) => (
        <StepCard
          key={step.id}
          step={step}
          at={order.get(step.id)?.at ?? ""}
          says={step.type === "form" ? named(String(step.inputs?.title ?? "")) : stepSays(step, named)}
          message={messageSaid(step, labels)}
          to={/^send_(channel|user)$/.test(step.type) ? stepSays(step, named) : ""}
          buttons={(step.inputs?.buttons as Button[] | undefined) ?? []}
          workflow={workflow}
          left={stepLeft(step)}
          onOpen={() => setDialog({ kind: "step", step })}
          onMove={steps.length > 1 ? (by) => change(id, (now) => moved(now, at, by)) : undefined}
          onCopy={() => change(id, (now) => [...now.slice(0, at + 1), copyStep(step), ...now.slice(at + 1)])}
          onRemove={() => setDialog({ kind: "remove", step })}
          onSuggest={at === steps.length - 1 && step.type === "form" ? (begin) => setDialog({ kind: "add", block: id, at: steps.length, begin }) : undefined}
          onWays={waysToMake(definition.steps, step) ? () => define({ steps: withEachWay(definition.steps, step) }) : undefined}
        >
          {step.branches?.map((branch, index) => (
            <BranchBox key={branch.id} branch={branch} at={index} says={conditionsSaid(t, branch, named)} left={!whenSaid(step, branch.id)}
              onMove={isRest(step, branch) || step.branches!.filter((one) => !isRest(step, one)).length < 2 ? undefined : (by) => put({ ...step, branches: moved(step.branches!, index, by) })}
              onOpen={() => setDialog({ kind: "step", step, branch: branch.id })} onRemove={step.branches!.length > 1 ? () => dropBranch(step, branch) : undefined}>
              {block(branch.id, branch.steps ?? [])}
            </BranchBox>
          ))}
          {step.branches && step.branches.length < MOST_BRANCHES && (
            <button type="button" className="m-wf-add m-wf-add-branch" onClick={() => setDialog({ kind: "step", ...withBranch(step) })}><I.Plus size={16} /> {t("wfBranch")}</button>
          )}
          {step.type === "repeat" && <section className="m-wf-branch" aria-label={t("wfEachTime")}><h4>{t("wfEachTime")}</h4>{block(step.id, step.steps ?? [])}</section>}
        </StepCard>
      ))}
      {/* The first stands as a step's card would, its mark a plus; after others, it is a line of its own. Before the
          event that starts it: dimmed, its tip saying why, pressed doing nothing. */}
      <button type="button" className={steps.length === 0 ? "m-wf-add m-wf-add-first" : "m-wf-add"} aria-disabled={!start || undefined} title={start ? undefined : t("wfAddStepFirst")}
        onClick={() => start && setDialog({ kind: "add", block: id, at: steps.length })}>
        {steps.length === 0 ? <span className="m-wf-mark"><I.Plus size={20} /></span> : <I.Plus size={16} />} {t("wfAddStep")}
      </button>
    </div>
  );
  return (
    <div className="m-page m-wf-builder">
      <header className="m-page-head m-wf-head">
        <button type="button" className="m-wf-name" aria-label={t("wfEditDetails")} title={t("wfEditDetails")} onClick={() => setDialog({ kind: "details" })}>
          <WorkflowMark workflow={workflow} size={24} />
          <strong>{workflow.title}</strong>
          <span>{aboutWorkflow(t, workflow)}</span>
        </button>
        <span className="m-viewer-gap" />
        {saving === "failed" ? (
          <span className="m-wf-missing" role="alert">{t("wfNotKept")} <button type="button" className="m-plain m-small" onClick={() => void send()}>{t("tryAgain")}</button></span>
        ) : wholeLeft ? (
          <span className="m-wf-missing" role="status">{wholeLeft}</span>
        ) : (
          <span className="m-dim">{workflow.is_published && !workflow.is_changed ? publishedAgo(t, props.language, workflow.published) : t(workflow.is_published ? "wfChangedSince" : workflow.trigger_fixed ? "wfUnpublishedKind" : "wfNotPublished")}</span>
        )}
        <button
          type="button"
          className="m-green"
          disabled={unready || going || (workflow.is_published && !workflow.is_changed && !workflow.take_over)}
          aria-busy={going || undefined}
          // One that ran before runs again as it is pressed, its name and who may start it as they were.
          onClick={() => void (workflow.is_published || workflow.trigger_fixed ? republish() : send().then((went) => went && setDialog({ kind: "publish" })))}
        >{t(workflow.is_changed ? "wfPublishChanges" : "wfPublish")}{workflow.is_changed && Boolean(changes) && <span className="m-wf-changes">{changes}</span>}</button>
        <WorkflowMenu
          t={t}
          workflow={workflow}
          say={props.say}
          onPermissions={() => setDialog({ kind: "permissions" })}
          onLog={props.onLog}
          onOpen={props.onOpen}
          onGone={props.onClose}
          onChanged={() => void props.reload()}
        />
      </header>
      <div className="m-wf-canvas">
        {!start && <p className="m-wf-intro">{t("wfIntro")}</p>}
        <h3>{t("wfStartsWhen")}</h3>
        <button type="button" className="m-wf-card" onClick={() => setDialog({ kind: "trigger" })}>
          <span className="m-wf-mark">{start ? <StartIcon of={start[3]} /> : <I.Workflow size={18} />}</span>
          <span>
            <strong>{start && !startLeft ? startLine(t, props.language, definition.trigger, named) : t(start ? start[1] : "wfPickEvent")}</strong>
            {start && startLeft && <small>{problem?.code === "start_passed" ? t("why_start_passed") : startLeftSays(t, definition)}</small>}
          </span>
          <I.Edit size={16} />
        </button>
        <h3>{t("wfThenDo")}</h3>
        {block("", definition.steps)}
      </div>
      {dialog?.kind === "trigger" && (
        <TriggerDialog
          trigger={definition.trigger}
          fixed={workflow.trigger_fixed}
          webhook={workflow.webhook && `${window.location.origin}${workflow.webhook}`}
          webhookUnread={workflow.webhook_unread}
          onNewWebhook={async () => {
            const answer = await acted("workflows.update", { workflow_id: workflow.id, new_webhook: "true" });
            if (!answer.ok || !("webhook" in answer)) return;
            props.onWorkflow({ ...workflow, webhook: answer.webhook, webhook_unread: false });
            sayDone(t("wfAddressRenewed"));
          }}
          link={workflow.link && `${window.location.origin}${workflow.link}`}
          onClose={() => setDialog(null)}
          runs={workflow.is_published}
          onSave={(trigger) => (setDialog(null), workflow.is_published ? restart(trigger) : define({ trigger }))}
        />
      )}
      {dialog?.kind === "step" && (
        <StepDialog
          step={withWays(definition.steps, dialog.step)}
          branch={dialog.branch}
          values={values.get(dialog.step.id) ?? started(t, definition.trigger, known.columns)}
          nameOf={nameOf}
          onClose={() => setDialog(null)}
          onSave={(step, more = []) => (setDialog(null), define({ steps: keptWays(replaced(definition.steps, dialog.step.id, [step, ...more]), step) }))}
        />
      )}
      {dialog?.kind === "add" && (
        <StepDialog
          begin={dialog.begin}
          form={formBefore(`${dialog.block}/end`)}
          values={values.get(`${dialog.block}/end`) ?? []}
          nameOf={nameOf}
          onClose={() => setDialog(null)}
          onSave={(step, more = []) => {
            setDialog(null);
            define({ steps: keptWays(inBlock(definition.steps, dialog.block, (now) => [...now.slice(0, dialog.at), step, ...more, ...now.slice(dialog.at)]), step) });
            sayDone(t("wfStepAdded", { step: called(t, kindOf(step.type) ?? { word: "wfGoneStep" }) }));
          }}
        />
      )}
      {dialog?.kind === "remove" && (
        <Confirm
          t={t}
          title={t(dialog.branch ? "wfRemoveBranch" : "wfRemoveStep")}
          help={t(dialog.branch ? "wfRemoveBranchHelp" : "wfRemoveStepHelp")}
          yes={t("delete")}
          danger
          onClose={() => setDialog(null)}
          onYes={() => {
            const branch = dialog.step.branches?.find((one) => one.id === dialog.branch);
            setDialog(null);
            if (branch) dropBranch(dialog.step, branch, true);
            else define({ steps: without(definition.steps, dialog.step.id) });
          }}
        />
      )}
      {dialog?.kind === "details" && <DetailsDialog workflow={workflow} onClose={() => setDialog(null)} onKeep={(next) => (setDialog(null), keep(next))} />}
      {dialog?.kind === "permissions" && <PermissionsDialog workflow={workflow} place={props.place} onClose={() => setDialog(null)} onSaved={() => (setDialog(null), void props.reload())} />}
      {dialog?.kind === "publish" && (
        <PublishDialog
          workflow={{ ...workflow, ...kept }}
          place={props.place}
          say={props.say}
          onClose={() => setDialog(null)}
          onPublished={() => void props.reload()}
          onPermissions={() => setDialog({ kind: "permissions" })}
        />
      )}
      {dialog?.kind === "republished" && <Published workflow={workflow} {...dialog.at} say={props.say} onClose={() => setDialog(null)} />}
    </div>
  );
}

const StartIcon = ({ of: Icon }: { of: typeof I.Thread }) => <Icon size={18} />;

/** What a start still asks, said on its card: the channel it watches, as a template asks for it first
 * ("워크플로를 시작할 채널 선택"), else that it is left to set up. */
function startLeftSays(t: Words, definition: Definition): string {
  const { trigger } = definition;
  const watches = trigger.type === "joined" || trigger.type === "reaction" || trigger.type === "keyword";
  return watches && !trigger.channels?.length ? t("wfPickStartChannel") : t("wfStartUnfinished");
}

/** Each step by its ID with its number: 1, 2, a branch's by its letter (A1, B1), a repeat's after its own (2.1) … */
function numbered(steps: Step[], before = ""): Map<string, { step: Step; at: string }> {
  const found = new Map<string, { step: Step; at: string }>();
  steps.forEach((step, index) => {
    const at = `${before}${index + 1}`;
    found.set(step.id, { step, at });
    step.branches?.forEach((branch, letter) => numbered(branch.steps ?? [], `${before.replace(/[\d.]+$/, "")}${String.fromCharCode(65 + letter)}`).forEach((value, key) => found.set(key, value)));
    if (step.type === "repeat") numbered(step.steps ?? [], `${at}.`).forEach((value, key) => found.set(key, value));
  });
  return found;
}

const moved = <T,>(all: T[], at: number, by: number): T[] => {
  const next = [...all];
  const [one] = next.splice(at, 1);
  next.splice(at + by, 0, one!);
  return next;
};
const replaced = (steps: Step[], id: string, by: Step[]) => through(steps, (now) => now.flatMap((one) => (one.id === id ? by : [one])));
const without = (steps: Step[], id: string) => through(steps, (now) => now.filter((one) => one.id !== id));

/** When a workflow was published, as its builder's head says it: "1분 미만 전에", "3일 전에". */
function publishedAgo(t: Words, language: string, at = 0): string {
  const seconds = Math.max(0, Date.now() / 1000 - at);
  if (seconds < 60) return t("wfPublishedJustNow");
  const [unit, size] = ([["day", 86400], ["hour", 3600], ["minute", 60]] as const).find(([, one]) => seconds >= one)!;
  return t("wfPublishedAgo", { ago: new Intl.RelativeTimeFormat(language, { numeric: "always" }).format(-Math.floor(seconds / size), unit) });
}

/** Makes a workflow — empty, or from a template — and answers its ID. */
export async function makeWorkflow(title: string, definition?: Definition, description = ""): Promise<string> {
  const answer = await acted("workflows.create", { title, description, ...(definition ? { definition: JSON.stringify(definition) } : {}) });
  return answer.ok ? String(answer.workflow_id) : "";
}
