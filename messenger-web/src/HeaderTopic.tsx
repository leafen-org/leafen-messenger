// A channel's topic at its head: its first line as far as there is room, all of
// it said over it as the pointer rests there; pressed, it is edited, by whoever
// may, "Edit" standing at its end meanwhile. A link in it is still followed.
import { tells, useChannelRules } from "./channelRules";
import type { Conversation } from "./Frame";
import { useGuest } from "./guest";
import { broadcast } from "./liveBus";
import { plainLines, SlackText, useNamesInLines } from "./mrkdwn";
import type { Words } from "./words";

type At = Extract<Conversation, { kind: "channel" }>;

export function HeaderTopic({ t, current, names, archived }: { t: Words; current: At; names: Record<string, string>; archived: boolean }) {
  const guest = useGuest();
  const rules = useChannelRules(current.id);
  useNamesInLines();
  const topic = current.topic?.trim();
  if (!topic) return null;
  const edits = tells(rules, "can_set_topic", { guest, outside: current.member === false, archived });
  const whole = plainLines(topic, names).replace(/\s*\n\s*/g, " ");
  const line = <span className="m-topic-words" dir="auto"><SlackText text={topic.split("\n")[0]!} names={names} me="" /></span>;
  if (!edits) return <span className="m-header-topic m-topic-line" title={whole}>{line}</span>;
  return (
    <span className="m-header-topic m-topic-line m-topic-edits">
      {line}
      <span className="m-topic-edit" aria-hidden="true">{t("edit")}</span>
      {/* Over all of it; a stop of its own for the keys, beside the row of tools it stands in. */}
      <button type="button" data-tab-own="" aria-label={t("editOf", { what: t("topic") })} title={whole}
        onClick={() => broadcast({ type: "edit_about", what: "topic", channel: current.id, conversation: current })} />
    </span>
  );
}
