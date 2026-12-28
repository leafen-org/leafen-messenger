// The reactions under a message or a line of the messenger's own: one pill an
// emoji, the reader's own lit, who reacted said over it (ReactedBy.tsx), and
// after them the button that adds another, where one may (onMore).
import { useContext, useId } from "react";

import { useReacts, useStays } from "./channelRules";
import { emojiTitle, useEmojiNames } from "./emoji";
import { EmojiFace } from "./EmojiFace";
import * as I from "./icons";
import { KitPlaceContext } from "./kit/screen";
import type { MessageActions, ShownMessage } from "./Message";
import { ReactedTip, useReactedBy, type Reacted } from "./ReactedBy";
import { RESTS_SHORT, useTip } from "./tip";
import { sentences, type Words } from "./words";
import { startsSaid } from "./workflow/reactionStarts";

/** One reaction, as a pill that adds the reader's own or takes it back. */
export function ReactionPill({ t, reaction, count, me, starts, disabled, onPress }: {
  t: Words; reaction: Reacted; count: number; me: string; starts?: string; disabled?: boolean; onPress: (mine: boolean) => void;
}) {
  const tip = useTip(RESTS_SHORT);
  const id = useId();
  const { say, ...who } = useReactedBy(t, me)(reaction);
  const mine = reaction.users.includes(me);
  return (
    <button
      type="button"
      className={`m-reaction${mine ? " m-mine" : ""}`}
      data-own-tip=""
      aria-pressed={mine}
      aria-label={t("reactionPill", { count, emoji: emojiTitle(reaction.name, true) })}
      aria-description={sentences(t, [say(who), starts])}
      aria-disabled={disabled || undefined}
      onClick={() => !disabled && onPress(mine)}
      {...tip.on}
    >
      <span><EmojiFace name={reaction.name} /></span>
      <span>{count}</span>
      {tip.at && <ReactedTip t={t} at={tip.at} id={id} me={me} reaction={reaction} more={starts} />}
    </button>
  );
}

export function Reactions({ t, message, actions, onMore }: { t: Words; message: Pick<ShownMessage, "ts" | "reactions">; actions: Pick<MessageActions, "me" | "onReact">; onMore?: (by: HTMLElement) => void }) {
  useEmojiNames();
  const channel = useContext(KitPlaceContext)?.channel;
  // Where its people are parted what is there is still taken back; in a copy cut off nothing is.
  const reacts = useReacts(channel), stays = useStays(channel), cut = !reacts && stays !== "parted";
  if (!message.reactions?.length) return null;
  return (
    <div className="m-reactions">
      {message.reactions.map((reaction) => (
        <ReactionPill key={reaction.name} t={t} reaction={reaction} count={reaction.count} me={actions.me} starts={startsSaid(t, channel, reaction.name) || undefined}
          disabled={cut} onPress={(mine) => actions.onReact(message.ts, reaction.name, !mine)} />
      ))}
      {reacts && onMore && (
        <button type="button" className="m-reaction m-reaction-add" aria-label={t("addReaction")} title={t("addReaction")} onClick={(event) => onMore(event.currentTarget)}>
          <I.Smile size={16} />
        </button>
      )}
    </div>
  );
}
