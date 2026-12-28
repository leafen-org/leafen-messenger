// What a run did, in the words of its log: how it began, and each of its steps as what came of it — where a message
// went, a way there; the way a branch step went; a delay by when it was over.
import type { ReactNode } from "react";

import { ChannelMention } from "../ChannelMention";
import type { Word, Words } from "../words";
import { called, kindOf, type Run } from "./model";

const BEGAN: Record<string, Word> = {
  link: "wfLogByLink", schedule: "wfLogBySchedule", webhook: "wfLogByWebhook", reaction: "wfLogByReaction", keyword: "wfLogByKeyword", joined: "wfLogByJoined", list_item: "wfLogByList",
};

export const startedSays = (t: Words, run: Run): string => t(BEGAN[run.how ?? ""] ?? "wfLogStarted");

/** Whether a step is itself what a run waits for the end of; a message is sent, and its buttons waited for after. */
export const waitsIn = (type = ""): boolean => /^(form$|delay$|app:)/.test(type);

type Line = NonNullable<Run["log"]>[number];
// Where a channel stands in a line's words.
const AT = "\u0000";

/** A line of a run's log, by its place in it. */
export function StepSays({ t, run, at, when }: { t: Words; run: Run; at: number; when: (at: number) => string }) {
  const one = run.log![at]!;
  // The last step of a run that waits is the one it waits at.
  const waits = !one.ended && waitsIn(one.type) && run.status === "waiting" && at === run.log!.length - 1;
  return <li data-done={waits ? undefined : ""}>{says(t, one, waits)}<small>{when(one.type === "form" || one.type === "delay" ? one.ended ?? one.at : one.at)}</small></li>;
}

function says(t: Words, one: Line, waits: boolean): ReactNode {
  const step = one.type && called(t, kindOf(one.type) ?? { word: "wfGoneStep" });
  if (!step) return t("wfGoneStep");
  if (one.channel) {
    const [before, after] = t(one.type === "reply" ? "wfLogReplied" : "wfLogSent", { channel: AT }).split(AT);
    return <>{before}<ChannelMention id={one.channel} />{after}</>;
  }
  if (one.type === "form" && one.title) return t(waits ? "wfLogFormWaits" : "wfLogForm", { title: one.title });
  if (one.type === "delay") return t(waits ? "wfLogDelays" : "wfLogDelayed");
  if (one.branch === -1) return t("wfLogNoWay");
  if (one.branch !== undefined) {
    const letter = t("wfBranchNumber", { at: String.fromCharCode(65 + one.branch) });
    return t("wfLogWay", { branch: one.title ? `${letter} “${one.title}”` : letter });
  }
  if (one.times !== undefined) return one.times ? t("wfLogRepeats", { count: one.times }) : t("wfLogNoRepeats");
  return t("wfLogDid", { step });
}
