// A box's draft: what was left in it brought back, what is written in it
// kept on this device as it is typed and as the draft on the server a moment
// after it changes and at once as it is left, and nothing written anywhere
// lost between the two.
import { useEffect, useRef, useState, type RefObject } from "react";

import { bringIn, type Composing } from "./boxWords";
import { holdTyped, letGo, newBox } from "./deviceDrafts";
import { beside, canonical, joinWords } from "./joinedWords";
import { onLeaving } from "./leaving";
import { onePlace } from "./renumbered";
import { fromEditor, richBlocks, toEditor, toText, type RichElement } from "./richtext";
import { cardless } from "./serviceLinks";
import { cardlessIn, setCardless } from "./simpleLink";
import type { WaitingFile } from "./useAttachments";

// The places words were moved to as their drafts (onePlace), until the box there has them.
const movedTo = new Set<string>();
const movedHere = new Set<(place: string) => void>();
/** The draft at a place has words moved there (a message unsent, a scheduled one put back): its box takes them in, though
 * it had the very same before, sent since. */
export function wordsAgain(place: string) {
  const one = onePlace(place);
  movedTo.add(one);
  for (const heard of movedHere) heard(one);
}

// Each box that is written in, told of what goes to the server from what this device kept.
const boxes = new Set<(elements: RichElement[]) => void>();
/** Words kept on this device as they were typed go to the server as the drafts are read again: the box they were typed in
 * knows them as its own as they come back, however much is written in it by then. */
export function wordsGo(elements: RichElement[]) {
  for (const heard of boxes) heard(elements);
}
// The words sent lately: the first, cut off on its way, and the last few.
const lately = (all: RichElement[][]) => (all.length > 4 ? [all[0]!, ...all.slice(-3)] : all);

