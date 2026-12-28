// What stands in the box's place where nothing may be written in a
// conversation, and why: archived, its people parted, another organization's
// and not approved yet, the account of who it is with switched off, or a
// channel few may post in.
import type { ReactNode } from "react";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import { act } from "./act";
import { AT, ChannelWords } from "./channelMark";
import { closeConversation } from "./channelDrawn";
import type { ChannelRules } from "./channelRules";
import { conversationName, type Conversation } from "./Frame";
import * as I from "./icons";
import type { Words } from "./words";

/** Of direct messages that ended as the other organization was disconnected; once the two are connected again, whoever
 * may opens them again here, by whom they are with. */
export function EndedBar({ t, rules, people }: { t: Words; rules: ChannelRules; people: string[] }) {
  const again = () => void act("conversations.open", { users: people.join(",") });
  return (
    <div className="m-archived-bar m-post-bar">
      {rules.mayReopen
        ? sentencePlaces({ reopen: <button type="button" className="m-marker-link" onClick={again}>{t("reopenBarLink")}</button> }, (at) => t("reopenBar", at))
        : t("endedBar")}
    </div>
  );
}

/** null where the reader may write, or may join it to. */
export function shutBar(o: {
  t: Words; current: Conversation; rules: ChannelRules; locked: boolean;
  waiting: boolean; archived: boolean; left: boolean; outside: boolean;
  // Not there for one who brings no channel back.
  onUnarchive?: () => void;
}): ReactNode {
  const { t, current, rules } = o;
  if (current.kind === "channel" && current.archived)
    return (
      <div className="m-archived-bar">
        {/* Its name set apart: "#name", a private one's name alone. */}
        {sentencePlaces({ unarchive: <button type="button" className="m-marker-link" onClick={o.onUnarchive}>{t("archivedBarLink")}</button> },
          (at) => (current.frozen || !o.onUnarchive ? t("frozenBar", { channel: AT }) : t("archivedBar", { channel: AT, ...at })),
          (said) => <ChannelWords said={said} name={conversationName(current)} marking={o.locked ? "none" : "always"} bold />)}
      </div>
    );
  if (o.waiting) return <div className="m-archived-bar m-post-bar" role="status">{t("connectWaitsBar")}</div>;
  if (rules.stays === "parted") return <div className="m-archived-bar m-post-bar">{t("partedBar")}</div>;
  if (o.archived && current.kind !== "channel") return <EndedBar t={t} rules={rules} people={(current.kind === "dm" ? [current.person] : current.people).map((one) => one.id)} />;
  if (o.left)
    return (
      <div className="m-archived-bar m-left-bar">
        <I.Archive size={18} /> <span>{t("deactivatedBar")}</span>
        <button type="button" className="m-outline" onClick={() => void closeConversation(current.id)}>{t("close")}</button>
      </div>
    );
  if (!o.outside && !rules.mayPost) return <div className="m-archived-bar m-post-bar">{t(rules.mayThread ? "postBarThreads" : "postBar")}</div>;
  return null;
}
