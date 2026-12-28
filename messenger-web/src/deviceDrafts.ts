// What is written in the messenger's boxes, kept on this device too until the
// server has it: words written while the server couldn't be reached — the
// network down, or something in the way answering in its place — are in their
// box when the messenger opens again, and go to the server as the draft they
// are; a draft deleted meanwhile is deleted there too. Kept under the account
// signed in (shared-web/writtenHere.ts), so another signed in here never reads
// them, and gone with a sign-out by hand wherever it is done
// (shared-web/keptByServices.ts).
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { changeWritten, readWritten, type Written } from "@leafen/shared-web/writtenHere";

import { callMethod, pageReader, type Answered } from "./api";
import type { DraftAnswer, DraftObject } from "./draftsWire.generated";
import { beside, both, canonical, joinWords } from "./joinedWords";
import { richBlocks, toText, type RichElement } from "./richtext";
import type { SentFile } from "./unansweredSends";
import { isThere, PAGE } from "./uploadsBegun";
import { keptArgs, waitingIn, type WaitingFile } from "./waitingFiles";

/** Words at a place (its conversation and thread) the server may not have:
 * when they were written here; the draft there as this device knew it then —
 * when it last changed (seen, and as the server writes it: "0" for none), and
 * its words, which these went on from (base) —; and the words sent there
 * from here before these whose answer didn't come (sent), which it may have.
 * gone: no words, that draft was deleted here. */
export type Held = { text: string; blocks: string; files?: WaitingFile[]; at: number; seen: number; version?: string; base?: Kept; sent?: Kept[]; gone?: true };
type Kept = { text: string; blocks: string };
/** What words kept here go on from. */
export type From = Pick<Held, "seen" | "version" | "base" | "sent">;

const NAME = "leafen-messenger-offline-drafts";
// Theirs who wrote them, whoever is signed in here by now; signed out by hand, nothing more is kept.
const whose = () => (loadSession() ? pageReader() : "");

// Where a new message's words are kept, whom they go to beside them (to): at no conversation yet, they are no draft
// there. Each page keeps its own, so what is written in one tab isn't in another's window.
export const NEW_MESSAGE = "new message";
const OWN = `${NEW_MESSAGE} ${PAGE}`;
const isNew = (place: string) => place.startsWith(NEW_MESSAGE);
type HeldNew = Held & { to?: string[] };

const all = async (): Promise<Record<string, HeldNew>> => {
  const id = whose();
  return id ? readWritten<HeldNew>(NAME, id) : {};
};

/** What is kept here, place by place. */
export async function heldHere(): Promise<Record<string, Held>> {
  return Object.fromEntries(Object.entries(await all()).filter(([place]) => !isNew(place)));
}

/** The words of a new message whose page was gone before they went anywhere, the last written: this page's from now on,
 * so one tab alone has them. wanted: whether they are, still, as they are taken. */
export async function newMessageHeld(wanted: () => boolean): Promise<HeldNew | undefined> {
  const others = Object.entries(await all()).filter(([place]) => isNew(place) && place !== OWN).sort(([, a], [, b]) => b.at - a.at);
  for (const [place, held] of others) {
    if (await isThere(place.slice(NEW_MESSAGE.length + 1))) continue;
    let taken = false;
    await write((kept) => {
      if (!kept[place] || !wanted()) return;
      kept[OWN] = kept[place];
      delete kept[place];
      taken = true;
    });
    if (taken) return held;
  }
  return undefined;
}

/** Keeps those as they are typed, and whom they go to; whether they are on the disk. */
export const holdNewMessage = (text: string, blocks: string, files: WaitingFile[], to: string[]): Promise<boolean> =>
  write((kept) => void (kept[OWN] = { text, blocks, files, at: Date.now(), seen: 0, to } as HeldNew));

// Changes made one after another, each on the disk once done; a browser that keeps nothing has the server's copy alone.
function write(change: (all: Written<Held>) => void): Promise<boolean> {
  const id = whose();
  return id ? changeWritten<Held>(NAME, id, change) : Promise.resolve(false);
}

/** Keeps the words at a place here, in place of what was kept there. */
export function hold(place: string, held: Held): Promise<boolean> {
  return write((all) => void (all[place] = held));
}

