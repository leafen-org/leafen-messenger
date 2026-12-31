// What is written in a box whose words are no draft on the server — a message
// or a comment being changed, a comment on a canvas, a list or something an
// app shows —, kept on this device as it is typed, by where it stands ("channel|…"
// for one of a conversation, the ID it goes by now, renumbered.ts): its
// conversation left for another, the page loaded again or closed, it is in its
// box as that is there again, till it is saved, sent, taken out or let go of.
// Kept under the account signed in (shared-web/writtenHere.ts), as the words of
// the other boxes are (deviceDrafts.ts): no one else signed in here reads
// them, a sign-out asks before they go, and they go with it. Those nobody came
// back to for a month go too.
import { useEffect, useRef, useSyncExternalStore } from "react";
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { changeWritten, changeWrittenEntries, readWritten, readWrittenAnswered } from "@leafen/shared-web/writtenHere";

import { pageReader } from "./api";
import { ByPlace, onePlace, placeNow, settle } from "./renumbered";
import type { WaitingFile } from "./waitingFiles";

/** Words left in a box, as rich text blocks beside them, and the files in it; also: a reply's, to go to its channel too. */
export type Left = { text: string; blocks: string; files?: WaitingFile[]; also?: boolean };
type Kept = Left & { at: number };

const NAME = "leafen-messenger-words-left";
const MONTH_MS = 30 * 86_400_000;
const whose = () => (loadSession() ? pageReader() : "");

// The reader's, once they are read; and the places written at here before that, whose words are this page's by then.
let reader = "", known = false;
let left = new ByPlace<Kept>();
const wrote = new Set<string>();
const heard = new Set<() => void>();
const tell = () => [...heard].forEach((hears) => hears());

/** Whose words these are, theirs read from this device once a page. */
function here(): string {
  const id = whose();
  if (id === reader && (known || !id)) return id;
  if (id !== reader) {
    (reader = id, known = false, left = new ByPlace());
    wrote.clear();
    if (id) void readWritten<Kept>(NAME, id).then((there) => {
      if (reader !== id) return;
      const old = Object.keys(there).filter((place) => !(Date.now() - there[place]!.at < MONTH_MS));
      for (const [place, one] of Object.entries(there)) if (!wrote.has(onePlace(place)) && !old.includes(place)) left.set(place, one);
      known = true;
      tell();
      if (old.length > 0) void changeWrittenEntries(NAME, id, old, (entries) => old.forEach((place) => delete entries[place]));
    });
  }
  return id;
}

/** Keeps what a box holds, or nothing any more. */
export function leave(place: string, what: Left | null): void {
  const id = here();
  const words = what && (what.text.trim() || what.files?.length) ? { ...what, at: Date.now() } : null;
  if (!id || (!words && known && !left.has(place))) return;
  wrote.add(onePlace(place));
  if (words) left.set(place, words);
  else left.delete(place);
  const at = placeNow(place);
  void changeWrittenEntries<Kept>(NAME, id, [at], (entries) => {
    if (words) entries[at] = words;
    else delete entries[at];
  });
}

/** A conversation goes by another ID: what was left in its boxes is kept by that one. */
export const settleLeft = () => void (here() && changeWritten<Kept>(NAME, here(), settle));

const hear = (hears: () => void) => {
  heard.add(hears);
  return () => void heard.delete(hears);
};

/** What was left in a box that stands there, and whether it is known yet. */
export function useLeft(place: string): { left?: Left; known: boolean } {
  const isKnown = useSyncExternalStore(hear, () => (here(), known || !reader));
  return { left: left.get(place), known: isKnown };
}

// The places something is being changed at in this window, each by one box: the same message beside, in its thread or
// found by a search, stays as it is.
const changing = new Set<string>();

/**
 * A change begun where something stands (place, "" for none of these): what was left of one is given to `back` as that
 * is there again, where it may be changed (may) and no other box here has it. begin says it is begun by hand, and what
 * was left of it; keep hears what its box holds; end, that it is over, or, given what the server didn't take, that it isn't.
 */
export function useChangeLeft(place: string, may: boolean, back: (what: Left) => void) {
  const mine = useRef(""), latest = useRef(back);
  latest.current = back;
  const letGo = () => {
    changing.delete(onePlace(mine.current));
    mine.current = "";
  };
  const take = () => {
    changing.add(onePlace(place));
    mine.current = place;
  };
  useEffect(() => {
    if (!place || !may) return;
    let alive = true;
    const look = () => {
      const id = here();
      if (!left.has(place) || changing.has(onePlace(place))) return;
      // Another tab may have saved it since, or let go of it.
      void readWrittenAnswered<Kept>(NAME, id, null).then((there) => {
        if (!alive || changing.has(onePlace(place))) return;
        if (there) settle(there);
        const was = there ? there[placeNow(place)] : left.get(place);
        if (!was) return void left.delete(place);
        take();
        latest.current(was);
      });
    };
    look();
    const off = known ? undefined : hear(look);
    return () => {
      alive = false;
      off?.();
    };
  }, [place, may]);
  useEffect(() => letGo, []);
  return {
    begin: (): Left | undefined => {
      here();
      if (!place) return undefined;
      take();
      return left.get(place);
    },
    keep: (what: Left | null) => void (mine.current && leave(mine.current, what)),
    end: (refused?: Left) => {
      if (place) leave(place, refused ?? null);
      if (!refused) letGo();
    },
  };
}
