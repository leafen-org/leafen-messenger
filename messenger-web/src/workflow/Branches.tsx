// A branch step's ways on: each with its name and color and what must hold
// for it ("지정한 규칙이 충족되는 첫 브랜치에서 계속 진행"), the last one, if it
// asks nothing, for everything else. A window holds one of them; the others
// are opened from their own boxes on the page.
import { useContext, useRef, useState } from "react";

import { emojiChar } from "../emoji";
import { EmojiPicker } from "../EmojiPicker";
import * as I from "../icons";
import { SelectField } from "../SelectField";
import { Under } from "../Under";
import type { Word } from "../words";
import { useKnown } from "./context";
import { PickOne } from "./fields";
import { newID, type Branch, type Condition, type Step, type Value } from "./model";
import { Said, useMark } from "./required";
import { Values, VarText } from "./Variables";

/** The most branches a step has. */
export const MOST_BRANCHES = 15;
// A branch's colors, "none" for the line's own: one that says none has its place's of these, as those made before it could.
export const BRANCH_COLORS = ["blue", "green", "yellow", "orange", "red", "purple"];
const OFFERED = ["none", ...BRANCH_COLORS.slice(0, 5)];
const blank = (): Condition => ({ variable: "", operator: "" });
// A branch for what no other's rule holds for, as what is checked is picked.
const FALLBACK = "fallback";
const OPERATORS: [string, Word][] = [
  ["is", "opIs"], ["is_not", "opIsNot"], ["contains", "opContains"], ["not_contains", "opNotContains"],
  ["greater", "opGreater"], ["at_least", "opAtLeast"], ["less", "opLess"], ["at_most", "opAtMost"],
  ["is_empty", "opIsEmpty"], ["is_not_empty", "opIsNotEmpty"],
];
const OF_PARTS = ["contains", "not_contains"], OF_NUMBERS = ["greater", "at_least", "less", "at_most"];
const UNASKED = new Set(["is_empty", "is_not_empty"]);
const NAMED: Record<string, "people" | "channels"> = { user: "people", users: "people", channel: "channels", channels: "channels" };

/** A branch step with one more way on, before the one for everything else; and that way's ID. */
export function withBranch(step: Step): { step: Step; branch: string } {
  const branches = step.branches ?? [], rest = branches.length > 1 && !branches.at(-1)!.conditions?.length ? branches.slice(-1) : [];
  const id = newID("b");
  return { step: { ...step, branches: [...branches.slice(0, branches.length - rest.length), { id, color: "none", conditions: [blank()], steps: [] }, ...rest] }, branch: id };
}

/** What must hold for a branch, in words: each condition by its value's name, or that no other's held. */
export function conditionsSaid(t: (word: Word, fill?: Record<string, string>) => string, branch: Branch, named: (value: string) => string): string {
  const conditions = (branch.conditions ?? []).filter((one) => one.variable);
  if (conditions.length === 0) return t("wfOtherwiseSaid");
  const said = conditions.map((one) => {
    const how = t(OPERATORS.find(([id]) => id === one.operator)?.[1] ?? "opIs");
    return [named(`{{${one.variable}}}`), how, UNASKED.has(one.operator) ? "" : named(one.value ?? "")].filter(Boolean).join(" ");
  });
  return said.join(` ${t(branch.any ? "wfOrWord" : "wfAndWord")} `);
}

const ruled = ({ variable, operator, value }: Condition) => Boolean(variable && operator && (UNASKED.has(operator) || value));
/** The branch of a step for what no other's rule holds for: its last, asking nothing beside others. */
const restOf = (branches: Branch[]) => (branches.length > 1 && !branches.at(-1)!.conditions?.length ? branches.at(-1) : undefined);
export const isRest = (step: Step, branch: Branch) => restOf(step.branches ?? []) === branch;
/** Whether a step's branch says when it is gone on by. */
export const whenSaid = (step: Step, id?: string): boolean => {
  const branches = step.branches ?? [], branch = branches.find((one) => one.id === id) ?? branches[0];
  return Boolean(branch) && (branch === restOf(branches) || Boolean(branch!.conditions?.length) && branch!.conditions!.every(ruled));
};

