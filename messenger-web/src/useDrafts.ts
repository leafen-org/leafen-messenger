// The reader's drafts, kept on the server for all their devices: one a
// place (a conversation, or a thread in it), saved as they write and let go
// when what they wrote is sent or emptied. Each is kept on this device too
// until the server has it (deviceDrafts.ts), and what the server didn't get
// goes to it as the drafts are read again — with what another device wrote
// there meanwhile, as where that is heard of at once: both stay. Not there
// yet, or deleted here and there still, a draft is listed as it is here.
import { useCallback, useMemo, useRef, useState } from "react";

import { sayWhy } from "./act";
import { callMethod } from "./api";
import {
  asWaiting, heldHere, hold, holdGone, isGone, joined, joinLeft, knowDrafts, leftUnseen, letGo, maySent, onFrom, placeOf, saysNow, sendGone, sendHeld, settleKept,
  wentOnFrom, withThere, type From, type Held,
} from "./deviceDrafts";
import { heardThere } from "./draftFiles";
import type { DraftObject } from "./draftsWire.generated";
import type { Left, useLeftSends } from "./leftSends";
import { meanwhile } from "./meanwhile";
import { comesLater, inTurn } from "./outgoing";
import { lineNow } from "./reach";
import { ByPlace, goesBy, isSame, placeNow, saidToBe } from "./renumbered";
import { richBlocks } from "./richtext";
import { saidOf, type Said, type Scheduled } from "./scheduled";
import { settleSends, type Unanswered } from "./unansweredSends";
import { settleBegun } from "./uploadsBegun";
import { clearBox, draftSince, joinBox, waitsAgain } from "./useAttachments";
import { wordsAgain, wordsGo } from "./useBoxDraft";
import { keptArgs, waitingIn, type WaitingFile } from "./waitingFiles";
import { settleLeft } from "./wordsLeft";

export type Draft = { id: string; channel: string; thread: string; text: string; blocks: unknown; files: WaitingFile[]; updated: number; left?: "waits" | "not";
  // When it last changed, as the server writes it.
  version?: string;
  // One listed as it is here: what it goes on from on the server (deviceDrafts.ts).
  from?: From };
// A draft as the server says it; one the live line tells of is read the same way.
type Raw = DraftObject;

function fromRaw(raw: Raw): Draft {
  const place = raw.destinations?.[0];
  return {
    id: raw.id,
    channel: goesBy(place?.channel_id ?? ""),
    thread: place?.thread_ts ?? "",
    text: raw.text ?? "",
    blocks: raw.blocks,
    // What waits in its box beside the words, as the box keeps it (useAttachments.tsx).
    files: waitingIn(raw),
    updated: Number(raw.last_updated_ts ?? 0),
    version: raw.last_updated_ts,
  };
}

export function placeKey(channel: string, thread = ""): string {
  return `${channel}|${thread}`;
}

/** Where a draft is (placeOf, deviceDrafts.ts). */
export const keptAt = (draft: Pick<Draft, "id" | "channel" | "thread">): string => placeKey(draft.channel, draft.channel ? draft.thread : draft.id);

// A draft the server doesn't have yet, by its place.
const hereID = (place: string) => `here:${place}`;
export const isHere = (id: string) => id.startsWith("here:");
const fromHeld = (place: string, held: Held, id = hereID(placeNow(place))): Draft => {
  const [channel = "", thread = ""] = placeNow(place).split("|");
  return {
    id, channel, thread, text: held.text, blocks: held.blocks ? JSON.parse(held.blocks) : [], files: held.files ?? [], updated: held.at / 1000, version: held.version,
    from: { seen: held.seen, version: held.version, base: held.base, sent: held.sent },
  };
};
// Each by the ID its conversation goes by now: of two there by then, heard of by the one and the other, the server's, and the
// later of those.
const byNow = (drafts: Record<string, Draft>): Record<string, Draft> => {
  const all: Record<string, Draft> = {};
  for (const [place, draft] of Object.entries(drafts)) {
    const at = placeNow(place), was = all[at];
    const one = at === place ? draft : { ...draft, channel: goesBy(draft.channel), ...(isHere(draft.id) && { id: hereID(at) }) };
    if (!was || (isHere(was.id) === isHere(one.id) ? one.updated > was.updated : isHere(was.id))) all[at] = one;
  }
  return all;
};
// How long the server is waited for before what is written is listed all the same; and how long after it didn't have
// it that it is asked again, longer each time.
const LISTED_AFTER_MS = 400;
const FIRST_WAIT_MS = 2_000;
const LONGEST_WAIT_MS = 30_000;

