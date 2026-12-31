// Whose admin pages a row opens, for a reader of several workspaces: what one
// may in a workspace is by their role there, so a row is offered for those they
// may open it of, and opens there.
import { useContext, useLayoutEffect, useSyncExternalStore } from "react";

import { channelPlacedNow, useChannelPlaced } from "./channelNames";
import type { Place } from "./sidebar";
import { PeopleContext } from "./usePeople";
import { HOME, type Where } from "./workspaceRules";

/** The workspaces a row opens its page of, none for a row that isn't offered: the one the sidebar keeps to (kept), or
 * nothing where the reader may not there; else their own; else the others they may, picked from where there are several. */
export function pageOf(places: Place[], may: (place: Place) => boolean | undefined, kept = ""): Place[] {
  const those = places.filter(may);
  if (kept) return those.filter((one) => one.id === kept);
  const own = those.filter((one) => one.home);
  return own.length > 0 ? own : those;
}

/** The reader's workspaces, and the one the sidebar keeps to (usePlaceView.ts), for what is drawn far from them. */
let known: { places: Place[]; kept: string } = { places: [], kept: "" };
const drawn = new Set<() => void>();
const hear = (look: () => void) => (drawn.add(look), () => void drawn.delete(look));
export function useKeepsPlaces(places: Place[], kept: string) {
  useLayoutEffect(() => ((known = { places, kept }), drawn.forEach((look) => look())), [places, kept]);
}

/** Whether an admin page asked for by no workspace's name is one the reader (me) looks after: the row is offered. */
export function useLooksAfterHere(me: string): boolean {
  const own = Boolean(useContext(PeopleContext).users[me]?.is_admin);
  const { places, kept } = useSyncExternalStore(hear, () => known);
  return places.length > 1 ? pageOf(places, looksAfter, kept).length > 0 : own;
}

/** One of the reader's workspaces, where their list isn't at hand; none for a reader of one. */
export function usePlace(id: string | undefined): Place | undefined {
  const { places } = useSyncExternalStore(hear, () => known);
  return id ? places.find((one) => one.id === id) : undefined;
}

/** Whether the reader (me) is an administrator where a channel is: of one of the workspaces it is in, as the server has
 * it; of their own for a direct message, and for a channel the reading didn't bring. */
export function useAdministers(me: string, channel: string): boolean {
  const own = Boolean(useContext(PeopleContext).users[me]?.is_admin);
  const { places } = useSyncExternalStore(hear, () => known), placed = useChannelPlaced(channel);
  if (places.length < 2 || !placed) return own;
  const where = placed.split(",");
  return places.some((one) => one.admin && (placed === "*" || where.includes(one.id)));
}

/** The workspace the sidebar keeps to, "" for none. */
export const useKeptPlace = (): string => useSyncExternalStore(hear, () => known.kept);

// Of the reader's workspaces a channel is in, the one whose account types say what they may there: the one they look
// after the most of, as the server has it (messenger/administered.go); their own for a direct message, and for a
// channel the reading didn't bring.
function actsAt(places: Place[], placed: string | undefined): Where {
  const where = (placed ?? "").split(",");
  const there = places.length < 2 || !placed ? [] : places.filter((one) => placed === "*" || where.includes(one.id));
  return (there.find(owns) ?? there.find(looksAfter) ?? there[0])?.id ?? HOME;
}
export function useActsIn(channel: string): Where {
  const { places } = useSyncExternalStore(hear, () => known);
  return actsAt(places, useChannelPlaced(channel));
}
/** The same where it is asked as something is pressed. */
export const actsInNow = (channel: string): Where => actsAt(known.places, channelPlacedNow(channel));

export const looksAfter = (place: Place) => place.admin;
export const owns = (place: Place) => place.owner;
export const seesAnalytics = (place: Place) => place.analytics;
export const customizes = (place: Place) => place.customizes;
