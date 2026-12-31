// What is written in the new message's window, kept: on this device as it is
// typed, with whom it goes to, so a page gone at once has it as the window
// opens again; and as the window is left, as the draft of the conversation it
// was going to — or here for the next time while that is nobody yet.
import { useEffect, useRef, useState } from "react";

import { callMethod } from "./api";
import { holdNewMessage, letGo, NEW_MESSAGE, newMessageHeld } from "./deviceDrafts";
import type { Person } from "./Frame";
import { onLeaving } from "./leaving";
import { clearBox, type WaitingFile } from "./useAttachments";
import type { Draft } from "./useDrafts";

// to: whom it goes to, by their IDs, or the channel's.
type Written = { text: string; blocks: string; files: WaitingFile[]; to?: string[] };
// What was left in the window that is no draft anywhere: nobody chosen, or not kept there.
let leftHere: Written | null = null;
onLeaving(() => leftHere === null);
const hasWords = (what: Written | null): what is Written => what !== null && (what.text.trim() !== "" || what.files.length > 0);

export function useNewMessageKept(o: {
  chosen: Person[];
  // The channel it goes to, "" for none.
  channel: string;
  people: Person[];
  isChannel: (id: string) => boolean;
  // The reader's drafts, once they are read.
  drafts?: Record<string, Draft>;
  saveDraft: (channel: string, thread: string, text: string, blocks: string, files: WaitingFile[]) => Promise<boolean>;
  comeBack: (people: Person[], channel: string) => void;
  // Whether another is begun already, its words or whom it goes to: what was left waits for the next time then.
  begun: () => boolean;
}) {
  // What was left is in the box again as the window opens.
  const [left, setLeft] = useState(() => leftHere);
  const written = useRef<Written | null>(left);
  const going = useRef({ gone: false, sent: false });
  const now = useRef(o);
  now.current = o;
  const to = () => (now.current.channel ? [now.current.channel] : now.current.chosen.map((person) => person.id));

  // When this device last kept it, 0 where it couldn't.
  const [savedAt, setSavedAt] = useState(0);
  const keepHere = async () => {
    const what = written.current, at = Date.now();
    if (going.current.sent) return;
    if (hasWords(what) && !(await holdNewMessage(what.text, what.blocks, what.files, to()))) return setSavedAt(0);
    if (!hasWords(what)) void letGo(NEW_MESSAGE);
    setSavedAt(at);
  };
  const target = to().join(",");
  useEffect(() => {
    if (hasWords(written.current)) void keepHere();
    else setSavedAt(target ? Date.now() : 0);
  }, [target]);

  // It comes back with whom it was going to: all of them, or none.
  const comeBack = ({ to: ids = [] }: Written) => {
    const people = ids.flatMap((id) => o.people.find((person) => person.id === id) ?? []);
    if (ids.length === 1 && o.isChannel(ids[0]!)) o.comeBack([], ids[0]!);
    else if (ids.length > 0 && people.length === ids.length) o.comeBack(people, "");
  };
  const known = Boolean(o.drafts);
  useEffect(() => {
    if (leftHere) return comeBack(leftHere);
    if (!known) return;
    let alive = true;
    void newMessageHeld(() => alive && !hasWords(written.current) && to().length === 0 && !now.current.begun()).then((held) => {
      if (!held) return;
      const { text, blocks, files = [] } = held;
      // Put on the server as its page went, it is a draft there.
      const there = Object.values(now.current.drafts ?? {}).some((one) => `\n${one.text.trim()}`.endsWith(`\n${text.trim()}`) && files.every((file) => one.files.some((other) => other.id === file.id)));
      if (there) return void letGo(NEW_MESSAGE);
      written.current = { text, blocks, files, to: held.to };
      setLeft(written.current);
      comeBack(written.current);
    });
    return () => {
      alive = false;
    };
  }, [known]);

  // As it is left — a send that failed after the window was gone, too.
  const keepLeft = useRef(async () => true);
  keepLeft.current = async () => {
    const what = written.current, ids = to(), { channel } = now.current;
    leftHere = null;
    if (going.current.sent || !hasWords(what)) return true;
    written.current = null;
    const opened = !channel && ids.length > 0 ? await callMethod("conversations.open", { users: ids.join(",") }) : null;
    const id = channel || (opened?.ok ? opened.channel?.id : undefined);
    const kept = id ? await now.current.saveDraft(id, "", what.text, what.blocks, what.files) : false;
    if (kept) (clearBox(NEW_MESSAGE), void letGo(NEW_MESSAGE));
    else leftHere = { ...what, to: ids };
    return kept;
  };
  useEffect(() => {
    going.current.gone = false;
    const off = onLeaving(() => keepLeft.current(), () => going.current.sent || !hasWords(written.current));
    return () => {
      off();
      going.current.gone = true;
      // After the box itself has handed over its last words.
      window.setTimeout(() => void keepLeft.current(), 0);
    };
  }, []);

  return {
    left,
    savedAt,
    onDraft: (text: string, blocks: string, files: WaitingFile[]) => {
      written.current = { text, blocks, files };
      void (going.current.gone ? keepLeft.current() : keepHere());
    },
    /** On this device at each key, and at each letter of a word being put together; that it is kept there is said a moment after. */
    onTyped: (text: string, blocks: string, files: WaitingFile[]) => {
      if (going.current.gone || going.current.sent) return;
      const what = (written.current = { text, blocks, files });
      void (hasWords(what) ? holdNewMessage(text, blocks, files, to()) : letGo(NEW_MESSAGE));
    },
    /** It went: nothing of it is kept as what was left. */
    sent: () => void (going.current.sent = true),
  };
}
