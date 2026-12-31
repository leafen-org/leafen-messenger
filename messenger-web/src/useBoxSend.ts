// What a message box holds, taken to go: sent or scheduled, with its files, or
// saved as the message edited, the box emptied only once it is on its way,
// and put back — or kept as that place's draft, the box gone — when it didn't
// go, so it is never lost. Composer.tsx is the box itself.
import { useRef, type Dispatch, type MutableRefObject, type RefObject, type SetStateAction } from "react";

import { mayCallAll } from "./askCall";
import { KEPT, mayShare, reachOf } from "./askShare";
import { BOX_LIMIT } from "./boxLimit";
import { caretToEnd, giveBack, type Composing } from "./boxWords";
import type { Conversation } from "./Frame";
import { joinWords } from "./joinedWords";
import { ByPlace } from "./renumbered";
import { openSnippet } from "./snippetKeys";
import { fromEditor, toText, trimmedStart, type RichElement } from "./richtext";
import type { Said } from "./scheduled";
import { besideBox, type SentFile, type ShownFile } from "./sendFiles";
import { commandIn, saidHere, type SlashBox } from "./slash";
import type { Soon, WithFiles } from "./useAlsoChannel";
import type { TakenFiles, useAttachments } from "./useAttachments";
import type { useBoxDraft } from "./useBoxDraft";
import { withGiven, type WaitingFile } from "./waitingFiles";

/** Why what a box held didn't go, and which command (its "/" and name) where it was one. */
export type Failed = { why: string; command?: string };

// Why a send failed at a place whose box had gone by then (another
// conversation opened), told when the box there opens again.
export const failedAt = new ByPlace<Failed>();

/** What a box held, taken to be sent — with putting it back, saying why,
 * when it didn't go — or that it was empty, or refused (too long) and kept. */
// What a window's own button takes from its box: its words, and the files put in it where it takes files.
export type Taken = { text: string; blocks: string; restore: (why: string) => void; files?: SentFile[] } | "empty" | "refused";
// The same still in the box, with emptying it, and its words as written, for
// what decides whether they are a command; put back, which command it was.
type Held = (Omit<Exclude<Taken, string>, "restore"> & { restore: (why: string, command?: string) => void; empty: () => void; typed: string }) | "empty" | "refused";

/** What a sent message edited in place says now, with the files it is to have and those new as this page shows them. */
export type MessageEdits = (text: string, blocks: string | undefined, files: WaitingFile[], shown: ShownFile[], alsoChannel: boolean) => Promise<string | null>;
// What a scheduled message being edited does, with the files it goes with.
export type ScheduledEdits = (said: Said) => Promise<string | null>;

