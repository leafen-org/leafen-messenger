// What is written in the messenger's boxes, kept on this device too until the
// server has it: words written while the server couldn't be reached — the
// network down, or something in the way answering in its place — are in their
// box when the messenger opens again, and go to the server as the draft they
// are; a draft deleted meanwhile is deleted there too. Kept under the account
// signed in (shared-web/writtenHere.ts), so another signed in here never reads
// them, and gone with a sign-out by hand wherever it is done
// (shared-web/keptByServices.ts).
//
// The words are the page's that wrote them (page), for as long as it is there:
// it puts them on the server itself, as its line is back. Every tab open at the
// place put them there once, each knowing only what it had sent itself, and the
// ones took the others' for another device's: they stood there twice, and went
// so. Left by a page that is gone, they are one tab's from then on (heldHere).
// What two pages keep at one place lies beside each other (toWrite).
//
// A box written in before the drafts are read hasn't seen what is there: kept nowhere till they were, its words were gone
// with it, the box left or the page closed a moment after. They are kept too, each box's by itself (early), and put with
// what was there as the drafts are read (takeUp).
//
// This device may not answer what it keeps as the page opens — its database
// opening late, a read that failed. The boxes are written in all the same, and
// words the page never saw join what is written there once they can be read
// (joinLeft), by this page or the next.
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { changeWritten, readWritten, readWrittenAnswered, type Written } from "@leafen/shared-web/writtenHere";

import { callMethod, pageReader, type Answered } from "./api";
import { heardThere, outOf, sameFiles, together, tookOut } from "./draftFiles";
import type { DraftAnswer, DraftObject } from "./draftsWire.generated";
import { beside, both, canonical, joinWords } from "./joinedWords";
import { isThere, PAGE, whenGone } from "./pageThere";
import { askRenumbered, ByPlace, onePlace, placeNow, settle } from "./renumbered";
import { richBlocks, toText, type RichElement } from "./richtext";
import type { SentFile } from "./unansweredSends";
import { keptArgs, waitingIn, type WaitingFile } from "./waitingFiles";

/** Words at a place (its conversation and thread) the server may not have:
 * when they were written here; the draft there as this device knew it then —
 * when it last changed (seen, and as the server writes it: "0" for none), and
 * its words, which these went on from (base) —; and the words sent there
 * from here before these whose answer didn't come (sent), which it may have.
 * out: the files taken out here that it may have still. gone: no words, that
 * draft was deleted here. page: the page whose they are, none of an earlier
 * version's. early: the box they were typed in before the drafts were read,
 * which go on from nothing known (no version). */
export type Held = Kept & {
  at: number; seen: number; version?: string; base?: Kept; sent?: Kept[]; out?: string[]; gone?: true;
  page?: string; early?: string;
};
type Kept = { text: string; blocks: string; files?: WaitingFile[] };
/** What words kept here go on from. */
export type From = Pick<Held, "seen" | "version" | "base" | "sent" | "out">;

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

// Where this page wrote (onePlace); and whether this device didn't say what was here as it was asked (late), till it does
// and that is with what was written since (saysNow).
const wrote = new Set<string>();
let late = false;
const BESIDE = "|beside ";
const besideOf = (place: string) => `${place}${BESIDE}`;
const besideBy = (place: string, held: Held) => `${besideOf(place)}${held.page ?? held.at}`;
const isMine = (held?: Held) => held?.page === PAGE && !held.early;
// Whether some was typed here before the drafts were read, not put with what was there yet; and the boxes, each by its own.
let early = false, count = 0;
export const newBox = () => `${PAGE} ${++count}`;
// Where this page's words of a place are, or would be beside another's.
const keyHere = (all: Written<Held>, place: string) => (isMine(all[place]) ? place : `${besideOf(place)}${PAGE}`);

/** A place as this page is to write there: what it kept there itself is answered, and gone from there; another page's
 * lies beside. */
function toWrite(all: Written<Held>, place: string): Held | undefined {
  const key = keyHere(all, place), mine = all[key];
  delete all[key];
  const there = all[place];
  delete all[place];
  if (there) all[besideBy(place, there)] = there;
  return mine;
}

