// The order a forward's places are offered in: those the reader opened last,
// the conversation it is forwarded from not counted among them, then the rest
// by their newest message; and of those a few letters find, the one named just
// them first, then the ones whose name begins with them, a person or a channel
// before a group of people.
import { nameForm, nameHolds, soNamedFirst } from "@leafen/shared-web/soNamed";

import type { ForwardTarget } from "./Forward";
import { sought } from "./nameMatch";
import { allNames, calledBy } from "./peopleNames";
import { readRecent } from "./QuickSearch";

export type Offer = ForwardTarget & { conversation?: string; latest?: number };

/** Every place, in the order it is offered. */
export const forwardOrder = (all: Offer[], from?: string): Offer[] => openedLast(all, (one) => one.conversation, from);

/** Conversations (idOf says which each is), those the reader opened last first — but the one they are in (from) — then by their newest message. */
export function openedLast<T extends { latest?: number }>(all: T[], idOf: (one: T) => string | undefined, from?: string): T[] {
  const opened = readRecent().flatMap((one) => (one.kind === "conversation" && one.id !== from ? [one.id] : []));
  const at = (one: T) => {
    const found = opened.indexOf(idOf(one) ?? "");
    return found < 0 ? opened.length : found;
  };
  return all.map((one, index) => ({ one, index })).sort((a, b) => at(a.one) - at(b.one) || (b.one.latest ?? 0) - (a.one.latest ?? 0) || a.index - b.index).map(({ one }) => one);
}

/** Those what is typed finds (sought), the likeliest first: a person by any name of theirs. */
export function forwardFound(all: Offer[], nameOf: (one: Offer) => string, typed: string): Offer[] {
  const { wanted, sign, written } = sought(typed);
  const asked = sign ? all.filter((one) => (one.kind === "dm") === (sign === "@")) : all;
  if (!wanted) return asked;
  const rank = (one: Offer) => (nameForm(nameOf(one)).startsWith(wanted) ? 0 : 2) + (one.kind === "group" ? 1 : 0);
  const found = asked.filter((one) => nameHolds(nameOf(one), wanted) || (one.kind === "dm" && calledBy(one.person, wanted))).sort((a, b) => rank(a) - rank(b));
  return soNamedFirst(found, written, (one) => (one.kind === "dm" ? [nameOf(one), ...allNames(one.person)] : nameOf(one)));
}
