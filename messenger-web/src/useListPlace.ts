// Where the reader is in a conversation's list, kept as it changes: older
// messages put above keep them where they were; a new one below brings them
// along while they are at the end (or wrote it), and is counted while they
// read further up; pictures and previews loading don't move them; a message
// gone to comes to the middle; a conversation gone back to is where they left
// it (listPlaces.ts).
import { useEffect, useLayoutEffect, useRef, useState } from "react";

import { saidOfOwn } from "./aloneLines";
import { goToPlace, keepPlace, letGoOfPlace, placeIn, rowOf, type Jump } from "./listPlaces";
import type { ShownMessage } from "./Message";
import { newestThere, rowKey } from "./outgoing";
import { useSeen } from "./seen";
import { overHead } from "./threadEnd";

// How near the end counts as at it.
const NEAR = 40;
const left = (list: HTMLElement) => list.scrollHeight - list.scrollTop - list.clientHeight;
// How long what it holds is still loading may move a list just brought somewhere, and what the reader does to go on from there.
const SETTLES_MS = 3000;
const GOES_ON = ["wheel", "touchstart", "pointerdown", "keydown"] as const;

export function useListPlace(o: {
  messages: ShownMessage[];
  key: string;
  me: string;
  start: boolean;
  behind: boolean;
  jump?: Jump;
  onOlder?: () => Promise<void>;
  onNewer?: () => Promise<void>;
  onSeen?: (ts: string) => void;
  onShown?: (on: boolean) => void;
  /** Each scroll of what is drawn, by how much. */
  onMoved?: (by: number) => void;
  /** The conversation whose own list it is, its place kept; none for one only looked at. */
  channel?: string;
}) {
  const { messages, key, behind, jump, channel: kept } = o;
  const end = useRef<HTMLDivElement>(null);
  const box = useRef<HTMLDivElement>(null);
  // The list's edges and size as last drawn.
  const drawn = useRef({ key: "", read: false, first: "", last: "", lastAt: "", height: 0, room: 0, top: 0, behind: false });
  const jumped = useRef("");
  // Whether the reader is at the newest message: they stay at it as a
  // picture or a link's preview loads, the box below grows or the window
  // narrows, until they scroll up themselves.
  const atEnd = useRef(true);
  // What came below while they read further up: how many, and the first.
  const [below, setBelow] = useState({ count: 0, first: "" });
  const newest = newestThere(messages)?.ts;
  // Brings a list just opened where it was left again, or the message just gone to, for as long as what is above that still loads.
  const stand = useRef<(() => void) | null>(null);
  // Where the reader is, for when they come back to it. What came below unseen is news to them still.
  const keep = (list: HTMLElement, news = below.count > 0) => {
    // None of its messages here yet, or the list not on the screen: it stays as it was.
    if (!kept || !newest || list.clientHeight === 0) return;
    if (left(list) < NEAR && !behind) letGoOfPlace(kept);
    else keepPlace(kept, list, news ? undefined : behind ? "" : newest);
  };
  // At the end, and nothing holds the list short of it (toEnd).
  const endShown = () => Boolean(atEnd.current && box.current && left(box.current) < NEAR);
  const { here, look } = useSeen({ box, newest, atEnd: () => endShown() && !drawn.current.behind, onSeen: o.onSeen, channel: o.channel, onShown: o.onShown });
  const toEnd = () => {
    const list = box.current;
    if (!list || !atEnd.current || drawn.current.behind) return;
    // One of them being changed, its box taller than its words were, isn't sent over the list's head for it.
    const over = overHead(list) ?? Infinity, was = list.scrollTop;
    end.current?.scrollIntoView({ block: "end" });
    if (list.scrollTop > over) list.scrollTop = Math.max(was, over);
  };
  useEffect(() => {
    const list = box.current;
    if (!list) return;
    const sized = new ResizeObserver(() => {
      drawn.current.room = list.clientHeight;
      toEnd();
    });
    sized.observe(list);
    // The room its end mark keeps under the last message, as a card over the list's bottom comes and goes (early.css).
    if (end.current) sized.observe(end.current, { box: "border-box" });
    // What a message or the welcome gets once it is read (the card of a canvas it links to) makes the list taller, not its box.
    const grown = new MutationObserver(() => list.scrollHeight !== drawn.current.height && (stand.current ?? toEnd)());
    grown.observe(list, { childList: true, subtree: true });
    list.addEventListener("load", toEnd, true);
    return () => {
      sized.disconnect();
      grown.disconnect();
      list.removeEventListener("load", toEnd, true);
    };
  }, []);
  const older = () => {
    const list = box.current;
    if (!list || o.start || !o.onOlder) return;
    if (list.scrollTop < 400 || list.scrollHeight <= list.clientHeight) void o.onOlder();
  };
  const newer = () => {
    const list = box.current;
    if (!list || !behind || !o.onNewer) return;
    if (left(list) < 400) void o.onNewer();
  };
  useLayoutEffect(() => {
    const list = box.current;
    if (!list) return;
    const first = messages[0]?.ts ?? "";
    const lowest = messages.at(-1);
    const last = lowest ? rowKey(lowest) : "";
    const before = drawn.current;
    const goTo = jump ? `${key}|${jump.ts}|${jump.n}` : "";
    // Just opened: its messages come now for the first time — or the last conversation's stand here still, or what is on its way alone.
    const opened = before.key !== key || !before.read;
    let news = below.count > 0;
    const row = jump && jumped.current !== goTo ? rowOf(list, jump.ts, jump.near === key) : null;
    const target = jump?.day ? row?.closest<HTMLElement>(".m-day-rows") : row;
    if (before.key !== key) setBelow({ count: 0, first: "" });
    if (target || opened) stand.current = null;
    if (target) {
      // Pictures above it that load later, and the channel's welcome over its
      // first message, would push it out of view: it is brought back as each
      // comes, for a few seconds or until the reader scrolls.
      const keep = () => (stand.current === keep ? target.scrollIntoView({ block: jump?.top || jump?.day ? "start" : "center" }) : stop());
      const stop = () => {
        if (stand.current === keep) stand.current = null;
        list.removeEventListener("load", keep, true);
        list.removeEventListener("wheel", stop);
      };
      stand.current = keep;
      keep();
      list.addEventListener("load", keep, true);
      list.addEventListener("wheel", stop, { once: true });
      window.setTimeout(stop, 3000);
      jumped.current = goTo;
      atEnd.current = left(list) < NEAR;
    } else if (opened) {
      const place = kept ? placeIn(kept, (ts) => (messages.some((message) => message.ts === ts) ? newest : undefined)) : undefined;
      atEnd.current = !place || !goToPlace(list, place);
      if (atEnd.current) end.current?.scrollIntoView({ block: "end" });
      else if (place) stand.current = () => void goToPlace(list, place);
    } else if (last === before.last && first !== before.first && before.height) {
      list.scrollTop = list.scrollHeight - before.height + before.top;
    } else if (last === before.last && stand.current) {
      stand.current();
    } else if (first === before.first && before.behind) {
      // Newer messages read on below the reader stay below.
    } else if (last !== before.last) {
      // What was last may be gone (deleted, or a send refused): then what is newer than it was.
      const was = messages.findIndex((message) => rowKey(message) === before.last);
      const came = was >= 0 ? messages.slice(was + 1) : messages.filter((message) => Number(message.ts) > Number(before.lastAt));
      // Files sent leave the reader where they read; words sent take them to the end.
      const others = came.filter((message) => message.user !== o.me && !saidOfOwn(message));
      if (came.some((message) => message.user === o.me && !message.files?.length)) {
        atEnd.current = true;
        end.current?.scrollIntoView({ block: "end" });
      } else toEnd();
      if (atEnd.current) stand.current = null;
      if (!endShown() && others.length > 0) {
        news = true;
        setBelow((now) => ({ count: now.count + others.length, first: now.first || others[0]!.ts }));
      }
    } else toEnd();
    drawn.current = { key, read: Boolean(newest), first, last, lastAt: lowest?.ts ?? "", height: list.scrollHeight, room: before.room, top: list.scrollTop, behind };
    if (!opened) keep(list, news);
    older();
    newer();
  }, [messages, key, o.start, jump]);
  useEffect(() => {
    const list = box.current, own = stand.current;
    if (!list || !own) return;
    const stop = () => {
      if (stand.current === own) stand.current = null;
      window.clearTimeout(late);
      list.removeEventListener("load", again, true);
      for (const kind of GOES_ON) list.removeEventListener(kind, stop);
    };
    const again = () => (stand.current === own ? own() : stop());
    const late = window.setTimeout(stop, SETTLES_MS);
    list.addEventListener("load", again, true);
    for (const kind of GOES_ON) list.addEventListener(kind, stop, { passive: true });
    return stop;
  }, [key, messages.length === 0]);
  return {
    box,
    end,
    /** Whether the list is before the reader (seen.ts). */
    here,
    below: below.count,
    /** To the first message that came below, as the pill says. */
    toNew: () => {
      const first = rowOf(box.current, below.first);
      (first ?? end.current)?.scrollIntoView({ block: first ? "start" : "end" });
      setBelow({ count: 0, first: "" });
    },
    /** The pill's ✕: what came is read without going to it. */
    dismiss: () => {
      setBelow({ count: 0, first: "" });
      if (box.current) keep(box.current, false);
      if (newest) o.onSeen?.(newest);
    },
    onScroll: () => {
      const list = box.current;
      if (list) {
        // A scroll of the reader's own: what the list holds is as tall as it was, and so is the list —
        // the box below growing moves it by a hair before it is brought along (sized).
        if (list.scrollHeight === drawn.current.height && list.clientHeight === drawn.current.room) {
          atEnd.current = left(list) < NEAR;
          if (list.scrollTop !== drawn.current.top) stand.current = null;
          o.onMoved?.(list.scrollTop - drawn.current.top);
        }
        drawn.current = { ...drawn.current, height: list.scrollHeight, top: list.scrollTop };
        if (endShown() && below.count > 0) setBelow({ count: 0, first: "" });
        keep(list);
      }
      older();
      newer();
      look();
    },
  };
}