// Whether a draft's words are a message sent from its place and left there
// (leftSends.ts): it was kept as they were written, and would show them twice.
const wentWith = (sent: Unanswered, file: WaitingFile) => (file.given ? sent.text.includes(file.id) : sent.files?.some((one) => one.id === file.id));
const covers = (sent: Unanswered, draft: Draft) =>
  draft.files.every((file) => wentWith(sent, file)) && isSame(draft.channel, sent.channel) && draft.thread === sent.thread && sent.text.startsWith(draft.text.trim());
const blocksOf = (draft: Draft) => (Array.isArray(draft.blocks) && draft.blocks.length > 0 ? JSON.stringify(draft.blocks) : "");
const asDraft = ({ client, sent, waits }: Left): Draft => ({
  id: client, channel: sent.channel, thread: sent.thread, text: sent.text, blocks: sent.blocks ? JSON.parse(sent.blocks) : [],
  files: (sent.files ?? []).map(asWaiting), updated: sent.at / 1000, left: waits ? "waits" : "not",
});

export function useDrafts(sends: ReturnType<typeof useLeftSends>) {
  const { left } = sends;
  const [drafts, setDrafts] = useState<Record<string, Draft>>({});
  // Whether the reader's drafts have been read: until they are, nothing
  // written is kept as a draft, so none is written over unseen. A read that
  // fails is no "none" — the drafts stay as they were and are read again.
  const [known, setKnown] = useState(false);
  const current = useRef(drafts);
  current.current = drafts;
  const without = useCallback((place: string, only: (draft: Draft) => boolean) => {
    const at = placeNow(place);
    setDrafts((now) => (now[at] && only(now[at]) ? Object.fromEntries(Object.entries(now).filter(([key]) => key !== at)) : now));
  }, []);
  // When the words last saved at each place were written: gone as they are sent, or deleted.
  const saved = useRef(new ByPlace<number>());
  // Words kept as they are typed are kept over the drafts as the screens know them; sent, one that was here alone is none.
  knowDrafts((place) => current.current[placeNow(place)], (place) => (saved.current.delete(place), without(place, (draft) => isHere(draft.id))));

  // What is kept and let go of while they are read whole: one told of is as it was last written.
  const [since] = useState(() => meanwhile<Draft>((told, read) => told.id !== read.id || Number(told.version ?? 0) >= Number(read.version ?? 0)));
  // Each place's as it changed last: heard of late, what it was before is not what it is.
  const newest = useRef(new ByPlace<Draft>());
  // Those let go of, by their IDs: a list written before one went still has it.
  const gone = useRef(new Set<string>());
  // The draft being saved at a place now, the last of it: nothing where it wasn't, or what another device wrote there was joined to it.
  const saving = useRef(new ByPlace<Promise<Draft | undefined>>());
  // What the server didn't get goes as they are read again: as the line is back, or a while on where the server is reached.
  const waiting = useRef({ timer: 0, wait: FIRST_WAIT_MS });
  const later = useCallback(() => {
    const { timer, wait } = waiting.current;
    window.clearTimeout(timer);
    waiting.current = { timer: window.setTimeout(() => (["up", "stopped"].includes(lineNow()) ? void load() : later()), wait), wait: Math.min(wait * 2, LONGEST_WAIT_MS) };
  }, []);
  // What was left here comes once this device says it: where words were written since, beside them, and else as it is read again.
  const unread = useRef({ timer: 0, wait: FIRST_WAIT_MS });
  const takeLeft = useCallback(async () => {
    const left = await leftUnseen();
    if (!left) return false;
    for (const [place, held] of left) {
      const draft = await joinLeft(place, held);
      if (draft === undefined) return false;
      if (draft) (keep(draft), wordsAgain(place), joinBox(place, held.files ?? []));
    }
    saysNow();
    return true;
  }, []);
  const whenHeld = useCallback(() => {
    const { timer, wait } = unread.current;
    window.clearTimeout(timer);
    unread.current = { timer: window.setTimeout(() => void takeLeft().then((took) => (took ? load() : whenHeld())), wait), wait: Math.min(wait * 2, LONGEST_WAIT_MS) };
  }, []);
  const load = useCallback(async (back = false) => {
    window.clearTimeout(waiting.current.timer);
    const whole = since.begin();
    const answer = await callMethod("drafts.list");
    if (!answer.ok || !Array.isArray(answer.drafts)) {
      whole();
      window.setTimeout(() => void load(back), 3000);
      return;
    }
    if (back) for (const draft of answer.drafts.map(fromRaw)) {
      const { files } = draft, place = keptAt(draft), had = current.current[place]?.files ?? [];
      waitsAgain(files);
      joinBox(place, files.filter((file) => !had.some((one) => one.id === file.id)));
    }
    for (const draft of answer.drafts.map(fromRaw)) heardThere(keptAt(draft), draft.files);
    const read: Record<string, Draft> = Object.fromEntries(answer.drafts.filter((raw) => !gone.current.has(raw.id)).map(fromRaw).map((draft) => [keptAt(draft), draft]));
    const sending: Promise<{ ok: true } | { ok: false; error: string }>[] = [];
    const here = await heldHere(() => void load());
    // The boxes are written in without it.
    if (!here) whenHeld();
    for (const [place, held] of Object.entries(here ?? {})) {
      const there = answer.drafts.find((draft) => placeOf(draft) === place);
      // Deleted here: gone there too, unless it was written on since.
      if (held.gone) {
        if (there && isGone(held, there)) {
          gone.current.add(there.id);
          delete read[place];
          sending.push(sendGone(place, { ...held, version: there.last_updated_ts }, there.id).then((sent) => {
            // Written on just now: it is there still.
            if (sent.ok && sent.stays) (gone.current.delete(there.id), void load());
            return sent;
          }));
        } else {
          void letGo(place, held.at);
          if (there && gone.current.delete(there.id)) read[place] = fromRaw(there);
        }
        continue;
      }
      const words = there ? withThere(held, there) : { ...held, seen: 0, version: "0" };
      if (!words) {
        void letGo(place, held.at);
        continue;
      }
      // Written anew where it was deleted, the draft there is this one.
      if (there) gone.current.delete(there.id);
      read[place] = fromHeld(place, { ...words, ...(there && onFrom(there)) }, there?.id);
      // As they were typed, too, where they are put with what was written elsewhere: a word half made, or a line written on
      // since, comes back in those, and is no other's.
      for (const { blocks } of words.blocks === held.blocks ? [words] : [held, words]) wordsGo(richBlocks(blocks ? JSON.parse(blocks) : []).flatMap((block) => block.elements));
      // Before what is written there since, which goes after it: late, it would take the newer words' place.
      sending.push(inTurn(place.split("|")[0]!, () => sendHeld(place, words)).then((sent) => {
        if (sent.ok) wentTo(place, sent.draft);
        // Its conversation is none of the reader's any more: it is no draft anywhere.
        else if (!comesLater(sent.error)) without(place, (draft) => isHere(draft.id));
        return sent;
      }));
    }
    setDrafts(byNow(whole(read)));
    setKnown(true);
    const sent = await Promise.all(sending);
    if (sent.some((one) => !one.ok && comesLater(one.error))) later();
    else waiting.current.wait = FIRST_WAIT_MS;
  }, []);

  const keep = useCallback((raw: Raw) => {
    const draft = fromRaw(raw);
    const place = keptAt(draft);
    const [last] = [newest.current.get(place), current.current[place]].filter((one) => one && !gone.current.has(one.id)).sort((a, b) => b!.updated - a!.updated);
    const went = gone.current.has(raw.id), isLate = last?.id === draft.id && last.updated > draft.updated;
    if (went || isLate) draftSince(place, last?.files ?? [], draft.files);
    if (went) return without(place, (one) => isHere(one.id));
    since.told(place, draft);
    if (isLate) return;
    newest.current.set(place, draft);
    heardThere(place, draft.files);
    setDrafts((now) => ({ ...now, [place]: draft }));
  }, []);

  // The words of a place are the draft there; the server may say its conversation goes by another ID, not heard of here yet.
  const wentTo = useCallback((place: string, raw: Raw) => {
    saidToBe(place.split("|")[0]!, raw.destinations?.[0]?.channel_id ?? "");
    keep(raw);
  }, [keep]);

  const drop = useCallback((id: string) => {
    if (!isHere(id)) gone.current.add(id);
    for (const [place, draft] of Object.entries(current.current)) if (draft.id === id) heardThere(place, []);
    setDrafts((now) => Object.fromEntries(Object.entries(now).filter(([, draft]) => draft.id !== id)));
  }, []);

  /** Deletes the draft at a place, here at once and on the server as it is reached: not one written on meanwhile on
   * another device, unless it is deleted whatever it holds (all). */
  const letGoThere = useCallback(async (place: string, there: Draft | undefined, all: boolean) => {
    const id = there && !isHere(there.id) ? there.id : "";
    const held = holdGone(place), last = saving.current.get(place);
    saved.current.delete(place);
    if (there) drop(there.id);
    // After what is on its way there, which still makes the draft, or changes it: it goes as that one is.
    const answer = lineNow() === "away" ? { ok: false as const, error: "network" }
      : await inTurn(place.split("|")[0]!, async () => {
        const made = await last;
        if (made) drop(made.id);
        return all && id ? callMethod("drafts.delete", { draft_id: id }) : sendGone(place, made ? { ...held, version: made.version } : held, made?.id ?? id);
      });
    if (!answer.ok && comesLater(answer.error)) return later();
    void letGo(place, held.at);
    if (answer.ok ? !("stays" in answer) : answer.error === "draft_not_found") return;
    // Still there: written on meanwhile on another device it is read again, refused it is back.
    gone.current.delete((await last)?.id ?? id);
    if (answer.ok) return void load();
    if (there && all) setDrafts((now) => (now[placeNow(place)] ? now : byNow({ ...now, [place]: there })));
    sayWhy(answer.error);
  }, [drop, later, load]);

  /** Saves what is written at a place, with the files waiting in its box
   * (empty, the draft there goes); whether the server kept it. join: words
   * moved here from elsewhere, beside what was left here. */
  const save = useCallback(
    async (channel: string, thread: string, text: string, blocks: string, join = false, files?: WaitingFile[]): Promise<boolean> => {
      // Said by a box drawn before its conversation went by another ID, it is by the one it goes by now.
      const place = placeNow(placeKey(channel, thread));
      const there = current.current[place];
      if (!text.trim() && (files ?? there?.files ?? []).length === 0) {
        if (join) return true;
        if (!there && !maySent(place) && !saving.current.has(place)) return (void letGo(place), true);
        await letGoThere(place, there, false);
        return true;
      }
      const destinations = JSON.stringify([thread ? { channel_id: channel, thread_ts: thread } : { channel_id: channel }]);
      // Kept here first, as they are written there: closed before the server
      // answers, or with no answer at all, the words are still here.
      const at = Date.now();
      const both = [...(there?.files ?? []), ...(files ?? []).filter((one) => !there?.files.some((other) => other.id === one.id))];
      if (join && files) waitsAgain(files);
      const held = { ...(join ? joined(there, text, blocks) : { text, blocks }), files: join ? both : (files ?? there?.files), at, ...wentOnFrom(place) };
      void hold(place, held);
      if (join) {
        const answer = await callMethod("drafts.create", { destinations, text, blocks, join: "true", ...(files ? keptArgs(files) : {}) });
        if (answer.ok) (keep(answer.draft), wordsAgain(place), joinBox(place, files ?? []), void letGo(place, at));
        return answer.ok;
      }
      // Listed as it is here where the server doesn't say in a moment that it has it — not once it was sent, or written
      // over, nor in place of what another device wrote there since.
      saved.current.set(place, at);
      const list = () => {
        const stands = saved.current.get(place) === at;
        if (stands && !(Number(newest.current.get(place)?.version ?? 0) > held.seen)) setDrafts((now) => ({ ...now, [placeNow(place)]: fromHeld(place, held, now[placeNow(place)]?.id) }));
        return stands;
      };
      if (lineNow() === "away") return (list(), later(), false);
      const slow = window.setTimeout(list, LISTED_AFTER_MS);
      // After what is being sent there: the message takes the draft it was, never the words written since.
      const going = inTurn(channel, () => sendHeld(place, held));
      const made = going.then((went) => (went.ok && went.draft.text === text ? fromRaw(went.draft) : undefined), () => undefined);
      saving.current.set(place, made);
      const answer = await going;
      window.clearTimeout(slow);
      if (saving.current.get(place) === made) saving.current.delete(place);
      if (answer.ok) wentTo(place, answer.draft);
      else if (!comesLater(answer.error)) without(place, (draft) => isHere(draft.id));
      else if (list()) later();
      return answer.ok;
    },
    [keep, later, letGoThere, without],
  );

  /** Makes a scheduled message a draft at its place instead, beside what is left there: the server does both in one
   * step or neither, so its words are never in two places, nor in none. said: what was written over it. */
  const instead = useCallback(async (item: Scheduled, said: Said = saidOf(item)) => {
    const place = placeKey(item.channel, item.thread);
    const answer = await callMethod("drafts.create", {
      destinations: JSON.stringify([item.thread ? { channel_id: item.channel, thread_ts: item.thread } : { channel_id: item.channel }]),
      text: said.text, blocks: said.blocks ?? "", join: "true", ...keptArgs(said.files), scheduled_message_id: item.id,
    });
    if (answer.ok) (waitsAgain(said.files), keep(answer.draft), wordsAgain(place), joinBox(place, said.files));
    return answer;
  }, [keep]);

  // The drafts in their boxes, and with them what was sent and isn't there yet, shown to be so wherever a draft is.
  const inBoxes = useMemo(
    () => (left.length === 0 ? drafts : Object.fromEntries(Object.entries(drafts).filter(([, draft]) => !left.some(({ sent }) => covers(sent, draft))))),
    [drafts, left],
  );
  const listed = useMemo(() => {
    if (left.length === 0) return inBoxes;
    const all = { ...inBoxes };
    for (const one of left) {
      const place = placeKey(one.sent.channel, one.sent.thread);
      all[all[place] ? `${place}#${one.client}` : place] = asDraft(one);
    }
    return all;
  }, [inBoxes, left]);

  /** Puts the words of a message left here back as the draft at its place, after what is written there; whether the server has them. */
  const takeIn = useCallback(
    async (sent: Unanswered): Promise<boolean> => {
      const there = current.current[placeNow(placeKey(sent.channel, sent.thread))];
      const destinations = JSON.stringify([sent.thread ? { channel_id: sent.channel, thread_ts: sent.thread } : { channel_id: sent.channel }]);
      const beside = there && !covers(sent, there) ? there : undefined;
      // With files, what is left there and they are kept whole: the server joins words alone.
      const whole = sent.files && {
        ...(sent.text.trim() ? joined(beside, sent.text, sent.blocks ?? "") : { text: beside?.text ?? "", blocks: beside ? blocksOf(beside) : "" }),
        ...keptArgs([...(beside?.files ?? []).filter((file) => !sent.files!.some((one) => one.id === file.id)), ...sent.files.map(asWaiting)]),
      };
      const answer = await callMethod("drafts.create", { destinations, ...(whole ?? { text: sent.text, blocks: sent.blocks ?? "", ...(there && !beside ? {} : { join: "true" }) }) });
      if (answer.ok) keep(answer.draft);
      return answer.ok;
    },
    [keep],
  );

  /** A message's words are its place's draft no more: it is sent, or deleted. */
  const letGoOf = useCallback((sent: Unanswered) => {
    const place = placeKey(sent.channel, sent.thread);
    void letGo(place, sent.at, (held) => covers(sent, fromHeld(place, held)));
    setDrafts((now) => Object.fromEntries(Object.entries(now).filter(([, draft]) => !covers(sent, draft))));
  }, []);

  /** Keeps the words written since at the place of a message left here, whose sending takes the draft there away. */
  const beside = useCallback(
    (sent: Unanswered) => {
      const place = placeKey(sent.channel, sent.thread);
      const there = current.current[placeNow(place)];
      return () => {
        letGoOf(sent);
        const now = current.current[placeNow(place)] ?? there;
        if (there && now && now.id === there.id && !covers(sent, now)) void save(sent.channel, sent.thread, now.text, blocksOf(now), false, now.files);
      };
    },
    [save, letGoOf],
  );

  const remove = useCallback(
    async (id: string) => {
      // One sent and left here: deleted, the draft holding its words goes with it.
      const one = sends.left.find(({ client }) => client === id);
      if (one) void sends.drop(id);
      // One that was here alone as it was listed is the one at its place, which the server may have by now.
      const there = Object.entries(current.current).find(([place, draft]) => (one ? covers(one.sent, draft) : draft.id === id || hereID(place) === id))?.[1];
      if (!there) return;
      const place = keptAt(there);
      const went = letGoThere(place, there, true);
      // Its files are out of its box too, wherever that opens next.
      clearBox(place);
      await went;
    },
    [letGoThere, sends],
  );

  /** The drafts of a conversation that goes by another ID (renumbered.ts) are by that one, here as on the server, and with
   * them what else this device keeps of it: the files begun in its box, and what was sent there. What is written before the
   * screens are drawn anew goes on from them too. */
  const move = useCallback(() => {
    (void settleKept(), void settleBegun(), void settleSends(), settleLeft());
    current.current = byNow(current.current);
    setDrafts(byNow);
  }, []);

  /** What the live line says of drafts, from this person's other devices. */
  const onEvent = useCallback(
    (event: { type: string; draft?: unknown; draft_id?: unknown; file_id?: unknown }) => {
      if (event.type === "draft_update" && event.draft) keep(event.draft as Raw);
      // A scheduled message that couldn't go is a draft again, its files with it.
      else if (event.type === "drafts_changed") void load(true);
      // One with a file deleted since is read anew without it.
      else if (event.type === "file_deleted" && Object.values(current.current).some((draft) => draft.files.some((file) => file.id === event.file_id))) void load();
      else if (event.type === "draft_delete" && typeof event.draft_id === "string") drop(event.draft_id);
    },
    [keep, drop, load],
  );

  return { drafts: inBoxes, listed, known, load, save, instead, takeIn, beside, letGoOf, remove, sendAgain: sends.again, onEvent, move, forget: drop };
}
