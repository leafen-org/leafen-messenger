// What the reader may do with a message, by the workspace's rules (admin ›
// permissions) and the account types, known here once for its menu, its keys
// and the box under it (↑, ⌘Z): what one may not isn't offered. The server
// refuses the rest whatever a screen asks (threads.go).
import { useContext, useEffect, useState } from "react";

import { useAccountMay } from "./accountMay";
import { useActsIn, useAdministers } from "./adminPlaces";
import { isDirect, useChannelPlaced, useJoined } from "./channelNames";
import { useStays } from "./channelRules";
import { useGuest } from "./guest";
import { KitPlaceContext } from "./kit/screen";
import type { MessageActions, ShownMessage } from "./Message";
import { isOutsider } from "./outsiders";
import { useManagesWorkflow } from "./workflow/managed";
import { EVERY, useRules } from "./workspaceRules";

type Said = Pick<ShownMessage, "ts" | "user" | "bot" | "subtype" | "thread">;

// Whether its words are the reader's to change: theirs, and neither a bot's nor said as an act (/me), which stays as
// it was said.
const ownWords = (message: Said, me: string) => message.user === me && !message.bot && message.subtype !== "me_message";

/** Whether the reader deletes what they said themselves in a conversation: a guest nothing, an administrator always, a member while the
 * workspace lets them. */
export function useDeletesOwn(me: string, channel: string): boolean {
  const admin = useAdministers(me, channel);
  const { ownDeletes } = useRules(useChannelPlaced(channel) || EVERY);
  return !useGuest() && (admin || ownDeletes);
}

// How long a timer may wait, in milliseconds.
const LONGEST = 2 ** 31 - 1;

// Whether what was said at ts may still be changed, for as many minutes as it may (-1 for good): told again as they
// are over, a menu open then too.
function useStillOpen(ts: string, minutes: number): boolean {
  const left = Number(ts) * 1000 + minutes * 60_000 - Date.now();
  const [, look] = useState(0);
  const waits = minutes > 0 && left > 0 && left < LONGEST;
  useEffect(() => {
    if (!waits) return;
    const timer = window.setTimeout(() => look((turn) => turn + 1), left + 1);
    return () => window.clearTimeout(timer);
  }, [waits, ts, minutes]);
  return minutes < 0 || (minutes > 0 && left > 0);
}

/** Where a message stands, and what the reader may do there. */
export type Rights = { channel: string; edit: boolean; remove: boolean; toChannel: boolean };

/** Whether the reader may change a message's words and delete it: their own, and any in a channel they are in as its
 * administrator — an app's bot's among them, by the account types, but not one of another organization's people's,
 * which is that one's to take away. What a workflow posted its managers change and delete too, for as long as it is
 * there, where the workspace leaves it to them. And whether a reply is theirs to send to its channel too, or take out
 * of it. */
export function useRights(message: Said, actions?: Pick<MessageActions, "me" | "channelOf" | "onBroadcast">): Rights {
  const me = actions?.me ?? "";
  // Where it stands, beside another conversation or among threads too.
  const here = useContext(KitPlaceContext)?.channel ?? "";
  const channel = actions?.channelOf?.(message.ts) || here;
  const stays = useStays(channel), joined = useJoined(channel);
  const admin = useAdministers(me, channel);
  const deletesOwn = useDeletesOwn(me, channel);
  const words = ownWords(message, me) && !stays;
  const { editMinutes, workflowEdits, workflowDeletes } = useRules(useChannelPlaced(channel) || EVERY);
  const edit = useStillOpen(message.ts, words ? editMinutes : 0);
  const inChannel = Boolean(channel) && !isDirect(channel);
  const guest = useGuest(), may = useAccountMay(useActsIn(channel));
  const manages = useManagesWorkflow(message.subtype === "bot_message" ? message.bot ?? "" : "") && !guest;
  const theirs = admin && joined && inChannel && !isOutsider(message.user);
  const remove = message.bot ? may("delete_app_messages") && (theirs || (manages && workflowDeletes === "managers")) : message.user === me ? deletesOwn : theirs;
  const reply = Boolean(message.thread) && message.thread !== message.ts;
  return { channel, edit: edit || (manages && workflowEdits === "managers" && !stays), remove: remove && stays !== "archived", toChannel: words && reply && inChannel && Boolean(actions?.onBroadcast) };
}
