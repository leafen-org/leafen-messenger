// How far the reader has read each conversation, told to the server as they
// see it (seen.ts; leftMarks.ts): only ever on — a late word never takes them back — and
// back on one way alone, marking a message unread, which then stays until
// they open the conversation again.
import { useRef } from "react";

import { sayWhy } from "./act";
import { tellAllRead, tellRead } from "./leftMarks";
import { before } from "./seen";
import type { UnreadCounts } from "./unreadCounts";

export function useReading(o: {
  counts: UnreadCounts;
  // Keeps where one was read to, or that all were read ("").
  setRead: (channel: string, ts?: string) => void;
}) {
  const marked = useRef(new Map<string, string>());
  const held = useRef(new Set<string>());
  const clear = (channel: string) => o.counts.say(channel, 0, 0);
  return {
    /** A conversation opened anew: what was marked unread in it is read again. */
    opened: (channel: string) => {
      held.current.delete(channel);
      marked.current.delete(channel);
    },
    /** A message marked unread: the conversation, with so many unread, waits to be opened again; what undoes it. */
    hold: (channel: string, unread: number) => {
      const was = o.counts.of(channel);
      held.current.add(channel);
      o.counts.say(channel, Math.max(1, unread));
      return () => {
        held.current.delete(channel);
        o.counts.say(channel, was);
      };
    },
    /** Whether the conversation stays unread, marked so. */
    waits: (channel: string) => held.current.has(channel),
    /** A conversation's newest message, seen: only while its messages are before the reader. */
    seen: (channel: string, ts: string) => {
      if (held.current.has(channel) || !before(channel)) return;
      clear(channel);
      if (Number(ts) <= Number(marked.current.get(channel) ?? 0)) return;
      marked.current.set(channel, ts);
      o.setRead(channel, ts);
      void tellRead(channel, ts).then((told) => {
        // Refused: told again as the next one is seen.
        if (!told.ok && marked.current.get(channel) === ts) marked.current.delete(channel);
      });
    },
    /** Esc: one conversation read to its newest message (latest). */
    toEnd: (channel: string, latest: string) => {
      held.current.delete(channel);
      clear(channel);
      o.setRead(channel, latest);
      void tellRead(channel, latest).then((told) => !told.ok && sayWhy(told.error));
    },
    /** ⇧Esc: every conversation read to its end, and all that called on the reader; what takes it back. */
    all: () => {
      const back = o.counts.none();
      o.setRead("");
      const takeBack = tellAllRead();
      return () => (back(), takeBack());
    },
  };
}