// Each place's draft on the server as the screens know it (useDrafts.ts), which words kept here go on from; and what
// hears that a place's words went from here, sent. One listed as it is here has what it went on from itself (from).
let there: (place: string) => { text: string; blocks: unknown; version?: string; from?: From } | undefined = () => undefined;
let went: (place: string) => void = () => undefined;

/** Says where the drafts on the server stand as the screens know them, and hears of each place whose words went. */
export function knowDrafts(known: typeof there, goes: typeof went): void {
  there = known;
  went = goes;
}

// The drafts deleted here that the server may have still: words written there since go on from them, not beside them.
const goneHere = new Map<string, Held>();

// What was sent from here as each place's draft, the newest last: the draft
// there may be any of it, its answer lost or still on its way.
const sentThere = new Map<string, Kept[]>();
// Of many unanswered, the first — cut off on its way — and the last few.
const noteSent = (place: string, sent: Kept) => {
  const all = [...(sentThere.get(place) ?? []), sent];
  sentThere.set(place, all.length > 4 ? [all[0]!, ...all.slice(-3)] : all);
};

/** What words kept here go on from, as it stands now. */
export function wentOnFrom(place: string): From {
  const known = there(place), was = known ? known.from : goneHere.get(place);
  if (was) return { seen: was.seen, version: was.version, base: was.base, sent: sentThere.get(place) ?? was.sent };
  return {
    seen: Number(known?.version ?? 0),
    version: known?.version ?? "0",
    ...(known && { base: { text: known.text, blocks: Array.isArray(known.blocks) && known.blocks.length > 0 ? JSON.stringify(known.blocks) : "" } }),
    ...(sentThere.has(place) && { sent: sentThere.get(place) }),
  };
}

/** Keeps the words in a box here as they are typed, at once — a browser
 * killed the moment after a key has them —, the server's draft following a
 * moment after (useBoxDraft.ts); an emptied box keeps none. */
export function holdTyped(place: string, text: string, blocks: string, files: WaitingFile[]): Promise<boolean> {
  if (!text.trim() && !files.length) return write((all) => void (all[place]?.gone || delete all[place]));
  return hold(place, { text, blocks, files, at: Date.now(), ...wentOnFrom(place) });
}

/** Whether the server may have words of a place's sent from here, answered or not. */
export const maySent = (place: string): boolean => sentThere.has(place);

/** Keeps that the draft at a place was deleted here — its box emptied, or taken off the list — till the server has heard
 * (sendGone). */
export function holdGone(place: string): Held {
  const held: Held = { text: "", blocks: "", at: Date.now(), ...wentOnFrom(place), gone: true };
  sentThere.delete(place);
  goneHere.set(place, held);
  void hold(place, held);
  return held;
}

/** Keeps the words and files of a message that wasn't sent as its box's again, above what is put there since, till the
 * box has them and keeps them itself; whether they are on the disk. */
export function holdGivenBack(place: string, text: string, blocks = "", sent: SentFile[] = []): Promise<boolean> {
  return write((all) => {
    const since = all[place], had = since?.files ?? [];
    const back = sent.filter((file) => !had.some((one) => one.id === file.id)).map(asWaiting);
    const same = since?.text.trim() === text.trim();
    if (since && same && back.length === 0) return;
    const words = !since?.text.trim() || same ? { text, blocks } : text.trim() ? joined({ text, blocks: parsedBlocks(blocks) }, since.text, since.blocks) : { text: since.text, blocks: since.blocks };
    all[place] = { ...words, files: [...back, ...had], at: Date.now(), ...wentOnFrom(place) };
  });
}

/** A file a message went with, or a message it forwarded, as a draft keeps it. */
export const asWaiting = ({ id, name, size, media, thumb, forward }: SentFile): WaitingFile => ({ id, name, size, ...(media && { media }), ...(thumb && { thumb }), ...(forward && { forward }) });

/** Lets go of the words kept at a place — with `upTo`, only words written by
 * then: the server has them. That its draft was deleted stays till it has
 * heard that. */
