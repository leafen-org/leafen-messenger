// How many messages wait unread in each conversation, and how many call on the
// reader there: as the server counts them, and as what the live line tells and
// what the reader does change that. An answer asked for before such a change
// knows nothing of it, and never takes it back: a conversation read while the
// counts were on their way stays read, and what came to one since is added.
import { useMemo, useRef, useState } from "react";

import type { Counts } from "./raw";

/** The counts as the server read them; latest: each counted conversation's newest message then. */
export type Counted = { waiting: Counts; calling: Counts; latest: Record<string, string> };

/** What waits before it was first read: not known, unlike nothing waiting. */
export const UNKNOWN: Counts = {};

// putBack: the conversations that wait as many as they were said to — marked unread — with nothing come to them since.
type Both = { unread: Counts; mentioned: Counts; putBack: ReadonlySet<string> };
const NONE: ReadonlySet<string> = new Set();
type Come = { ts: string; named: boolean };
// What changed since a reading was asked for: all of it read; so many said to be in one; what came to one after that.
type Since = { none: boolean; said: Map<string, { unread: number; mentioned?: number }>; come: Map<string, Come[]> };

export type UnreadCounts = ReturnType<typeof useUnreadCounts>["counts"];

export function useUnreadCounts() {
  const [shown, show] = useState<Both>({ unread: UNKNOWN, mentioned: {}, putBack: NONE });
  const now = useRef(shown);
  const readings = useRef(new Set<Since>());
  const latest = useRef<Counted["latest"]>({});
  const counts = useMemo(() => {
    const put = (next: Both) => next !== now.current && show((now.current = next));
    const add = (to: Both, channel: string, come: Come[]): Both => ({
      unread: { ...to.unread, [channel]: (to.unread[channel] ?? 0) + come.length },
      mentioned: { ...to.mentioned, [channel]: (to.mentioned[channel] ?? 0) + come.filter((one) => one.named).length },
      putBack: come.length && to.putBack.has(channel) ? new Set([...to.putBack].filter((id) => id !== channel)) : to.putBack,
    });
    const say = (to: Both, channel: string, unread: number, mentioned?: number): Both => {
      const calls = mentioned ?? to.mentioned[channel] ?? 0;
      if ((to.unread[channel] ?? 0) === unread && (to.mentioned[channel] ?? 0) === calls) return to;
      return { unread: { ...to.unread, [channel]: unread }, mentioned: { ...to.mentioned, [channel]: calls }, putBack: new Set([...to.putBack, channel]) };
    };
    return {
      /** So many wait in a conversation, and so many of them call on the reader (as before, where that isn't said). */
      say: (channel: string, unread: number, mentioned?: number) => {
        for (const since of readings.current) {
          since.come.delete(channel);
          since.said.set(channel, { unread, mentioned: mentioned ?? since.said.get(channel)?.mentioned });
        }
        put(say(now.current, channel, unread, mentioned));
      },
      /** A message came to one, and wasn't seen; whether only the server knows how many call on the reader there now: it was
       * marked unread before, which says how many wait and not how many of those call on them. */
      came: (channel: string, ts: string, named: boolean): boolean => {
        // Counted already by an answer that overtook the line.
        if (Number(ts) <= Number(latest.current[channel] ?? 0)) return false;
        const ask = now.current.putBack.has(channel);
        for (const since of readings.current) since.come.set(channel, [...(since.come.get(channel) ?? []), { ts, named }]);
        put(add(now.current, channel, [{ ts, named }]));
        return ask;
      },
      /** One that waited was taken back; whether only the server knows what waits now: some called on the reader, or a count
       * asked for before it went is on its way, which knows nothing of that. */
      gone: (channel: string): boolean => {
        const { unread, mentioned } = now.current;
        const left = Math.max(0, (unread[channel] ?? 0) - 1);
        const ask = readings.current.size > 0 || (mentioned[channel] ?? 0) > 0;
        for (const since of readings.current) {
          since.come.delete(channel);
          since.said.set(channel, { unread: left });
        }
        put(say(now.current, channel, left));
        return ask;
      },
      /** All of them read; what puts them back as they were. */
      none: () => {
        const was = now.current;
        for (const since of readings.current) (since.none = true), since.said.clear(), since.come.clear();
        put({ unread: {}, mentioned: {}, putBack: NONE });
        return () => {
          for (const since of readings.current) for (const id of Object.keys(was.unread)) since.said.set(id, { unread: was.unread[id], mentioned: was.mentioned[id] ?? 0 });
          put(was);
        };
      },
      of: (channel: string) => now.current.unread[channel] ?? 0,
      /** A reading begins: gives what puts its answer on the screen, none where it failed. */
      begin: () => {
        const since: Since = { none: false, said: new Map(), come: new Map() };
        readings.current.add(since);
        return (read?: Counted) => {
          readings.current.delete(since);
          if (!read) return;
          latest.current = read.latest;
          let next: Both = since.none ? { unread: {}, mentioned: {}, putBack: NONE } : { unread: read.waiting, mentioned: read.calling, putBack: NONE };
          for (const [channel, one] of since.said) next = say(next, channel, one.unread, one.mentioned);
          for (const [channel, come] of since.come)
            next = add(next, channel, since.none || since.said.has(channel) ? come : come.filter((one) => Number(one.ts) > Number(read.latest[channel] ?? 0)));
          put(next);
        };
      },
    };
  }, []);
  return { ...shown, counts };
}
