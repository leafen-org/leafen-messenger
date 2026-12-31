// The files going up from the boxes, by the place each was put in: how much of
// each is up, and whether the last of a place's got there, for the pill over
// the conversation (UploadPill.tsx). Told many times a second, it is kept
// apart from what the boxes hold (useAttachments.tsx), drawn anew only as that
// changes.
import { useSyncExternalStore } from "react";

import { ByPlace } from "./renumbered";

/** One going up: its name, how large it is, and how much of it is up. */
export type GoingUp = { key: string; name: string; size: number; sent: number };
/** What goes up from a place, and, with nothing going, whether the last that did is up. */
type Place = { files: GoingUp[]; up: boolean };

const going = new ByPlace<Place>();
const NONE: Place = { files: [], up: false };
const listeners = new Set<() => void>();

function change(place: string, how: (now: GoingUp[]) => GoingUp[], up = false) {
  going.set(place, { files: how((going.get(place) ?? NONE).files), up });
  for (const heard of listeners) heard();
}

/** One begins, or goes from its beginning again. */
export const goesUp = (place: string, one: Omit<GoingUp, "sent">) =>
  change(place, (now) => (now.some((other) => other.key === one.key) ? now.map((other) => (other.key === one.key ? { ...other, sent: 0 } : other)) : [...now, { ...one, sent: 0 }]));

export const isUpTo = (place: string, key: string, sent: number) => change(place, (now) => now.map((one) => (one.key === key ? { ...one, sent } : one)));

/** One is up, or goes up no more. */
export function goesNoMore(place: string, key: string, up: boolean) {
  if (going.get(place)?.files.some((one) => one.key === key)) change(place, (now) => now.filter((one) => one.key !== key), up);
}

const subscribe = (heard: () => void) => {
  listeners.add(heard);
  return () => void listeners.delete(heard);
};

export const useGoingUp = (place: string): Place => useSyncExternalStore(subscribe, () => going.get(place) ?? NONE);
