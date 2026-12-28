// Opening a message's thread beside its conversation: the pane opens at once
// with the message as the list has it, and its replies come into it as they
// are read, page by page. One whose first message isn't in the list (a link
// to a reply, a thread of before) opens once it is read. Opened by a link to a
// reply, it opens at that one. One that stands open is read again where it
// stands, as the live line comes back.
import { useCallback, useLayoutEffect, useRef, type MutableRefObject } from "react";

import type { Conversation, ShownMessage } from "./Frame";
import type { Jump } from "./listPlaces";
import { conversationCovered } from "./paneRoom";
import { leave } from "./phone";
import type { RawMessage, Thread } from "./raw";
import { readThread } from "./useHistory";
import type { Redone } from "./useRedone";

/** Whether a message is one of a thread's, as far as it was read. */
export const inThread = (thread: Thread, ts: string) => [thread.parent, ...thread.replies].some((one) => one.ts === ts);

/** Whether a thread open is another's than a message's: none of its, nor opened at it. */
export const threadElsewhere = (thread: Thread | null, ts: string) => Boolean(thread && thread.at?.ts !== ts && !inThread(thread, ts));

/** A message gone to in the conversation is seen there: another's thread standing over it — as the screen now is, drawn
 * for that — gives way, and one beside it stays. Gone to by what stands in a thread, that thread gives way wherever it
 * is, a step of the browser's back (leaves: the message it was pressed in, the one gone to). */
export function useGivesWay(jump: Jump | undefined, thread: Thread | null, o: { pending: { current: string }; close: () => void }) {
  useLayoutEffect(() => {
    if (jump && !o.pending.current && threadElsewhere(thread, jump.ts) && conversationCovered()) o.close();
  }, [jump?.n]);
  return (from: string, channel: string, ts: string) => {
    if (!thread || !inThread(thread, from) || !threadElsewhere(thread, ts)) return;
    leave({ channel, ts: from, thread: thread.parent.ts });
    o.close();
  };
}

export function useThreadOpen(o: {
  currentRef: MutableRefObject<Conversation | null>;
  threadRef: MutableRefObject<Thread | null>;
  thread: Redone<Thread | null>;
  shown: (raw: RawMessage) => ShownMessage;
  /** A message of the open conversation's list. */
  inList: (ts: string) => ShownMessage | undefined;
  /** The pane opened: what stood in its place gives way. */
  opened: () => void;
  failed: (why: string) => void;
}) {
  const latest = useRef(o);
  latest.current = o;
  // The one asked for last: one read late doesn't open over it.
  const wanted = useRef("");
  /** Opens a message's thread, at a reply of it where one is named; again: the one that stands open read again, which stays
   * as it was where it can't be. What was read of it, null when there is none, undefined when it couldn't be read or
   * another is open by then. */
  return useCallback(async (ts: string, reply = "", again = false): Promise<Thread | null | undefined> => {
    const { currentRef, threadRef, thread, shown, inList, opened, failed } = latest.current;
    const open = currentRef.current;
    if (!open) return;
    if (!again) wanted.current = ts;
    const parent = inList(ts);
    const standing = threadRef.current?.parent.ts === ts;
    const at = reply && reply !== ts ? { ts: reply } : undefined;
    if (parent && !standing) thread.set({ parent, replies: [], reading: true, at });
    else if (standing && at) thread.set((now) => now && { ...now, at });
    const here = Boolean(parent) || standing;
    if (here && !again) opened();
    const reading = thread.begin();
    // What was read so far, with what was done to the thread since. Not read to its end, replies there already stay after it.
    // A pane closed meanwhile, or another thread opened in it, stays so.
    const put = (read: Thread) =>
      thread.set((now) => {
        if (now?.parent.ts !== ts) return here || wanted.current !== ts ? now : reading.so({ ...read, at });
        const last = Number(read.replies.at(-1)?.ts ?? 0);
        const rest = read.reading || read.stopped ? now.replies.filter((one) => Number(one.ts) > last) : [];
        return reading.so({ ...read, at: now.at, replies: [...read.replies, ...rest] });
      });
    const read = await readThread(open.id, ts, shown, here && !again ? put : undefined);
    reading.over();
    if (currentRef.current?.id !== open.id || (again ? read.why : wanted.current !== ts)) return;
    if (read.thread) {
      put(read.thread);
      if (!here) opened();
    } else if (read.why) {
      // Not read at all: said in the pane, where reading it again is offered.
      if (here) thread.set((now) => (now?.parent.ts === ts ? { ...now, reading: undefined, stopped: read.why } : now));
      else failed(read.why);
    } else if (here) thread.set((now) => (now?.parent.ts === ts ? null : now));
    return read.thread ?? (read.why ? undefined : null);
  }, []);
}
