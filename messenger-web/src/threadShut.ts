// Whether a conversation is archived, and whether a thread only stays to be
// read, wherever it is shown — beside its conversation (ThreadPane.tsx) or among
// the reader's threads (ThreadsPage.tsx) —, and why.
import { useContext } from "react";

import { useChannelRules } from "./channelRules";
import type { Conversation } from "./Frame";
import { PeopleContext } from "./usePeople";
import type { Word } from "./words";

/** Whether a conversation is archived: a channel, or direct messages with people of an organization disconnected since. */
export function useArchived(place: Conversation): boolean {
  const { stays } = useChannelRules(place.kind === "channel" ? "" : place.id);
  return place.kind === "channel" ? Boolean(place.archived) : stays === "archived";
}

/** Whether a conversation is with one who has left the reader — their account switched off, no workspace both are in any
 * more, or an app taken out —: what was said is read, nothing is written. */
export function useLeft(place: Conversation): boolean {
  const { stays } = useChannelRules(place.kind === "dm" ? place.id : "");
  const { users } = useContext(PeopleContext);
  return place.kind === "dm" && (stays === "left" || Boolean(users[place.person.id]?.deleted));
}

/** What stands in the reply box's place where nothing may be written: its people parted by a barrier, its channel
 * archived or without replies, whoever it is with gone, or the app it is with taken out; "" where one may reply. */
export function useThreadShut(place: Conversation, channel = place.id): Word | "" {
  const rules = useChannelRules(channel);
  const left = useLeft(place);
  if (rules.stays === "parted") return "partedBar";
  if (rules.stays === "archived") return place.kind === "channel" ? "archivedThreadBar" : rules.mayReopen ? "reopenThreadBar" : "endedBar";
  if (left) return place.kind === "dm" && place.person.bot ? "appTakesNoMessages" : "deactivatedBar";
  return rules.mayThread ? "" : "postBarNoThreads";
}
