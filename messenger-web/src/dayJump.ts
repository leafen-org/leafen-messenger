// Another day of a conversation (its days' menu, ⇧Page Up and ⇧Page Down):
// which of its messages that day begins with, as the server has them, read
// here so far or not, and its list brought there, the keys on that message.
import { callMethod, list } from "./api";
import { dayHere, focusMessage } from "./focusPlaces";
import { broadcast } from "./liveBus";
import { MESSAGE_ROWS } from "./messageRows";
import type { RawMessage } from "./raw";

/** The newest messages; the very beginning; the first day something was said on from a time on; or the last one before it.
 * Times are in seconds, or a message's own. */
export type Day = "newest" | "beginning" | { from: number } | { before: number | string };

/** When the day of a time begins, or another so many days on. */
export const dayOf = (at: number, on = 0) => {
  const day = new Date(at * 1000);
  return new Date(day.getFullYear(), day.getMonth(), day.getDate() + on).getTime() / 1000;
};

// The message a day begins with; none where nothing was said from it on.
async function firstOn(channel: string, day: Exclude<Day, "newest">): Promise<string | undefined> {
  const one = async (range: { oldest: string } | { latest: string }) => {
    const [message] = list<RawMessage>(await callMethod("conversations.history", { channel, ...range, limit: "1" }), "messages") ?? [];
    return message?.ts;
  };
  const stamp = (at: number | string) => (typeof at === "string" ? at : `${Math.floor(at)}.000000`);
  if (day === "beginning") return one({ oldest: "0.000001" });
  if ("from" in day) return one({ oldest: stamp(day.from) });
  const last = await one({ latest: stamp(day.before) });
  return one({ oldest: last ? stamp(dayOf(Number(last))) : stamp(Math.floor(Number(day.before))) });
}

/** Whether a conversation is the one in the middle of the screen, or in the split view. */
export const standsIn = (part: "main" | ".m-split-conversation", channel: string) => document.querySelector(`${part}[data-conversation="${CSS.escape(channel)}"]`) !== null;

/** Brings a conversation's list to a day: scrolled there where that day's beginning is in it, else the messages about it read
 * in place of what is shown (go; day: to stand under the day's name). within: the part of the screen the list is in; stays:
 * whether the conversation is still what is shown there. */
export async function toDay(channel: string, day: Day, o: { within: string; stays: () => boolean; newest: () => unknown; go: (ts: string, day: boolean) => void }) {
  const first = day === "newest" ? undefined : await firstOn(channel, day), under = day !== "beginning";
  if (!o.stays()) return;
  if (!first) return void o.newest();
  if (dayHere(o.within, first, under)) return;
  o.go(first, under);
  focusMessage(first, o.within);
}

/** ⇧Page Up and ⇧Page Down: the day before in the conversation, or the one after, the keys on the first line of it — asked
 * for as from the days' menu where its beginning is not read yet —, or, past the first and the last, on the first in sight. */
export function stepDay(by: number): boolean {
  const list = document.querySelector<HTMLElement>(".m-view .m-messages");
  if (!list) return false;
  const channel = list.closest<HTMLElement>(".m-view")?.dataset.conversation, edge = list.getBoundingClientRect().top;
  const left = (side: "above" | "below") => Boolean(channel) && list.querySelector(`.m-older[data-more="${side}"]`) !== null;
  const ask = (day: Day) => (broadcast({ type: "open_day", channel, day }), true);
  const go = (row?: HTMLElement) => (row?.focus({ preventScroll: true }), true);
  const days = [...list.querySelectorAll<HTMLElement>(".m-day-rows[data-day]")], topOf = (row: HTMLElement) => row.getBoundingClientRect().top - edge;
  const next = by < 0 ? days.filter((day) => topOf(day) < -4).at(-1) : days.find((day) => topOf(day) > 12);
  const first = days[0]?.querySelector<HTMLElement>(MESSAGE_ROWS)?.dataset;
  if (next && !(next === days[0] && left("above"))) {
    next.scrollIntoView({ block: "start" });
    return go(next.querySelector<HTMLElement>(MESSAGE_ROWS) ?? undefined);
  }
  if (next) return ask({ from: Number(next.dataset.day) });
  // Nothing of it here yet, it comes.
  if (left(by < 0 ? "above" : "below")) return !first || ask(by < 0 ? { before: first.holds?.split(" ")[0] ?? first.ts! } : { from: dayOf(Number(days.at(-1)!.dataset.day), 1) });
  list.scrollTop = by < 0 ? 0 : list.scrollHeight;
  const rows = [...list.querySelectorAll<HTMLElement>(MESSAGE_ROWS)];
  return go(rows.find((row) => topOf(row) >= 0) ?? rows.at(-1));
}
