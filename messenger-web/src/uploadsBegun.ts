// The files begun to be put up from this page's boxes, by name, kept on this
// device until each is up or taken out of its box. Their bytes are the
// page's alone: closed meanwhile, it leaves the name, and the box says which
// file isn't up as it opens again, to be chosen anew — never as if it had
// not been there. Kept as the words in the boxes are (shared-web/writtenHere.ts).
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { randomUUID } from "@leafen/shared-web/browserCrypto";
import { changeWritten, readWritten } from "@leafen/shared-web/writtenHere";

import { pageReader } from "./api";
import { isThere, PAGE } from "./pageThere";
import { placeNow } from "./renumbered";
import type { WaitingFile } from "./waitingFiles";

/** One begun: the box it is in, by its place, its name, the page that puts it up, and whether it can be chosen anew — a
 * clip recorded here can't. A message that waits for some (said) is kept beside them, with those of its files that are up. */
type Begun = { place: string; name: string; page: string; anew: boolean; said?: Said };
type Said = { text: string; blocks: string; files: WaitingFile[] };

const NAME = "leafen-messenger-begun-uploads";
const whose = () => (loadSession() ? pageReader() : "");

/** Keeps the name of a file begun in a place's box; the ID it goes by until it ends. */
export function uploadBegun(place: string, name: string, anew: boolean): string {
  const id = randomUUID(), by = whose();
  if (by) void changeWritten<Begun>(NAME, by, (all) => void (all[id] = { place: placeNow(place), name, page: PAGE, anew }));
  return id;
}

/** A message sent from a box while its files go up, kept as they do (id: as it was kept before). */
export function messageKept(id: string | undefined, place: string, said: Said): string {
  const kept = id ?? randomUUID(), by = whose();
  if (by) void changeWritten<Begun>(NAME, by, (all) => void (all[kept] = { place: placeNow(place), name: "", page: PAGE, anew: false, said }));
  return kept;
}

/** One is up, or is no longer its box's. */
export function uploadEnded(id: string | undefined): void {
  const by = whose();
  if (id && by) void changeWritten<Begun>(NAME, by, (all) => void delete all[id]);
}

/** A conversation goes by another ID (renumbered.ts): what is begun in its boxes is there by that one. */
export function settleBegun(): void {
  const by = whose();
  if (by) void changeWritten<Begun>(NAME, by, (all) => Object.values(all).forEach((one) => void (one.place = placeNow(one.place))));
}

type Left = { names: { id: string; name: string; anew: boolean }[]; said: Said[] };

/** Those a page that is gone left unfinished in a place's box, and the messages that waited for them: this page's from
 * now on, so one tab alone says them — none where the box is there no more (still) as they are found. */
export async function uploadsLeft(place: string, still: () => boolean): Promise<Left> {
  const by = whose(), left: Left = { names: [], said: [] };
  if (!by) return left;
  const others = Object.values(await readWritten<Begun>(NAME, by)).filter((one) => one.place === placeNow(place) && one.page !== PAGE);
  const gone = new Set<string>();
  await Promise.all([...new Set(others.map((one) => one.page))].map(async (page) => void ((await isThere(page)) || gone.add(page))));
  if (gone.size === 0) return left;
  await changeWritten<Begun>(NAME, by, (all) => {
    if (!still()) return;
    for (const [id, one] of Object.entries(all)) {
      if (one.place !== placeNow(place) || !gone.has(one.page)) continue;
      if (one.said) {
        left.said.push(one.said);
        delete all[id];
        continue;
      }
      all[id] = { ...one, page: PAGE };
      left.names.push({ id, name: one.name, anew: one.anew });
    }
  });
  return left;
}
