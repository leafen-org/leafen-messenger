// Where a conversation opens, as the reader chose (환경설정 › 읽음으로 표시):
// where they last read, its new messages under the "새 항목" line — or, with
// nothing new, where they were in it (listPlaces.ts) —, the conversation read
// at once (as it comes); at the newest, read at once; or at the newest with
// what they haven't seen kept unread until the line has been on screen. One
// behind something else — a phone's list, a page, another tab — waits as it is:
// it is opened so once its messages come to the screen, and again as they come
// back to it with more waiting.
import { useRef, useState } from "react";

import { useSignedInID } from "./kept";
import { keptFrom, keptPage } from "./keptPages";
import { letGoOfPlace, placeIn, type Jump } from "./listPlaces";
import { prefNow } from "./myPrefs";
import { isNews } from "./quietLines";
import type { RawChannel } from "./raw";
import { before, showing } from "./seen";
import type { NewFrom } from "./MessageList";
import { HALF } from "./useHistory";
import { justBefore, unreadFrom } from "./unreadMarks";

export function useReadStart(o: {
  history: {
    messages: { ts: string; user: string; subtype?: string }[];
    behind?: boolean;
    first: (channel: string) => Promise<unknown | null>;
    fromRead: (channel: string, read: string) => Promise<string | null>;
  };
  raw: (channel: string) => RawChannel | undefined;
  waiting: (channel: string) => number;
  openID: () => string | undefined;
  setJump: (jump: Jump) => void;
  seen: (channel: string, ts: string) => void;
  toEnd: (channel: string, ts: string) => void;
  hold: (channel: string, unread: number) => () => void;
  opened: (channel: string) => void;
  // Whether it was marked unread, and not opened since.
  waits: (channel: string) => boolean;
}) {
  const me = useSignedInID();
  // The line: in which conversation, after which message read.
  const [line, setLine] = useState<{ channel: string; after: string; marked?: boolean } | null>(null);
  // Which conversation was opened last, and how far it had been read then.
  const [opened, setOpened] = useState({ channel: "", read: "" });
  // Conversations kept unread until their line is seen.
  const held = useRef(new Set<string>());
  // The one opened while another window was in front: read once this one is.
  const behind = useRef("");
  // The one whose messages are not on the screen: opened as they come to it.
  const away = useRef("");
  const open = async (channel: string) => {
    const how = prefNow("read_start");
    const raw = o.raw(channel);
    const read = raw?.last_read ?? "";
    const after = o.waiting(channel) > 0 && Number(read) > 0 ? read : "";
    setLine(after ? { channel, after } : null);
    setOpened({ channel, read });
    // Kept unread from the press on: what was kept of it shows before the server answers.
    if (how === "newest_keep" && after) held.current.add(channel);
    else held.current.delete(channel);
    behind.current = "";
    away.current = showing(channel) ? "" : channel;
    const toLine = () => o.setJump({ ts: "new-line", n: Date.now(), top: true });
    // Kept from before, its new messages show under the line at once: there already as the page comes.
    const there = how === "" && Boolean(after) && keptFrom(channel, after, HALF).length > 0;
    if (there) toLine();
    // Left higher up with nothing come since, it shows there (useListPlace.ts): read around that, where it is above what is kept.
    const place = how === "" && !after ? placeIn(channel, () => raw?.latest_ts) : undefined;
    if (!place) letGoOfPlace(channel);
    const from = how === "" && after ? after : place && !keptPage(channel).some((one) => one.ts === place.ts) ? place.ts : "";
    let came: unknown = from && (await o.history.fromRead(channel, from));
    if (came && after && !there) toLine();
    if (!came && came !== null) came = await o.history.first(channel);
    // What didn't come, and what the reader went past, they haven't seen.
    if (came === null || o.openID() !== channel) return;
    const latest = raw?.latest_ts;
    if (how === "newest_keep" && after) return;
    if (latest && before(channel)) o.seen(channel, latest);
    else behind.current = channel;
  };
  const unmarked = (channel: string) => setLine((now) => (now?.channel === channel && now.marked ? null : now));
  return {
    open,
    /** The open conversation's messages came before the reader, or left the
     * screen for something else (seen.ts). */
    shown: (channel: string, on: boolean) => {
      if (!on) return void (away.current = channel);
      const back = away.current === channel;
      away.current = "";
      // Marked unread and gone from, it is read as any other opened again.
      if (back && o.waiting(channel) > 0) return (o.opened(channel), void open(channel));
      const latest = behind.current === channel && !held.current.has(channel) && o.raw(channel)?.latest_ts;
      behind.current = "";
      if (latest) o.seen(channel, latest);
    },
    /** A message of it gone to: it opens there, not at its line. */
    goesTo: () => void (away.current = ""),
    /** The read message the open conversation's line comes after, if it has
     * one, and whether the reader put it there, marking a message unread. */
    lineIn: (channel?: string): NewFrom | undefined =>
      channel && line?.channel === channel ? { ...line, onRead: () => (setLine(null), o.toEnd(channel, o.raw(channel)?.latest_ts ?? line.after)) } : undefined,
    /** How far the open conversation had been read as it was opened. */
    openedAt: (channel?: string) => (channel && opened.channel === channel ? opened.read : undefined),
    /** The conversation one was marked unread in, its line still there. */
    marked: line?.marked ? line.channel : undefined,
    /** A message marked unread: what others wrote from it on waits again,
     * under the line where it is open — from the last of theirs before it,
     * where it is the reader's own; read up to when, and what undoes it — null
     * where nobody did. */
    mark: (channel: string, ts: string) => {
      const here = o.openID() === channel;
      const after = justBefore(here ? unreadFrom(o.history.messages, ts, me) : ts);
      const others = o.history.messages.filter((one) => Number(one.ts) > Number(after) && isNews(one, me)).length;
      if (here && others === 0 && !o.history.behind) return null;
      const undo = o.hold(channel, here ? Math.max(1, others) : 1);
      if (here) setLine({ channel, after, marked: true });
      return { after, newest: o.raw(channel)?.latest_ts, undo: () => (undo(), unmarked(channel)) };
    },
    /** Marked unread from elsewhere, the reader's activity or another window:
     * it waits here too, until it is opened again; or read there to its end. */
    told: (channel: string, after: string, unread: number) => {
      if (unread === 0) return o.waits(channel) ? (o.opened(channel), unmarked(channel)) : undefined;
      o.hold(channel, unread);
      if (o.openID() === channel) setLine({ channel, after, marked: true });
    },
    /** Whether the conversation stays unread for now. */
    holds: (channel: string) => held.current.has(channel),
    /** ⌘J: the open conversation brought to its line, where it has one. */
    toLine: (channel: string) => line?.channel === channel && o.setJump({ ts: "new-line", n: Date.now(), top: true }),
    /** The line taken away (Esc read the conversation). */
    clearLine: () => setLine(null),
    /** Its line seen: read from now on. */
    lineSeen: (channel: string) => {
      if (!held.current.delete(channel)) return;
      const latest = o.raw(channel)?.latest_ts;
      if (latest) o.seen(channel, latest);
    },
  };
}