/** One branch of a step, by its ID: what must hold for it, its name and its color. */
export function BranchField(props: { step: Step; branch?: string; onChange: (step: Step) => void }) {
  const { t } = useKnown();
  const branches = props.step.branches ?? [];
  const at = Math.max(0, branches.findIndex((one) => one.id === props.branch)), branch = branches[at]!;
  const rest = restOf(branches);
  const mark = useMark("conditions", !whenSaid(props.step, branch.id));
  const put = (next: Branch[]) => props.onChange({ ...props.step, branches: next });
  const set = (next: Partial<Branch>) => put(branches.map((one) => (one === branch ? { ...one, ...next } : one)));
  // One made what is gone on by when no other's rule holds: the last, asking nothing.
  const fallBack = () => put([...branches.filter((one) => one !== branch), { ...branch, name: branch.name ?? t("wfOtherwise"), conditions: [], any: undefined }]);
  const conditions = branch.conditions?.length ? branch.conditions : [blank()];
  const color = colorOf(branch, at);
  return (
    <div className="m-wf-branches">
      <p className="m-wf-note"><I.Info size={16} /> <span>{t("wfBranchHelp")}</span></p>
      <div className="m-wf-field m-wf-rules" ref={mark.ref} onBlur={mark.onBlur} aria-invalid={mark.said || undefined}>
        <span>{t("wfOnlyIf")}</span>
        {conditions.map((condition, index) => (
          <ConditionField
            key={index}
            condition={condition}
            rest={branch === rest}
            onFallback={conditions.length === 1 && branches.length > 1 && (!rest || branch === rest) ? fallBack : undefined}
            onChange={(next) => set({ conditions: conditions.map((one, other) => (other === index ? next : one)) })}
            onRemove={conditions.length > 1 ? () => set({ conditions: conditions.filter((_, other) => other !== index) }) : undefined}
          />
        ))}
        {mark.said && <Said t={t} />}
        {branch !== rest && (
          <div className="m-wf-question-foot">
            <button type="button" className="m-plain m-small" disabled={!conditions.every(ruled) || conditions.length >= 10} onClick={() => set({ conditions: [...conditions, blank()] })}>
              <I.Plus size={14} /> {t("wfAddCondition")}
            </button>
            {conditions.length > 1 && (
              <SelectField small label={t("wfMatch")} value={branch.any ? "any" : "all"} onChange={(value) => set({ any: value === "any" || undefined })}
                options={[{ value: "all", label: t("wfMatchAll") }, { value: "any", label: t("wfMatchAny") }]} />
            )}
          </div>
        )}
      </div>
      <label className="m-wf-field">
        <span>{t("wfBranchName")}<small> {t("optionalWord")}</small></span>
        <NameWithEmoji value={branch.name ?? ""} onChange={(name) => set({ name: name || undefined })} />
        <small className="m-dim">{t("wfBranchNameHelp")}</small>
      </label>
      <div className="m-wf-colors" role="radiogroup" aria-label={t("colorWord")}>
        {[...OFFERED, ...(OFFERED.includes(color) ? [] : [color])].map((one) => (
          <button
            key={one}
            type="button"
            role="radio"
            data-color={one}
            aria-checked={color === one}
            aria-label={one === "none" ? t("notifyNothing") : t(`color_${one}` as Word)}
            onClick={() => set({ color: one })}
          />
        ))}
      </div>
    </div>
  );
}