/** Words left at a place before, with those written there since (now) by a page that didn't see them: each once. */
function withBefore(before: Held, now: Held | undefined): Held {
  if (!now || now.gone) return before;
  const { seen, version, base, sent, out } = now.version === undefined ? before : now, from = { seen, version, base, sent, out };
  if (before.gone) return { ...now, ...from };
  const elements = both(lines(before), lines(now), [now.base, ...(now.sent ?? [])].filter((one): one is Kept => Boolean(one)).map(lines));
  const files = [...(before.files ?? []), ...(now.files ?? [])].filter((one, at, all) => all.findIndex(({ id }) => id === one.id) === at);
  return { ...now, ...from, text: toText(elements), blocks: elements.length > 0 ? JSON.stringify([{ type: "rich_text", elements }]) : "", files };
}

/** Takes those left at each place, and those typed here early, as this page's own, as one with what it has there itself. */
function takeUp(all: Written<Held>, isLeft: (held: Held) => boolean): void {
  const left = Object.entries(all).filter(([kept, held]) => !isNew(kept) && !isMine(held) && (held.page === PAGE || isLeft(held))).sort(([, a], [, b]) => b.at - a.at);
  for (const [kept] of left) delete all[kept];
  for (const [kept, before] of left) {
    const place = kept.split(BESIDE)[0]!;
    all[place] = { ...withBefore(before, toWrite(all, place)), page: PAGE, early: undefined };
  }
}

const answered = async (): Promise<Record<string, Held> | undefined> => {
  const id = whose();
  return id ? readWrittenAnswered<Held>(NAME, id, null) : {};
};

// The pages that keep words here and are there still, each waited for till it is gone.
const others = new Set<string>();
/** Those of the pages that keep words here that are there still; as one of them is gone with some left, `left` is called. */
async function thereStill(all: Written<Held>, left?: () => void): Promise<Set<string>> {
  const pages = new Set(Object.entries(all).flatMap(([kept, { page }]) => (page && page !== PAGE && !isNew(kept) ? [page] : [])));
  await Promise.all([...pages].map(async (page) => {
    if (!(await isThere(page))) return void pages.delete(page);
    if (!left || others.has(page)) return;
    others.add(page);
    void whenGone(page).catch(() => undefined).then(async () => {
      others.delete(page);
      if (Object.values((await answered()) ?? {}).some((held) => held.page === page)) left();
    });
  }));
  return pages;
}

/** What is kept here that is this page's to put on the server, place by place: what it wrote, and what pages that are
 * gone left, which is this page's from now on, so one tab alone has it. What another tab keeps is its own; `left` is
 * called as that tab is gone and some of it is here still. Undefined where this device didn't say, till what it has then
 * is taken in (leftUnseen). */
