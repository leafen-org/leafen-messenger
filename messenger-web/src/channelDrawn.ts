// A conversation's name, topic or description, its star and whether it is on
// the reader's list, as they change it: drawn at once wherever it shows — the
// sidebar, the open one's header, its details — and the server told after.
// Refused, what it had is drawn again and why is said.
import type { Dispatch, SetStateAction } from "react";

import { act, sayWhy } from "./act";
import { callMethod } from "./api";
import type { Conversation } from "./Frame";
import { askLeave, goOut, type WayOut } from "./LeaveAsk";
import { broadcast, useLive } from "./liveBus";
import type { RawChannel } from "./raw";

/** What can be changed of a conversation in a small dialog of its own. */
export type About = "name" | "topic" | "purpose";

/** Draws a change of a conversation's, before the server has it or as it was again. */
export function drawAbout(id: string, what: About, value: string) {
  broadcast({ type: "conversation_drawn", id, what, value });
}

// What is on or off of it.
type Flag = "is_starred" | "is_open" | "is_member" | "is_archived";
const isFlag = (what: unknown): what is Flag => what === "is_starred" || what === "is_open" || what === "is_member" || what === "is_archived";
const drawFlag = (id: string, what: Flag, on: boolean) => broadcast({ type: "conversation_drawn", id, what, value: on });

/** Draws a conversation starred or not, before the server has it. */
export function drawStarred(id: string, on: boolean) {
  drawFlag(id, "is_starred", on);
}

/** Stars a conversation or takes its star off; whether it is so now. The
 * sidebar moves it in or out of Starred at once and says so (star_drawn) —
 * quiet, an undo's, says nothing — and back as it was when refused
 * (star_refused). */
export async function starConversation(id: string, add: boolean, quiet = false): Promise<boolean> {
  drawFlag(id, "is_starred", add);
  broadcast({ type: "star_drawn", id, add, quiet });
  const answer = await callMethod(add ? "stars.add" : "stars.remove", { channel: id });
  if (answer.ok || answer.error === (add ? "already_starred" : "not_starred")) return true;
  drawFlag(id, "is_starred", !add);
  broadcast({ type: "star_refused", id, add });
  broadcast({ type: "refused", why: answer.error, detail: "" });
  return false;
}

/** A conversation being opened: a code channel the reader had taken off their list is on it again. */
export function openedAgain(channel: RawChannel | undefined): RawChannel | undefined {
  if (!channel || channel.is_open !== false || channel.record_channel?.record_type !== "agent_channel") return channel;
  drawFlag(channel.id, "is_open", true);
  void act("conversations.open", { channel: channel.id }, () => drawFlag(channel.id, "is_open", false));
  return channel;
}

/** Takes a direct message or a code channel off the reader's list; whether it went. */
export function closeConversation(id: string): Promise<boolean> {
  drawFlag(id, "is_open", false);
  return act("conversations.close", { channel: id }, () => drawFlag(id, "is_open", true));
}

/** Leaves a channel — or archives it, as its last member does —, off the
 * reader's list at once; how they went, "" when they didn't. A private one is
 * asked about first (LeaveAsk.tsx), unless the way out of it was already. */
export async function leaveConversation(id: string, asked?: WayOut): Promise<WayOut | ""> {
  const way = asked ?? (await askLeave(id));
  if (!way) return "";
  const archives = way === "conversations.archive";
  drawFlag(id, archives ? "is_archived" : "is_member", archives);
  const { went, why } = await goOut(id, way);
  if (went === way) return went;
  // Still in it: refused, or archived after all.
  drawFlag(id, archives ? "is_archived" : "is_member", !archives);
  if (went) drawFlag(id, "is_archived", true);
  if (why) sayWhy(why);
  return went;
}

/** How a conversation went off the reader's list. */
export type WayOff = WayOut | "conversations.close";

// What takes each of them back, and what it draws of the conversation.
const BACK = {
  "conversations.leave": { method: "conversations.join", flag: "is_member", on: true },
  "conversations.archive": { method: "conversations.unarchive", flag: "is_archived", on: false },
  "conversations.close": { method: "conversations.open", flag: "is_open", on: true },
} as const;

/** Takes that back, on the reader's list again at once; whether it went. */
export function bringBack(id: string, way: WayOff): Promise<boolean> {
  const { method, flag, on } = BACK[way];
  drawFlag(id, flag, on);
  return act(method, { channel: id }, () => drawFlag(id, flag, !on));
}

/** A conversation as it is with that change. */
export function withAbout<Of extends RawChannel>(channel: Of, what: About, value: string): Of {
  if (what === "name") return { ...channel, name: value };
  return { ...channel, [what]: { creator: "", last_set: 0, ...channel[what], value } };
}

/** Draws such changes on the sidebar's conversations and the open one. */
export function useAboutDrawn(patch: (id: string, how: (channel: RawChannel) => RawChannel) => void, setCurrent: Dispatch<SetStateAction<Conversation | null>>) {
  useLive((event) => {
    if (event.type !== "conversation_drawn") return;
    const id = String(event.id);
    const flag = event.what;
    if (isFlag(flag)) return patch(id, (old) => ({ ...old, [flag]: event.value === true }));
    const what = event.what as About;
    const value = String(event.value);
    patch(id, (old) => withAbout(old, what, value));
    if (what === "purpose") return;
    setCurrent((now) => {
      if (now?.id !== id) return now;
      if (now.kind === "channel") return { ...now, [what]: value };
      return now.kind === "group" && what === "name" ? { ...now, name: value } : now;
    });
  });
}
