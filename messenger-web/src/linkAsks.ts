// The questions of the links the reader put in conversations that someone
// there can't open (LinkAccessAsk.tsx), each kept with its conversation, and
// the message it asks of: seen there alone, whichever conversation is open now,
// and answered for that one's people, never another's. Kept in this page's
// memory, as words for the reader alone go once it is loaded anew.
import { useSyncExternalStore } from "react";

import { callMethod } from "./api";
import { signedInID } from "./kept";
import type { LiveEvent } from "./live";
import { listen } from "./liveBus";
import { isSent } from "./quietLines";
import { cardOf, linksIn } from "./serviceLinks";

export type LinkAsk = {
  key: string;
  // Where it was put: the conversation, and the message (its ts).
  channel: string;
  ts: string;
  link: string;
  title: string;
  kind: string;
  roles: string[];
  // Who there can't open it, and which of them it would be shared with as guests: their user IDs.
  cant: string[];
  guests: string[];
  at: Date;
  state: "asked" | "giving" | "done";
  said?: string;
};

const ROLES = ["reader", "commenter", "writer"];
// The most kept of one conversation.
const MOST = 20;

const NONE: LinkAsk[] = [];
const kept = new Map<string, LinkAsk[]>();
const watching = new Set<() => void>();

function put(channel: string, asks: LinkAsk[]) {
  kept.set(channel, asks);
  for (const look of watching) look();
}

/** A conversation's questions, as they stand now. */
export function useLinkAsksIn(channel: string): LinkAsk[] {
  return useSyncExternalStore(hear, () => kept.get(channel) ?? NONE);
}
function hear(look: () => void) {
  watching.add(look);
  return () => void watching.delete(look);
}

export function changeLinkAsk(ask: LinkAsk, to: Partial<LinkAsk>) {
  put(ask.channel, (kept.get(ask.channel) ?? []).map((one) => (one.key === ask.key ? { ...one, ...to } : one)));
}

// A message of the reader's, new: who can't open each of its links they may
// share — Drive's app asks nothing of a file its sharer can't.
async function look(channel: string, ts: string, link: string) {
  if (!(await cardOf(link))?.can_share) return;
  const answer = await callMethod("links.reach", { channel, link });
  // quiet: an ask it can do without.
  if (!answer.ok) return;
  const { cant, guests, card } = answer;
  if (cant.length === 0 || !card.can_share) return;
  const roles = ROLES.slice(0, Math.max(1, ROLES.indexOf(card.role ?? "reader") + 1));
  const key = `${ts} ${link}`, before = kept.get(channel) ?? [];
  if (before.some((one) => one.key === key)) return;
  put(channel, [...before, { key, channel, ts, link, title: card.title || link, kind: card.kind ?? "", roles, cant, guests, at: new Date(), state: "asked" as const }].slice(-MOST));
}

listen((event: LiveEvent) => {
  if (event.type !== "message" || !event.user || event.user !== signedInID() || typeof event.channel !== "string" || typeof event.ts !== "string") return;
  if (!isSent(event.subtype) || event.is_ephemeral) return;
  for (const link of linksIn(String(event.text ?? ""), event.blocks)) void look(event.channel, event.ts, link);
});