const NAME_MOST = 60;
/** A branch's name, an emoji put where the caret is by the button at its end. */
function NameWithEmoji(props: { value: string; onChange: (name: string) => void }) {
  const { t } = useKnown();
  const [open, setOpen] = useState(false);
  const field = useRef<HTMLInputElement>(null);
  const put = (name: string) => {
    const at = field.current?.selectionStart ?? props.value.length;
    props.onChange(`${props.value.slice(0, at)}${emojiChar(name) ?? `:${name}:`}${props.value.slice(at)}`.slice(0, NAME_MOST));
    setOpen(false);
    field.current?.focus();
  };
  return (
    <span className="m-wf-counted m-wf-branch-name">
      <input ref={field} value={props.value} maxLength={NAME_MOST} placeholder={t("wfBranchNameExample")} onChange={(event) => props.onChange(event.target.value)} />
      <span className="m-menu-holder">
        <button type="button" className="m-icon-button" aria-label={t("wfAddEmoji")} title={t("wfAddEmoji")} aria-expanded={open} onClick={() => setOpen(!open)}><I.Smile size={16} /></button>
        {open && <Under plain label={t("wfAddEmoji")} onClose={() => setOpen(false)}><EmojiPicker t={t} onClose={() => setOpen(false)} onPick={put} /></Under>}
      </span>
    </span>
  );
}

const colorOf = (branch: Branch, at: number) => branch.color ?? BRANCH_COLORS[at % BRANCH_COLORS.length]!;

// What is checked first; then how; then with what — each asked once the one before is chosen.
function ConditionField(props: { condition: Condition; rest: boolean; onChange: (next: Condition) => void; onFallback?: () => void; onRemove?: () => void }) {
  const known = useKnown();
  const { t } = known;
  const { values, nameOf } = useContext(Values);
  const { condition } = props;
  const about = values.find((one) => one.name === condition.variable);
  const named = about && NAMED[about.type];
  const asks = condition.operator !== "" && !UNASKED.has(condition.operator);
  const words = condition.value ?? "";
  const setValue = (value: string) => props.onChange({ ...condition, value });
  // Of a number, a person, a channel or one of a few choices, a part says nothing. One chosen before stays.
  const number = about?.type === "number", wholly = number || Boolean(named) || (about?.type === "text" && Boolean(about.options?.length));
  const operators = OPERATORS.filter(([id]) => id === condition.operator || !(wholly && OF_PARTS.includes(id)) && (number || !OF_NUMBERS.includes(id)));
  // The values before it, by where each comes from.
  const before = (name: (value: Value) => string, but?: Value) =>
    [...new Set(values.map((one) => one.from))].flatMap((from) => values.filter((one) => one.from === from && one !== but).map((one) => ({ value: name(one), label: one.label, part: nameOf(from) })));
  // An answer picked from what a form offers is checked against one of those, or another value.
  const picks = about?.options?.length ? [...about.options.map((one) => ({ value: one, label: one, part: t("wfRecommended") })), ...before((one) => `{{${one.name}}}`, about)] : undefined;
  return (
    <div className="m-wf-condition">
      <SelectField label={t("wfPickVariable")} value={props.rest ? FALLBACK : condition.variable} placeholder={t("wfPickVariable")} search
        onChange={(variable) => (variable === FALLBACK ? props.onFallback?.() : props.onChange({ variable, operator: "", value: undefined }))}
        options={[...(props.onFallback ? [{ value: FALLBACK, label: t("wfOtherwise"), about: t("wfOtherwiseSaid"), part: t("wfFallback") }] : []), ...before((one) => one.name)]} />
      {condition.variable && (
        <SelectField label={t("operatorWord")} placeholder={t("wfPickOperator")} value={condition.operator} options={operators.map(([id, word]) => ({ value: id, label: t(word) }))}
          onChange={(operator) => props.onChange({ ...condition, operator, ...(UNASKED.has(operator) ? { value: undefined } : {}) })} />
      )}
      {asks && (named ? (
        <PickOne label={t("valueWord")} placeholder={t("choosePlaceholder")} choices={known[named]} of={[about!.type]} value={words} onPick={setValue} />
      ) : picks ? (
        <SelectField label={t("valueWord")} placeholder={t("choosePlaceholder")} search value={words} onChange={setValue}
          options={words && !picks.some((one) => one.value === words) ? [{ value: words, label: words, part: t("wfRecommended") }, ...picks] : picks} />
      ) : <VarText label={t("valueWord")} value={words} placeholder={t("valueWord")} onChange={setValue} />)}
      {props.onRemove && <button type="button" className="m-icon-button" aria-label={t("delete")} onClick={props.onRemove}><I.Close size={14} /></button>}
    </div>
  );
}
