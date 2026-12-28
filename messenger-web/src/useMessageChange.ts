// One message changed wherever it shows — the open conversation's list, its
// open thread, what is pinned there and what is saved (useMarks.ts) —, taken
// away, or put back where it stood (a reply in the conversation as one also
// sent there, out of it as one not) — and in what of them is being read
// meanwhile (useRedone.ts), so each may be done twice.
import { useCallback } from "react";

import type { ShownMessage } from "./Message";
import type { Change } from "./messageActions";
import type { Thread } from "./raw";
import type { Redone } from "./useRedone";

/** Changes the messages of the open conversation, and its open thread. */
export type ChangeMessages = (how: (now: ShownMessage[]) => ShownMessage[]) => void;
export type ChangeThread = Redone<Thread | null>["change"];

// A list with a message back in it by its time, in place of its mark where one stands.
export const backIn = (list: ShownMessage[], message: ShownMessage): ShownMessage[] =>
  [...list.filter((one) => one.ts !== message.ts), message].sort((a, b) => Number(a.ts) - Number(b.ts));

type Marks = { change: Change; putBack: (message: ShownMessage) => void };

export function useMessageChange(setMessages: ChangeMessages, setThread: ChangeThread, marks: Marks) {
  const change = useCallback<Change>((ts, how) => {
    const apply = (list: ShownMessage[]) =>
      list.flatMap((message) => {
        if (message.ts !== ts) return [message];
        const next = how(message);
        return next ? [next] : [];
      });
    setMessages(apply);
    setThread((open) => {
      if (!open) return open;
      const parent = open.parent.ts === ts ? how(open.parent) : open.parent;
      if (!parent) return null;
      return { ...open, parent, replies: apply(open.replies) };
    });
    marks.change(ts, how);
  }, []);
  const putBack = useCallback((message: ShownMessage) => {
    const reply = Boolean(message.thread) && message.thread !== message.ts;
    // A reply stands in the conversation only as one also sent there.
    if (!reply || message.subtype === "thread_broadcast") setMessages((now) => backIn(now, message));
    else setMessages((now) => (now.some((one) => one.ts === message.ts) ? now.filter((one) => one.ts !== message.ts) : now));
    setThread((now) => {
      if (!now) return now;
      if (reply && now.parent.ts === message.thread) return { ...now, replies: backIn(now.replies, message) };
      return now.parent.ts === message.ts ? { ...now, parent: message } : now;
    });
    marks.putBack(message);
  }, []);
  return { change, putBack };
}
