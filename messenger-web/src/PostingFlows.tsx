// The workflows that post in a channel kept to some, in the window of who
// posts there: each taken out by its ✕, and others let in by their names. An
// app let in stands among them. Nothing is shown where there are none.
import type { ConversationPrefsBot } from "./conversationsWire.generated";
import { PeoplePicker, type Choice } from "./PeoplePicker";
import { useEvery } from "./useEvery";
import type { Words } from "./words";
import type { Workflow } from "./workflow/model";
import { WorkflowMark } from "./workflow/WorkflowMark";

export function PostingFlows(props: { t: Words; bots: ConversationPrefsBot[]; picked: string[]; onPick: (bots: string[]) => void }) {
  const { t, bots } = props;
  // quiet: those let in stand by the names the channel's rules came with.
  const flows = useEvery<Workflow>("workflows.list", "workflows").items.filter((one) => one.is_published && one.bot);
  const choices: Choice[] = [
    ...flows.map((one) => ({ id: one.bot!, name: one.title, icon: <WorkflowMark workflow={one} size={20} /> })),
    ...bots.filter((bot) => !flows.some((one) => one.bot === bot.id)),
  ];
  if (choices.length === 0) return null;
  return (
    <div className="m-posting-flows">
      <strong>{t("postFlows")}</strong>
      <PeoplePicker t={t} label={t("postFlows")} placeholder={t("postFlowsPick")} choices={choices} picked={props.picked} onPick={props.onPick} />
    </div>
  );
}