export function letGo(place: string, upTo = Infinity): Promise<boolean> {
  if (upTo === Infinity) (sentThere.delete(place), went(place));
  else if ((goneHere.get(place)?.at ?? Infinity) <= upTo) goneHere.delete(place);
  const kept = place === NEW_MESSAGE ? OWN : place;
  return write((all) => {
    if (all[kept] && all[kept].at <= upTo && !(all[kept].gone && upTo === Infinity)) delete all[kept];
  });
}

/** What is kept of a conversation's places is kept by its new ID (renumbered.ts). */
export function movePlace(from: string, to: string): Promise<boolean> {
  const at = (place: string) => `${to}|${place.slice(from.length + 1)}`;
  for (const known of [sentThere, goneHere] as Map<string, unknown>[]) {
    for (const [place, had] of [...known].filter(([place]) => place.startsWith(`${from}|`))) (known.delete(place), known.set(at(place), had));
  }
  return write((all) => {
    for (const place of Object.keys(all).filter((one) => one.startsWith(`${from}|`))) (all[at(place)] = all[place]!, delete all[place]);
  });
}

/** Lets go of everything kept here: the account is signing out, and what
 * couldn't be sent was let go. */
export function forgetHeld(): Promise<boolean> {
  return write((all) => Object.keys(all).forEach((place) => delete all[place]));
}

// A draft's rich text, or its words as one line where it has none.
function elementsOf(text: string, blocks: unknown): RichElement[] {
  const elements = richBlocks(blocks).flatMap((block) => block.elements);
  return elements.length || !text ? elements : [{ type: "rich_text_section", elements: [{ type: "text", text }] }];
}

// Blocks as they are kept, read: none where they can't be, its words alone then.
function parsedBlocks(blocks: string): unknown {
  try {
    return blocks ? JSON.parse(blocks) : [];
  } catch {
    return [];
  }
}

/** Words moved to a place after the draft left there, as the server joins
 * them (a message taken back, a scheduled one made a draft). */
export function joined(draft: { text: string; blocks: unknown } | undefined, text: string, blocks: string): { text: string; blocks: string } {
  if (!draft?.text.trim()) return { text, blocks };
  if (!text.trim()) return { text: draft.text, blocks: Array.isArray(draft.blocks) && draft.blocks.length > 0 ? JSON.stringify(draft.blocks) : "" };
  const elements = joinWords(elementsOf(draft.text, draft.blocks), elementsOf(text, parsedBlocks(blocks)));
  return { text: `${draft.text}\n${text}`, blocks: JSON.stringify([{ type: "rich_text", elements }]) };
}

// Refusals saying the place is gone for good (left, or never one): its words can't go there.
const placeGone = new Set(["channel_not_found", "invalid_destinations"]);
const settled = (answer: { ok: true } | { ok: false; error: string }) => answer.ok || placeGone.has(answer.error);

const destinationsOf = (place: string) => {
  const [channel = "", thread = ""] = place.split("|");
  return JSON.stringify([thread ? { channel_id: channel, thread_ts: thread } : { channel_id: channel }]);
};
// Where a draft is, as a place is written; one whose channel its writer sees no more comes without it, and is in a place of its own.
export const placeOf = (draft: DraftObject) => {
  const to = draft.destinations?.[0];
  return to ? `${to.channel_id}|${to.thread_ts ?? ""}` : `|${draft.id}`;
};
const lines = (kept: Kept) => elementsOf(kept.text, parsedBlocks(kept.blocks));

// The words here that the draft at a place now may be.
const wordsHad = (held: Held, now: DraftObject) =>
  [held.base, ...(held.sent ?? []), ...(sentThere.get(placeOf(now)) ?? [])].filter((one): one is Kept => Boolean(one)).map(lines);

/** What words put with the draft there now go on from. */
export const onFrom = (now: DraftObject): Pick<Held, "base"> => ({ base: { text: now.text, blocks: richBlocks(now.blocks).length > 0 ? JSON.stringify(now.blocks) : "" } });

/** Whether the draft at a place now is the one deleted here: nothing was written there since but from here. */
export function isGone(held: Held, now: DraftObject): boolean {
  if (now.last_updated_ts === held.version) return true;
  const theirs = canonical(elementsOf(now.text, now.blocks));
  return waitingIn(now).length === 0 && wordsHad(held, now).some((one) => canonical(one) === theirs);
}