export async function heldHere(left: () => void): Promise<Record<string, Held> | undefined> {
  const all = late ? undefined : await answered();
  if (!all) return void (late = true);
  settleHere(all);
  const still = await thereStill(all, left), seen = new Set(Object.values(all).map((held) => held.page));
  // One that wrote here since isn't known to be gone.
  const isLeft = (held: Held) => seen.has(held.page) && !still.has(held.page ?? "");
  let mine = all;
  if (early || Object.entries(all).some(([kept, held]) => !isNew(kept) && !isMine(held) && isLeft(held))) {
    early = false;
    if (!(await write((kept) => (takeUp(kept, isLeft), (mine = structuredClone(kept)))))) takeUp((mine = all), isLeft);
  }
  const here = Object.entries(mine).filter(([kept, held]) => !isNew(kept) && isMine(held)).map(([kept, held]): [string, Held] => [kept.split(BESIDE)[0]!, held]);
  for (const [place, { out }] of here) for (const id of out ?? []) tookOut(place, id);
  return Object.fromEntries(here);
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
// Each place in them is told by the ID its conversation goes by as the change is made (placeNow).
function write(change: (all: Written<Held>) => void): Promise<boolean> {
  const id = whose();
  return id ? changeWritten<Held>(NAME, id, (all) => (settleHere(all), change(all))) : Promise.resolve(false);
}

/** What is kept is by the IDs the conversations go by now, two pages' words beside each other there too. */
function settleHere(all: Written<Held>): void {
  for (const [place, held] of Object.entries(all)) {
    const now = placeNow(place), there = all[now];
    if (now === place || !there || there.page === held.page) continue;
    delete all[place];
    all[besideBy(now.split(BESIDE)[0]!, held)] = held;
  }
  settle(all);
}

/** A conversation goes by another ID (renumbered.ts): what is kept of its places is kept by that one. */
export const settleKept = (): Promise<boolean> => write(() => undefined);

/** Keeps the words at a place here, in place of what this page kept there, and of what their box kept early. */
export function hold(place: string, held: Held, box = ""): Promise<boolean> {
  wrote.add(onePlace(place));
  return write((all) => {
    const at = placeNow(place);
    toWrite(all, at);
    delete all[besideOf(at) + box];
    all[at] = { ...held, page: PAGE };
  });
}

// Each place's draft on the server as the screens know it (useDrafts.ts), which words kept here go on from; and what
// hears that a place's words went from here, sent. One listed as it is here has what it went on from itself (from).
let there: (place: string) => { text: string; blocks: unknown; files?: WaitingFile[]; version?: string; from?: From } | undefined = () => undefined;
let went: (place: string) => void = () => undefined;

/** Says where the drafts on the server stand as the screens know them, and hears of each place whose words went. */
export function knowDrafts(known: typeof there, goes: typeof went): void {
  there = known;
  went = goes;
}

// The drafts deleted here that the server may have still: words written there since go on from them, not beside them.
const goneHere = new ByPlace<Held>();

// What was sent from here as each place's draft, the newest last: the draft
// there may be any of it, its answer lost or still on its way.
const sentThere = new ByPlace<Kept[]>();
// Of many unanswered, the first — cut off on its way — and the last few.
const noteSent = (place: string, sent: Kept) => {
  const all = [...(sentThere.get(place) ?? []), sent];
  sentThere.set(place, all.length > 4 ? [all[0]!, ...all.slice(-3)] : all);
};

/** What words kept here go on from, as it stands now. */
export function wentOnFrom(place: string): From {
  const known = there(place), was = known ? known.from : goneHere.get(place), out = outOf(place);
  if (was) return { seen: was.seen, version: was.version, base: was.base, sent: sentThere.get(place) ?? was.sent, out };
  return {
    seen: Number(known?.version ?? 0),
    version: known?.version ?? "0",
    ...(known && { base: { text: known.text, blocks: Array.isArray(known.blocks) && known.blocks.length > 0 ? JSON.stringify(known.blocks) : "", files: known.files } }),
    ...(sentThere.has(place) && { sent: sentThere.get(place) }),
    out,
  };
}

/** Keeps the words in a box here as they are typed, at once — a browser
 * killed the moment after a key has them —, the server's draft following a
 * moment after (useBoxDraft.ts); an emptied box keeps none. isEarly: the
 * drafts aren't read yet, and what is there is none of what it holds. */
export function holdTyped(place: string, text: string, blocks: string, files: WaitingFile[], box: string, isEarly: boolean): Promise<boolean> {
  const isEmpty = !text.trim() && !files.length, at = Date.now();
  if (!isEmpty && !isEarly) return hold(place, { text, blocks, files, at, ...wentOnFrom(place) }, box);
  if (isEarly) (early = true, wrote.add(onePlace(place)));
  return write((all) => {
    const now = placeNow(place), kept = keyHere(all, now), own = besideOf(now) + box;
    if (isEmpty) delete all[own];
    else all[own] = { text, blocks, files, at, seen: 0, page: PAGE, early: box };
    if (!isEarly && !all[kept]?.gone) delete all[kept];
  });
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
    const at = placeNow(place), since = all[keyHere(all, at)], had = since?.files ?? [];
    const back = sent.filter((file) => !had.some((one) => one.id === file.id)).map(asWaiting);
    const same = since?.text.trim() === text.trim();
    if (since && same && back.length === 0) return;
    const words = !since?.text.trim() || same ? { text, blocks } : text.trim() ? joined({ text, blocks: parsedBlocks(blocks) }, since.text, since.blocks) : { text: since.text, blocks: since.blocks };
    toWrite(all, at);
    all[at] = { ...words, files: [...back, ...had], at: Date.now(), ...wentOnFrom(place), page: PAGE };
  });
}

/** A file a message went with, or a message it forwarded, as a draft keeps it. */
export const asWaiting = ({ id, name, size, media, thumb, forward }: SentFile): WaitingFile => ({ id, name, size, ...(media && { media }), ...(thumb && { thumb }), ...(forward && { forward }) });

/** Lets go of the words this page kept at a place — with `upTo`, only words
 * written by then: the server has them —, and of another's that are such ones
 * (too). That its draft was deleted stays till it has heard that. */