export function useBoxSend(o: {
  editor: RefObject<HTMLDivElement | null>;
  // The names picked, and those typed whole.
  settled: () => Record<string, string>;
  setPicked: Dispatch<SetStateAction<Record<string, string>>>;
  // Empties the box as its words are taken, and whether it holds any.
  emptied: () => void;
  hasContent: () => boolean;
  composing: Composing;
  kept: ReturnType<typeof useBoxDraft>;
  keepDraft: () => void;
  files: () => WaitingFile[];
  attach: ReturnType<typeof useAttachments>;
  me: string;
  alsoChannel: boolean;
  setReady: (ready: boolean) => void;
  setOver: (over: number) => void;
  setFailed: (failed: Failed | null) => void;
  setCustom: (custom: boolean) => void;
  current?: Conversation;
  // It writes in the thread of a comment, which is in no conversation.
  comment?: boolean;
  place?: string;
  // What it sends waits for its files on their way up, the box free meanwhile.
  waits: boolean;
  onSend?: (text: string, alsoChannel: boolean, blocks?: string) => Promise<string | null> | void;
  onSendFiles?: (text: string, blocks: string | undefined, what: Soon<WithFiles>) => Promise<string | null>;
  onSchedule?: (what: Soon<Said>, at: Date) => Promise<string | null> | void;
  onDraft?: (text: string, blocks: string, files: WaitingFile[]) => Promise<boolean> | void;
  slash?: SlashBox;
  takeRef?: MutableRefObject<(() => Taken) | null>;
  // A window's field: what wasn't kept is back in it as it was written, no line under it for words to come.
  field?: boolean;
  editing?: { onSave: ScheduledEdits; onSendNow: ScheduledEdits; onToDraft?: ScheduledEdits };
  inlineEdit?: { onSave: MessageEdits };
}) {
  const { editor, kept, composing, attach, current } = o;
  // What came back here once the box was gone, as it was written one after another.
  const backHere = useRef<RichElement[]>([]);
  // What its cards of canvases and lists give the people it goes to, first.
  const giveRef = useRef<(() => (() => Promise<string | null>) | null) | null>(null);

  // What the box holds, as rich text blocks and their text, with emptying it
  // and a way to put it back when sending it failed; the canvases and lists put
  // in it (put) go in its words, as their links. A message over the most it
  // may hold is refused here, the box kept.
  function held(anyLength = false, put: WaitingFile[] = []): Held {
    const box = editor.current;
    if (!box) return "empty";
    const named = o.settled();
    const elements = fromEditor(box, named);
    const text = toText(elements);
    const writes = text.trim() || elements.some((element) => element.type === "rich_text_divider");
    const links = put.some((one) => one.given);
    if (!writes && !links) return "empty";
    if (text.length > BOX_LIMIT && !anyLength) return (o.setOver(text.length - BOX_LIMIT), "refused");
    const written = box.innerHTML;
    const keep = o.onDraft;
    // Sent without the spaces it begins with, its text as its blocks.
    const going = links ? withGiven(writes ? trimmedStart(elements) : [], put) : trimmedStart(elements);
    const said = toText(going);
    const blocks = JSON.stringify([{ type: "rich_text", elements: going }]);
    const place = o.place;
    const empty = () => {
      kept.taken();
      o.emptied();
    };
    // A send that failed puts what was written back — above what has been
    // written since, once no word is being put together there, or, the box
    // gone (another conversation opened), as that place's draft — so it is
    // never lost.
    const restore = (why: string, command?: string) => {
      // One kept back by its sender says nothing went wrong.
      const failed = why && why !== KEPT ? { why, command } : null;
      const isBack = kept.mounted.current ? kept.comingBack(elements) : undefined;
      composing.whenDone(() => {
        isBack?.();
        if (!kept.mounted.current || !editor.current) {
          backHere.current = joinWords(backHere.current, elements);
          const all = joinWords(backHere.current, kept.lastKept.current ?? []);
          keep?.(toText(all), JSON.stringify([{ type: "rich_text", elements: all }]), o.files());
          if (place && failed) failedAt.set(place, failed);
          return;
        }
        giveBack(editor.current, written, o.field || command !== undefined);
        o.setPicked((now) => ({ ...named, ...now }));
        o.setReady(Boolean(writes));
        o.setFailed(failed);
        o.keepDraft();
      });
    };
    return { text: said.trim() ? said : "---", blocks, restore, empty, typed: text };
  }
  // Begins what is done with the box's words, and empties the box only then:
  // whatever goes wrong with the box, the words are on their way already.
  function hand<Answer>(words: Held, begin: () => Promise<Answer>): Promise<Answer> {
    const going = begin();
    if (typeof words !== "string") words.empty();
    return going;
  }

  if (o.takeRef) {
    o.takeRef.current = () => {
      // Its files go with its words once all are up; one going up, or one that didn't, keeps all here.
      if (attach.has && (attach.busy || attach.failed)) return "refused";
      const words = held();
      if (words === "refused" || !attach.has) return (typeof words !== "string" && words.empty(), words);
      const files = attach.files(), box = attach.take(), had = words === "empty" ? null : words;
      had?.empty();
      box.gone();
      return { text: had?.text ?? "", blocks: had?.blocks ?? "", files, restore: (why) => (box.back(), had ? had.restore(why) : o.setFailed({ why })) };
    };
  }

  // What went another way than as a message — a command that ran, a message scheduled — is a draft here no more; words
  // written since are, or are about to be, the draft in its place.
  const noDraft = () => void (o.hasContent() || o.onDraft?.("", "", attach.waiting()));

  // The box's words made a snippet (⇧⌘Enter, + › 텍스트 코드조각): out of the
  // box at once, and back in it — or kept as its place's draft, the box gone —
  // unless the snippet is made, so they are never lost; it goes where the box
  // writes, its thread too, unless another place is chosen.
  const sendHere = o.takeRef ? undefined : o.onSendFiles;
  const snippet = sendHere && (() => {
    const text = editor.current?.innerText.replace(/\n$/, "") ?? "", words = held(true);
    if (typeof words !== "string") words.empty();
    const lent = typeof words !== "string" && text.trim() !== "";
    // Back, the caret is at their end, where writing goes on.
    const back = () => {
      if (typeof words === "string") return;
      words.restore(KEPT);
      requestAnimationFrame(() => editor.current && (editor.current.focus(), caretToEnd(editor.current)));
    };
    const threadTs = o.place?.split("|")[1] || undefined;
    openSnippet({ text: lent ? text : "", back, current, thread: Boolean(threadTs) || Boolean(o.comment), threadTs, send: (words, blocks, files, shown) => sendHere(words, blocks, { files, shown }) });
  });

  // Said in the box, or as it opens again.
  function saysWhy(why: string) {
    if (why === KEPT) return;
    if (kept.mounted.current) o.setFailed({ why });
    else if (o.place) failedAt.set(o.place, { why });
  }
  // Whether the files put in the box may go: one that isn't up, and is on its way no more, says so; one on its way is
  // waited for, out of the box, by a conversation's message or a thread's, and holds any other in its box.
  function filesMayGo(): boolean {
    if (attach.failed) o.setFailed({ why: "upload_failed" });
    return !attach.failed && (!attach.busy || o.waits);
  }
  // The box's words and files handed on together, back in it — or kept as its place's draft — when that went wrong.
  async function handAll(words: Held, begin: (files: TakenFiles | null, waits: boolean) => Promise<string | null | void | undefined>): Promise<boolean> {
    // Whether it waits is known as it is taken: a file may have come up while its writer was asked whether to share it.
    const files = attach.has ? attach.take() : null, waits = Boolean(files && !files.isUp());
    o.setFailed(null);
    const going = hand(words, () => begin(files, waits));
    // Sent while its files go up, it is no draft here: what is written next is.
    if (waits) noDraft();
    const why = await going;
    if (!why) return (files?.gone(), true);
    if (typeof words !== "string") (files?.back(), words.restore(why));
    else filesBack(files, why);
    return false;
  }
  // Files that went with no words, back in the box or its place's draft beside what is written since.
  function filesBack(files: TakenFiles | null, why: string) {
    files?.back();
    if (kept.mounted.current) o.keepDraft();
    else {
      const since = joinWords(backHere.current, kept.lastKept.current ?? []);
      o.onDraft?.(toText(since), since.length > 0 ? JSON.stringify([{ type: "rich_text", elements: since }]) : "", o.files());
    }
    saysWhy(why);
  }
  // What goes with files, once they are all up.
  function onceUp<What extends object>(files: TakenFiles | null, words: Held, what: () => What): Soon<What> {
    if (!files || files.isUp()) return what();
    const up = files.up(typeof words === "string" ? { text: "", blocks: "" } : { text: words.text, blocks: words.blocks });
    return async () => ((await up) ? what() : "upload_failed");
  }

  // Whether its words may go: asked where they call everyone in a large channel, the words in the box meanwhile.
  async function mayCall(later = false): Promise<boolean> {
    const words = current?.kind === "channel" ? held() : "empty";
    return typeof words === "string" || !saidHere(words.typed) || mayCallAll(words.text, current!.id, later);
  }

  // What it says and goes with, to be sent later.
  const saidOf = (words: Exclude<Held, "refused">, files: WaitingFile[]): Said => ({
    text: words === "empty" ? "" : words.text, blocks: words === "empty" ? undefined : words.blocks, files, broadcast: o.alsoChannel,
  });

  async function send(how: "save" | "now" | "draft" = "save") {
    // What goes is all that is in the box, or nothing: a file that isn't
    // up, or words too long, stop it there.
    if (attach.has && !filesMayGo()) return;
    const edit = o.editing;
    if (attach.has && !edit && attach.shares() && current && !(await mayShare("file", reachOf(current)))) return;
    if (o.inlineEdit) {
      if (!(await attach.describe("save"))) return;
      const words = held(), files = o.files(), shown = attach.shown(o.me), { onSave } = o.inlineEdit;
      if (words === "refused" || (words === "empty" && files.length === 0)) return;
      return void handAll(words, () => (words === "empty" ? onSave("", undefined, files, shown, o.alsoChannel) : onSave(words.text, words.blocks, files, shown, o.alsoChannel)));
    }
    const give = giveRef.current?.();
    if (give && current && !(await mayShare("canvas", reachOf(current)))) return;
    if (how !== "draft" && !(await mayCall(edit && how === "save"))) return;
    if (how !== "draft" && !(await attach.describe(edit && how === "save" ? "save" : "sendWord"))) return;
    if (edit) {
      const words = held(), waiting = o.files();
      if (words === "refused" || (words === "empty" && waiting.length === 0)) return;
      const run = how === "now" ? edit.onSendNow : (how === "draft" && edit.onToDraft) || edit.onSave;
      return void handAll(words, async () => (await give?.()) ?? (await run(saidOf(words, waiting))));
    }
    if (attach.has && o.onSendFiles) {
      const words = held(false, o.files()), sendFiles = o.onSendFiles;
      if (words === "refused") return;
      const text = words === "empty" ? "" : words.text, blocks = words === "empty" ? undefined : words.blocks;
      let pictures: ReturnType<TakenFiles["pictures"]> = [];
      const went = await handAll(words, async (files, waits) => {
        const why = await give?.();
        if (why) return why;
        if (!files || files.isLinks()) return o.onSend?.(text, o.alsoChannel, blocks);
        return sendFiles(text, blocks, onceUp(files, words, () => {
          pictures = files.pictures();
          files.handed();
          return { files: waits ? besideBox(files.files()) : files.files(), shown: files.shown(o.me) };
        }));
      });
      return went ? void attach.remind(pictures) : undefined;
    }
    const taken = held();
    if (typeof taken === "string") return;
    const command = o.slash?.run(taken.typed);
    if (command !== undefined) {
      const why = await hand(taken, async () => command);
      // A command that ran is no draft here, as a sent message isn't; one that didn't is put back as it was.
      if (why) taken.restore(why, commandIn(taken.typed));
      else noDraft();
      return;
    }
    const why = await hand(taken, async () => (give && (await give())) ?? o.onSend?.(taken.text, o.alsoChannel, taken.blocks));
    if (why) taken.restore(why);
  }

  // Files let go to be shared as they are: a message of their own, the box left as it is.
  async function shareNow(given: File[]) {
    const sendFiles = o.onSendFiles;
    if (!sendFiles || (current && !(await mayShare("file", reachOf(current))))) return;
    const files = attach.beside(given);
    if (!(await attach.describe("sendWord", files.at))) return filesBack(files, KEPT);
    let pictures: ReturnType<TakenFiles["pictures"]> = [];
    const why = await sendFiles("", undefined, onceUp(files, "empty", () => {
      pictures = files.pictures();
      files.handed();
      return { files: besideBox(files.files()), shown: files.shown(o.me) };
    }));
    if (!why) return (files.gone(), void attach.remind(pictures));
    filesBack(files, why);
  }

  async function schedule(at: Date) {
    o.setCustom(false);
    if (attach.has && !filesMayGo()) return;
    if (attach.shares() && current && !(await mayShare("file", reachOf(current)))) return;
    const give = giveRef.current?.();
    if (give && current && !(await mayShare("canvas", reachOf(current)))) return;
    if (!(await mayCall(true)) || !(await attach.describe("schedule"))) return;
    const words = held();
    let waited = false;
    if (words === "refused" || (words === "empty" && !attach.has)) return;
    const went = await handAll(words, async (files, waits) => {
      waited = waits;
      return (give && (await give())) ?? o.onSchedule?.(onceUp(files, words, () => saidOf(words, files?.waiting() ?? [])), at);
    });
    if (went && !waited) noDraft();
  }

  return { send, schedule, shareNow, giveRef, snippet };
}