/** The words kept at a place as they are to be put on the server, the draft
 * there being this one now: in its place where nothing was written there
 * since but from here; with what was written there on another device, each
 * once; null where the draft there has all of it. */
export function withThere(held: Held, now: DraftObject): Held | null {
  const seen = Number(now.last_updated_ts), version = now.last_updated_ts;
  const theirs = elementsOf(now.text, now.blocks), own = lines(held);
  const had = wordsHad(held, now);
  const same = (one: RichElement[]) => canonical(one) === canonical(theirs);
  const there = waitingIn(now);
  const files = [...there, ...(held.files ?? [])].filter((one, at, all) => all.findIndex(({ id }) => id === one.id) === at);
  const sameFiles = files.length === there.length;
  if (sameFiles && same(own)) return null;
  if (version === held.version || seen <= held.seen || had.some(same)) return { ...held, seen, version };
  if (sameFiles && beside(own, theirs, []).words.length === 0) return null;
  const elements = both(theirs, own, had);
  return { ...held, text: toText(elements), blocks: elements.length > 0 ? JSON.stringify([{ type: "rich_text", elements }]) : "", files, seen, version };
}

/** Puts the words kept at a place on the server as the draft there — with
 * what another device wrote there since this one knew it, which the server
 * says rather than let go (draft_changed) —; they are let go here once they
 * are there, or the place is gone. */
export async function sendHeld(place: string, held: Held): Promise<Answered<DraftAnswer>> {
  let words = held;
  for (let turn = 0; ; turn += 1) {
    const sent = { text: words.text, blocks: words.blocks };
    noteSent(place, sent);
    const answer = await callMethod("drafts.create", {
      destinations: destinationsOf(place), ...sent, last_updated_ts: words.version ?? String(words.seen), ...(words.files ? keptArgs(words.files) : {}),
    });
    if (answer.ok || answer.error !== "draft_changed" || turn === 4) {
      // What was sent before it can't be the draft there any more.
      if (answer.ok) sentThere.set(place, (sentThere.get(place) ?? []).slice((sentThere.get(place) ?? []).indexOf(sent)));
      if (settled(answer)) void letGo(place, held.at);
      return answer;
    }
    const read = await callMethod("drafts.list");
    if (!read.ok) return read;
    const now = read.drafts.find((one) => placeOf(one) === place);
    const next = now ? withThere(words, now) : { ...words, seen: 0, version: "0" };
    if (!next) {
      void letGo(place, held.at);
      return { ok: true, draft: now! };
    }
    words = next;
  }
}

/** Has the server delete the draft at a place that was deleted here — not one
 * written on since, on another device: that one is still there (stays). id:
 * the draft it was, where that is known; it is looked for otherwise. */
export async function sendGone(place: string, held: Held, id = ""): Promise<{ ok: true; stays?: true } | { ok: false; error: string }> {
  let now = id ? { id, version: held.version ?? "" } : null;
  for (let turn = 0; ; turn += 1) {
    if (now) {
      const answer = await callMethod("drafts.delete", { draft_id: now.id, last_updated_ts: now.version });
      if (answer.ok || answer.error === "draft_not_found") return (void letGo(place, held.at), { ok: true });
      if (answer.error !== "draft_changed" || turn === 4) return answer;
    }
    const read = await callMethod("drafts.list");
    if (!read.ok) return read;
    const draft = read.drafts.find((one) => placeOf(one) === place);
    if (!draft || !isGone(held, draft)) return (void letGo(place, held.at), { ok: true, ...(draft && { stays: true as const }) });
    now = { id: draft.id, version: draft.last_updated_ts };
  }
}

/** Puts everything kept here on the server; whether none of it waits now. */
export async function sendAllHeld(): Promise<boolean> {
  const sent = await Promise.all(Object.entries(await heldHere()).map(async ([place, held]) => (held.gone ? (await sendGone(place, held)).ok : settled(await sendHeld(place, held)))));
  return sent.every(Boolean);
}
