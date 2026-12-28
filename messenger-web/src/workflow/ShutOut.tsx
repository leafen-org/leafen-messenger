// What a workflow can't do, said as it is published. The channels it can't post
// in: each kept to some, the workflow not among them, and who manages it, to be
// asked to let it in (PostingFlows.tsx) unless who publishes it does. And the steps it
// would stop at, as they do what who publishes it may do by hand and no more, and
// who may, to publish it themselves. Each of them is a way to their profile, which
// the window makes room for.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import { AT, ChannelWordsOf } from "../channelMark";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { ManagerNames } from "../ManagerNames";
import type { Word } from "../words";
import type { WorkflowHeldBack, WorkflowShutOut } from "../workflowsWire.generated";
import { useKnown } from "./context";
import { called, kindOf } from "./model";

/** What keeps a workflow, as the server answers it (shut_out, held_back). */
export type Kept = { shut_out?: WorkflowShutOut[]; held_back?: WorkflowHeldBack[] };

const heldWord = ({ why, managers }: WorkflowHeldBack): Word =>
  why === "calls" ? "wfHeldCalls" : why === "people" ? "wfHeldPeople" : why === "workspace" ? "wfHeldHere" : managers.length > 0 ? "wfHeldInChannel" : "wfHeldInChannelAdmins";

export function ShutOut({ kept, onClose }: { kept: Kept; onClose: () => void }) {
  const { t, language, names, channels: known } = useKnown();
  const { shut_out: channels = [], held_back: steps = [] } = kept;
  if (channels.length + steps.length === 0) return null;
  const channelName = (id: string) => (known.find((one) => one.id === id)?.name ?? names[id] ?? id).replace(/^#\s*/, "");
  const line = (key: string, word: Word, channel: string, managers: string[], step = "") => (
    <p key={key} className="m-wf-note">
      <I.Info size={16} />
      <span>
        {sentencePlaces({
          channel: channel && <strong><ChannelWordsOf id={channel} said={`#${AT}`} name={channelName(channel)} /></strong>,
          managers: <ManagerNames language={language} managers={managers} nameOf={(user) => names[user] ?? user} onOpen={(user) => (onClose(), broadcast({ type: "open_profile", user }))} />,
        }, (at) => t(word, { ...at, step }))}
      </span>
    </p>
  );
  return (
    <div className="m-wf-shut-out" role="note">
      {channels.map(({ channel, managers }) => line(channel, managers.length > 0 ? "wfShutOut" : "wfShutOutAdmins", channel, managers))}
      {steps.map((one) => line(`${one.step} ${one.why} ${one.channel ?? ""}`, heldWord(one), one.channel ?? "", one.managers, stepWords(t, one.step)))}
    </div>
  );
}

const stepWords = (t: ReturnType<typeof useKnown>["t"], type: string) => {
  const kind = kindOf(type);
  return kind ? called(t, kind) : type;
};