export function letGo(place: string, upTo = Infinity, too: (held: Held) => boolean = () => false): Promise<boolean> {
  if (upTo === Infinity) (sentThere.delete(place), went(place));
  else if ((goneHere.get(place)?.at ?? Infinity) <= upTo) goneHere.delete(place);
  return write((all) => {
    const at = place === NEW_MESSAGE ? OWN : placeNow(place);
    for (const [kept, held] of Object.entries(all)) {
      if (kept !== at && !kept.startsWith(besideOf(at))) continue;
      if ((at === OWN || isMine(held) || too(held)) && held.at <= upTo && !(held.gone && upTo === Infinity)) delete all[kept];
    }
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
  const [channel = "", thread = ""] = placeNow(place).split("|");
  return JSON.stringify([thread ? { channel_id: channel, thread_ts: thread } : { channel_id: channel }]);
};
// Where a draft is, as a place is written; one whose channel its writer sees no more comes without it, and is in a place of its own.
export const placeOf = (draft: DraftObject) => {
  const to = draft.destinations?.[0];
  return to ? placeNow(`${to.channel_id}|${to.thread_ts ?? ""}`) : `|${draft.id}`;
};
const lines = (kept: Kept) => elementsOf(kept.text, parsedBlocks(kept.blocks));

// The words here that the draft at a place now may be.
const wordsHad = (held: Held, now: DraftObject) =>
  [held.base, ...(held.sent ?? []), ...(sentThere.get(placeOf(now)) ?? [])].filter((one): one is Kept => Boolean(one)).map(lines);

/** What words put with the draft there now go on from. */
export const onFrom = (now: DraftObject): Pick<Held, "base"> => ({ base: { text: now.text, blocks: richBlocks(now.blocks).length > 0 ? JSON.stringify(now.blocks) : "", files: waitingIn(now) } });

/** Whether the draft at a place now is the one deleted here: nothing was written there since but from here. */
export function isGone(held: Held, now: DraftObject): boolean {
  if (now.last_updated_ts === held.version) return true;
  const theirs = canonical(elementsOf(now.text, now.blocks));
  return waitingIn(now).length === 0 && wordsHad(held, now).some((one) => canonical(one) === theirs);
}

/** The words kept at a place as they are to be put on the server, the draft
 * there being this one now: in its place where nothing was written there
 * since but from here; with what was written there on another device, each
 * once; null where the draft there has all of it. They go on from that draft
 * then: changed again meanwhile, what was taken out of it since stays out. */
export function withThere(held: Held, now: DraftObject): Held | null {
  const seen = Number(now.last_updated_ts), version = now.last_updated_ts;
  const theirs = elementsOf(now.text, now.blocks), own = lines(held);
  const had = wordsHad(held, now);
  const same = (one: RichElement[]) => canonical(one) === canonical(theirs);
  // Files another device put in there meanwhile, or took out, whatever its words are.
  const there = waitingIn(now), files = held.files ? together(placeOf(now), held.base?.files ?? [], held.files, there) : there;
  const unchanged = sameFiles(files, there);
  if (unchanged && same(own)) return null;
  if (version === held.version || seen <= held.seen || had.some(same)) return { ...held, ...onFrom(now), ...(held.files && { files }), seen, version };
  if (unchanged && beside(own, theirs, []).words.length === 0) return null;
  // Files alone put in or taken out here: the words are theirs, with none of these beside them.
  if (held.base && canonical(lines(held.base)) === canonical(own)) return { ...held, ...onFrom(now), ...onFrom(now).base, files, seen, version };
  const elements = both(theirs, own, had);
  return { ...held, ...onFrom(now), text: toText(elements), blocks: elements.length > 0 ? JSON.stringify([{ type: "rich_text", elements }]) : "", files, seen, version };
}

/** Puts the words kept at a place on the server as the draft there — with
 * what another device wrote there since this one knew it, which the server
 * says rather than let go (draft_changed) —; they are let go here once they
 * are there, or the place is gone. */
export async function sendHeld(place: string, held: Held): Promise<Answered<DraftAnswer>> {
  let words = held;
  const isIt = ({ page }: Held) => page === held.page;
  for (let turn = 0; ; turn += 1) {
    const { text, blocks, files } = words, sent = { text, blocks };
    noteSent(place, sent);
    const answer = await callMethod("drafts.create", {
      destinations: destinationsOf(place), text, blocks, last_updated_ts: words.version ?? String(words.seen), ...(files ? keptArgs(files) : {}),
    });
    if (answer.ok || answer.error !== "draft_changed" || turn === 4) {
      // What was sent before it can't be the draft there any more.
      if (answer.ok) heardThere(place, waitingIn(answer.draft));
      if (answer.ok) sentThere.set(place, (sentThere.get(place) ?? []).slice((sentThere.get(place) ?? []).indexOf(sent)));
      if (settled(answer)) void letGo(place, held.at, isIt);
      return answer;
    }
    const read = await callMethod("drafts.list");
    if (!read.ok) return read;
    const find = () => read.drafts.find((one) => placeOf(one) === placeNow(place));
    // There is one there, and none by this ID: its conversation goes by another, which a page opened since hadn't heard.
    const now = find() ?? ((await askRenumbered(place.split("|")[0]!)) ? find() : undefined);
    const next = now ? withThere(words, now) : { ...words, seen: 0, version: "0" };
    if (!next) {
      void letGo(place, held.at, isIt);
      return { ok: true, draft: now! };
    }
    words = next;
  }
}

/** This device says what is here by now, and where this page wrote that is with its words: the rest is read as ever. */
export const saysNow = () => void (late = false);

/** What pages that are gone left here at the places this page wrote at since, before it could be read, the earliest
 * first; undefined where this device still doesn't say. */
export async function leftUnseen(): Promise<[string, Held][] | undefined> {
  const all = await answered(), still = all && await thereStill(all);
  return all && Object.entries(all).filter(([, held]) => !isMine(held) && !still?.has(held.page ?? "")).map(([kept, held]): [string, Held] => [kept.split(BESIDE)[0]!, held])
    .filter(([place]) => wrote.has(onePlace(place))).sort(([, a], [, b]) => a.at - b.at);
}

/** Puts words left at a place, which this page didn't see as it wrote there, with the draft there, each of their lines it
 * hasn't: the server does it in one step, whatever is written there meanwhile. The draft then, null where there is nothing
 * to put there, or nowhere; undefined where the server didn't take them now: they stay here. */
export async function joinLeft(place: string, held: Held): Promise<DraftObject | null | undefined> {
  const read = await callMethod("drafts.list");
  if (!read.ok) return undefined;
  const now = read.drafts.find((one) => placeOf(one) === placeNow(place)), there = now ? waitingIn(now) : [];
  const had = [held.base, ...(held.sent ?? [])].filter((one): one is Kept => Boolean(one)).map(lines);
  const { words } = beside(lines(held), now ? elementsOf(now.text, now.blocks) : [], had);
  const files = (held.files ?? []).filter((file) => !there.some(({ id }) => id === file.id));
  const answer = held.gone || (words.length === 0 && files.length === 0) ? null : await callMethod("drafts.create", {
    destinations: destinationsOf(place), text: toText(words), blocks: words.length > 0 ? JSON.stringify([{ type: "rich_text", elements: words }]) : "", join: "true",
    ...(files.length > 0 ? keptArgs(files) : {}),
  });
  if (answer && !settled(answer)) return undefined;
  void letGo(place, held.at, ({ at, page }) => at === held.at && page === held.page);
  return answer?.ok ? answer.draft : null;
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
    const draft = read.drafts.find((one) => placeOf(one) === placeNow(place));
    if (!draft || !isGone(held, draft)) return (void letGo(place, held.at), { ok: true, ...(draft && { stays: true as const }) });
    now = { id: draft.id, version: draft.last_updated_ts };
  }
}

/** Puts everything kept here on the server, what the other tabs keep too; whether none of it waits now. */
export async function sendAllHeld(): Promise<boolean> {
  const here = await heldHere(() => undefined), all = here && await answered();
  // Not said by this device, there may be some that didn't go.
  if (!here || !all) return false;
  settleHere(all);
  const theirs = Object.entries(all).filter(([kept, held]) => !isNew(kept) && !isMine(held)).map(([kept, held]): [string, Held] => [kept.split(BESIDE)[0]!, held]);
  const goes = async ([place, held]: [string, Held]) => (held.gone ? (await sendGone(place, held)).ok : settled(await sendHeld(place, held)));
  const sent = await Promise.all(Object.entries(here).map(goes));
  for (const one of theirs) sent.push(await goes(one));
  return sent.every(Boolean);
}
