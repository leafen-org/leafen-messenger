// The one rule for the files of a draft that is written on two devices, or in two tabs, at once — whether it is heard of as
// it happens (useAttachments.tsx) or found as the draft is saved or read (deviceDrafts.ts), as for its words
// (joinedWords.ts): what either puts in is in both, and what either takes out is out of both.
import { ByPlace, onePlace } from "./renumbered";
import type { WaitingFile } from "./waitingFiles";

// The files each place's draft was ever heard to have: one here still, and not there any more, was taken out there.
const hadThere = new ByPlace<Set<string>>();
// The files taken out here, till the draft there is without them: the answer of what put one in may come after.
const outHere = new ByPlace<Set<string>>();
/** The draft at a place has these files, or had them (late: it is another since). */
export const heardThere = (place: string, files: WaitingFile[], late = false) => {
  const had = hadThere.get(place) ?? new Set(), out = outHere.get(place);
  if (!late) for (const id of out ?? []) if (had.has(id) && !files.some((one) => one.id === id)) out!.delete(id);
  for (const { id } of files) had.add(id);
  if (had.size > 0) hadThere.set(place, had);
};
/** A file is taken out of the draft at a place here. */
export const tookOut = (place: string, id: string) => void outHere.set(place, (outHere.get(place) ?? new Set()).add(id));
/** Those taken out here that the draft there may have still. */
export const outOf = (place: string): string[] => [...(outHere.get(place) ?? [])];
/** Files put in again here, whatever the draft there had: at a place, or wherever they were. */
export const putInAgain = (files: { id?: string }[], place?: string) => {
  for (const [at, known] of [...hadThere, ...outHere]) if (place === undefined || at === onePlace(place)) for (const { id } of files) if (id) known.delete(id);
};

const detailsOf = ({ name, title, alt_txt }: WaitingFile) => `${title || name}\n${alt_txt ?? ""}`;

/** The files here (mine) and those of the draft at a place as it is now (theirs), which both go on from what these did
 * (base): those there, but the ones taken out here, and those put in here that were never there. What one says of itself is
 * as it was changed last, here or there: here where the draft there was never heard to have it. */
export function together(place: string, base: WaitingFile[], mine: WaitingFile[], theirs: WaitingFile[]): WaitingFile[] {
  const byID = (files: WaitingFile[]) => new Map(files.map((one) => [one.id, one]));
  const was = byID(base), here = byID(mine), there = byID(theirs), had = hadThere.get(place), out = outHere.get(place);
  return [
    ...theirs.flatMap((one) => {
      const own = here.get(one.id), known = was.get(one.id);
      if (!own) return known || out?.has(one.id) ? [] : [one];
      return known && detailsOf(own) === detailsOf(known) ? [one] : [{ ...one, title: own.title, alt_txt: own.alt_txt }];
    }),
    ...mine.filter((one) => !there.has(one.id) && !was.has(one.id) && !had?.has(one.id)),
  ];
}

/** Whether two have the same files, each saying the same, in one order. */
export const sameFiles = (one: WaitingFile[], other: WaitingFile[]): boolean =>
  one.length === other.length && one.every((file, at) => file.id === other[at]!.id && detailsOf(file) === detailsOf(other[at]!));