export function useBoxDraft(o: {
  editor: RefObject<HTMLDivElement | null>;
  composing: Composing;
  // The draft left here before (its rich text blocks), whether the drafts
  // are read yet, and where what is written goes; none for a box whose words
  // are no draft (an edit, a to-do).
  draft: unknown;
  draftsKnown?: boolean;
  onDraft?: (text: string, blocks: string, files: WaitingFile[]) => Promise<boolean> | void;
  // Where this device keeps the words of a box that isn't a conversation's or a thread's, as they are typed.
  onTyped?: (text: string, blocks: string, files: WaitingFile[]) => void;
  // The box is a window's field, whose words its button takes: given as they change, not a moment after.
  atOnce?: boolean;
  // Where the box writes (its conversation and thread): what it kept on this
  // device goes as it is taken to be sent.
  place?: string;
  names: Record<string, string>;
  // The names picked in the box, and more as a draft's come in with it.
  picked: RefObject<Record<string, string>>;
  onPicked: (more: Record<string, string>) => void;
  files: () => WaitingFile[];
  hasContent: () => boolean;
  onFilled: () => void;
  // Empties the box, its words now sent, scheduled or deleted elsewhere.
  onGone: () => void;
}) {
  const timer = useRef(0);
  const latest = useRef(o);
  latest.current = o;
  const touched = useRef(false);
  const [box] = useState(newBox);
  // What the box has held as a draft (saved or filled), keys in one order,
  // so its own drafts coming back are known.
  const known = useRef(new Set<string>());
  const mounted = useRef(true);
  const pending = useRef<(() => Promise<boolean> | void) | null>(null);
  // What the box last kept as its draft, to keep with a failed send's words.
  const lastKept = useRef<RichElement[] | null>(null);
  // The words the draft there has as the box knows it (kept from it, or
  // come into it), those sent to be it lately, the newest last — the answer
  // on its way, or lost —, and the last send, while it goes: what the server
  // and other devices go on from.
  const there = useRef<RichElement[] | null>(null);
  const sent = useRef<RichElement[][]>([]);
  const going = useRef<Promise<unknown> | null>(null);
  // What was kept on this device lately, keys in one order: read again as the
  // draft, or put on the server from there and said back, it is no other's words.
  const typed = useRef<string[]>([]);
  // Words on their way back into the box (boxWords.ts), till they are in it.
  const onTheWay = useRef<{ words: RichElement[]; after: boolean }[]>([]);
  const comes = (words: RichElement[], after = false) => {
    const one = { words, after };
    onTheWay.current.push(one);
    return () => void (onTheWay.current = onTheWay.current.filter((other) => other !== one));
  };

  // Words of the box with those on their way into it, where they will stand.
  const withThose = (own: RichElement[]) => {
    const above = onTheWay.current.filter((one) => !one.after).reduceRight((all, one) => joinWords(one.words, all), own);
    return onTheWay.current.filter((one) => one.after).reduce((all, one) => joinWords(all, one.words), above);
  };

  /** What the box holds, whenever that is asked for (written): the box, its names and files are this one's as they are now. */
  function reads() {
    const editor = o.editor.current, { picked, files } = latest.current;
    const written = () => {
      const own = fromEditor(editor!, picked.current ?? {}), elements = withThose(own);
      const text = toText(elements);
      return { own, elements, text, blocks: text.trim() ? JSON.stringify([{ type: "rich_text", elements }]) : "" };
    };
    return { editor, files, written };
  }
  /** What the box holds is on the device at once: a browser killed before the draft goes to the server keeps it
   * (deviceDrafts.ts) — a box of a conversation or a thread, "channel|thread", whose words are its draft there: before the drafts are read too. */
  function holds({ editor, files, written }: ReturnType<typeof reads>) {
    const { place, onTyped, draftsKnown } = latest.current, early = draftsKnown === false;
    if (!editor || !(onTyped ? !early : place?.includes("|"))) return;
    const { elements, text, blocks } = written();
    if (blocks) typed.current = [...typed.current, canonical(JSON.parse(blocks))].slice(-120);
    // As the drafts are read they go to the server, with what was there.
    if (blocks && early) sent.current = lately([...sent.current, elements]);
    if (onTyped) onTyped(text, blocks, files());
    else void holdTyped(place!, text, blocks, files(), box, early);
  }
  /** A word being put together in the box is on the device with the letters it has so far. */
  const making = () => void (latest.current.onDraft && holds(reads()));

  /** What is written is kept on this device as it changes, and as the draft here a moment after. */
  function keep() {
    const { onDraft, draftsKnown } = latest.current;
    touched.current = true;
    if (!onDraft) return;
    const now = reads(), { editor, files, written } = now;
    holds(now);
    if (draftsKnown === false) return;
    window.clearTimeout(timer.current);
    const save = () => {
      pending.current = null;
      if (!editor) return;
      const { own, elements, text, blocks } = written();
      if (blocks) known.current.add(canonical(JSON.parse(blocks)));
      lastKept.current = toText(own).trim() ? own : null;
      const words = blocks ? elements : [];
      sent.current = lately([...sent.current, words]);
      const went = Promise.resolve(latest.current.onDraft?.(text, blocks, files())).then((ok) => {
        if (ok !== false) (there.current = words, sent.current = sent.current.slice(sent.current.indexOf(words)));
        if (going.current === went) going.current = null;
        return ok !== false;
      });
      going.current = went;
      return went;
    };
    if (latest.current.atOnce) return void save();
    pending.current = save;
    timer.current = window.setTimeout(save, 800);
  }

  // Words moved here (wordsAgain) are the draft there now, as it says itself.
  const [moved, setMoved] = useState(0);
  useEffect(() => {
    const heard = (one: string) => latest.current.place !== undefined && one === onePlace(latest.current.place) && setMoved((times) => times + 1);
    movedHere.add(heard);
    return () => void movedHere.delete(heard);
  }, []);
  // What goes from here as it was typed in this box is its own; words another device's were put with are not, nor another tab's.
  useEffect(() => {
    const heard = (elements: RichElement[]) => {
      const words = canonical(richBlocks([{ type: "rich_text", elements }]));
      if (!typed.current.includes(words)) return;
      known.current.add(words);
      sent.current = lately([...sent.current, elements]);
    };
    boxes.add(heard);
    return () => void boxes.delete(heard);
  }, []);
  // The draft left here comes into the box, and so does one that arrives
  // later (read late, written on another device, an agent's words joined) —
  // in place of the box's words when it holds none the draft there didn't
  // have; words typed since staying, with the lines of the draft there that
  // neither they nor what they went on from have beside them (joinedWords.ts)
  // — so nothing written anywhere is lost or kept twice, the same as when it
  // is found as the drafts are read (deviceDrafts.ts). The box's own draft
  // coming back changes nothing.
  const ownNow = () => (o.editor.current && latest.current.hasContent() ? fromEditor(o.editor.current, latest.current.picked.current ?? {}) : []);
  const had = () => [...(there.current ? [there.current] : []), ...sent.current];
  // before: what the draft there may have of the box, as it came in the middle of a word. What the box kept since has the
  // words still on their way into it: gone by that, they would be its own, taken out of it, and never come.
  const comeIn = (elements: RichElement[], arrived: string, before?: RichElement[][]) => {
    const now = latest.current;
    const box = now.editor.current;
    if (!box) return;
    const own = ownNow();
    if (arrived === canonical(richBlocks(own.length ? [{ type: "rich_text", elements: own }] : []))) return;
    known.current.add(arrived);
    // In the middle of the first word typed here, the box isn't counted as written in yet.
    const stays = own.length > 0 && (before || (touched.current && toText(own) !== toText(there.current ?? [])));
    const { words, after } = stays ? beside(elements, own, before ?? had()) : { words: elements, after: false };
    there.current = elements;
    if (words.length > 0) {
      const html = toEditor(words, now.names);
      bringIn(box, html.html, !stays ? "instead" : after ? "after" : "before");
      setCardless(box, [...new Set([...cardlessIn(box), ...cardless(words)])]);
      now.onPicked(html.picked);
      now.onFilled();
    }
    if (stays) keep();
  };
  // The draft there gone — sent, scheduled or deleted on another device, in another tab, or by an agent —, a box that
  // holds just that is emptied: left in it, the same words would go twice. What was written on since stays, whole, and is
  // the draft anew. Words sent from this box are none of the draft's by now (taken).
  const wentAway = () => {
    if (!there.current?.length) return;
    const goes = () => o.composing.whenDone(() => {
      const was = there.current;
      if (!was?.length || richBlocks(latest.current.draft).length > 0 || pending.current || !o.editor.current || toText(ownNow()) !== toText(was)) return;
      // The same words may come back as the draft (a message unsent there): nothing of them is this box's any more.
      (there.current = null, lastKept.current = null, sent.current = [], typed.current = []);
      known.current.clear();
      latest.current.onGone();
    });
    if (going.current) void going.current.then(() => window.setTimeout(goes, 50));
    else goes();
  };
  useEffect(() => {
    const blocks = richBlocks(o.draft);
    const arrived = blocks.length > 0 ? canonical(blocks) : "";
    if (!arrived) return wentAway();
    // The box's own words again — unless they were moved back here, as a message unsent has them.
    const again = o.place !== undefined && movedTo.delete(onePlace(o.place));
    if (!again && (known.current.has(arrived) || typed.current.includes(arrived))) return;
    const elements = blocks.flatMap((block) => block.elements);
    // Come in the middle of a word, it never takes the place of the words it is in, and until the word is done it is
    // kept with them: what the box keeps meanwhile takes its place on the server.
    const before = o.composing.now() ? had() : undefined;
    const meanwhile = before && beside(elements, withThose(ownNow()), before);
    const isIn = meanwhile && comes(meanwhile.words, meanwhile.after);
    const come = () => o.composing.whenDone(() => (isIn?.(), comeIn(elements, arrived, before)));
    // What the box holds is on its way there: whether this was written knowing it shows with its answer, a moment after
    // which the draft there is this one still, or what the two made.
    if (going.current && !before) void going.current.then(() => window.setTimeout(() => canonical(latest.current.draft ?? null) === canonical(o.draft ?? null) && come(), 50));
    else come();
  }, [JSON.stringify(o.draft ?? null), moved]);
  // Leaving the box sends what is waiting to be kept, at once — the page
  // left behind or closing too.
  useEffect(() => {
    const now = () => {
      window.clearTimeout(timer.current);
      return pending.current?.();
    };
    const keeps = () => Boolean(latest.current.onDraft) && latest.current.draftsKnown !== false;
    // A box whose words are no draft holds them only here.
    const empty = () => !touched.current || !latest.current.hasContent();
    const off = onLeaving(() => (keeps() ? Promise.resolve(now()).then((there) => there !== false) : empty()),
      () => Boolean(latest.current.onDraft && latest.current.place?.includes("|")) || empty());
    const hidden = () => void (document.visibilityState === "hidden" && now());
    document.addEventListener("visibilitychange", hidden);
    window.addEventListener("pagehide", now);
    return () => {
      document.removeEventListener("visibilitychange", hidden);
      window.removeEventListener("pagehide", now);
      off();
      mounted.current = false;
      void now();
    };
  }, []);
  // What waited to be kept while the drafts weren't known is kept once they are.
  useEffect(() => {
    if (o.draftsKnown !== false && touched.current) keep();
  }, [o.draftsKnown]);

  /** The box taken to be sent: nothing of it waits to be kept, here or on
   * this device — a send that fails puts its words back to be kept anew. */
  const taken = () => {
    window.clearTimeout(timer.current);
    pending.current = null;
    lastKept.current = null;
    // What is written next goes on from nothing.
    (there.current = null, sent.current = [], typed.current = []);
    if (latest.current.place) void letGo(latest.current.place, Infinity, (held) => held.early === box);
  };
  /** Words coming back into the box, kept with what it holds from now on;
   * what is answered is called as they are in it, or the box is gone. */
  const comingBack = (words: RichElement[]) => {
    const isIn = comes(words);
    keep();
    return isIn;
  };
  return { keep, making, taken, comingBack, mounted, lastKept };
}
