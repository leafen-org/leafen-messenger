// The branch a message's button leads to ("버튼마다 브랜치 추가"): one of a branch
// step after the message, whose one rule is that this button was the one pressed.
// The message's card makes one for each button; its window has each button know
// its own, so the rule goes by the button's words as they change. A step as it
// is kept says nothing of it.
import { goesOn, newID, through, type Branch, type Button, type Step } from "./model";

const buttonsOf = (step: Step) => (step.inputs?.buttons as Button[] | undefined) ?? [];
const about = (step: Step) => `${step.id}.button`;
const rule = (step: Step, button: Button) => ({ variable: about(step), operator: "is", value: button.label });
// What a branch says of the button that leads to it, by the button's words; undefined for one of another rule.
const leads = (step: Step, branch: Branch) => {
  const [one, more] = branch.conditions ?? [];
  return one && !more && one.variable === about(step) && one.operator === "is" ? one.value : undefined;
};
// Where the step with those branches is, among the steps the message is one of: -1 for none.
const wayOf = (steps: Step[], step: Step) => {
  const at = steps.findIndex((one) => one.id === step.id);
  return at < 0 ? -1 : steps.findIndex((one, index) => index > at && Boolean(one.branches?.some((branch) => leads(step, branch) !== undefined)));
};

/** A message step as its window shows it: each button that has a branch of its own with that branch's ID. */
export function withWays(steps: Step[], step: Step): Step {
  if (!step.inputs?.buttons) return step;
  let branches: Branch[] = [];
  through(steps, (now) => {
    const way = wayOf(now, step);
    if (way >= 0) branches = now[way]!.branches!;
    return now;
  });
  const buttons = buttonsOf(step).map((button) => {
    const branch = goesOn(button) ? branches.find((one) => leads(step, one) === button.label) : undefined;
    return branch ? { ...button, branch: branch.id } : button;
  });
  return { ...step, inputs: { ...step.inputs, buttons } };
}

/** Whether a message's buttons could each lead to a branch of its own, and none does yet: there are several, by words of their own. */
export function waysToMake(steps: Step[], step: Step): boolean {
  const labels = buttonsOf(step).filter(goesOn).map((one) => one.label);
  return labels.length > 1 && new Set(labels).size === labels.length && !buttonsOf(withWays(steps, step)).some((one) => one.branch);
}

/** The steps with a branch for each of a message's buttons, in the buttons' order. */
export const withEachWay = (steps: Step[], step: Step): Step[] =>
  keptWays(steps, { ...step, inputs: { ...step.inputs, buttons: buttonsOf(step).map((one) => (goesOn(one) ? { ...one, branch: newID("b") } : one)) } });

/** The steps with a message as its window left it (shown, among them already): a branch step after it has a branch
 * for each button that leads to one, made right after it with the first. A branch no longer led to goes while there is
 * nothing in it. With steps in it, it is left without a rule, to be given one or deleted; a deleted button's stays as it is. */
export function keptWays(steps: Step[], shown: Step): Step[] {
  if (!shown.inputs?.buttons) return steps;
  const buttons = buttonsOf(shown);
  const kept = buttons.map(({ branch: _, ...button }) => button);
  const wanted = buttons.filter((one) => one.branch && goesOn(one));
  return through(steps, (now) => {
    const at = now.findIndex((one) => one.id === shown.id);
    if (at < 0) return now;
    const place = wayOf(now, shown);
    const had = place < 0 ? undefined : now[place]!;
    const branches = (had?.branches ?? []).flatMap((branch): Branch[] => {
      const was = leads(shown, branch);
      const button = wanted.find((one) => one.branch === branch.id);
      if (button) return [{ ...branch, name: branch.name === was ? button.label : branch.name, conditions: [rule(shown, button)] }];
      if (was === undefined) return [branch];
      if (!branch.steps?.length) return [];
      return [buttons.some((one) => one.label === was) ? { ...branch, conditions: [{ variable: "", operator: "" }] } : branch];
    });
    const rest = branches.length > 0 && !branches.at(-1)!.conditions?.length ? branches.splice(-1) : [];
    for (const button of wanted) {
      if (!branches.some((one) => one.id === button.branch)) branches.push({ id: button.branch!, color: "none", conditions: [rule(shown, button)], steps: [] });
    }
    const next = [...now];
    next[at] = { ...now[at]!, inputs: { ...now[at]!.inputs, buttons: kept } };
    const all = [...branches, ...rest];
    const some = branches.length > 0 || rest.some((one) => one.steps?.length);
    next.splice(had ? place : at + 1, had ? 1 : 0, ...(some ? [{ ...(had ?? { id: newID("s"), type: "branch" }), branches: all }] : []));
    return next;
  });
}
