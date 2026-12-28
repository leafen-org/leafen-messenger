// What the reader has seen. A conversation's messages are read only while they
// are really before the reader: the messenger in front, and the list drawn on
// the screen — not behind a phone's list or another tab, not under a pane that
// has taken its place. That is asked here alone, of what is drawn, by all that
// reads a conversation or counts it: opening it, its newest message come to at
// the list's end, and what comes on the live line. Everywhere else what comes
// stays unread, counted and notified, until its messages are back. Esc alone,
// which says so, reads the conversation that stands on the screen on any of its
// tabs.
import { useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore, type RefObject } from "react";

type Box = RefObject<HTMLElement | null>;

function inFront() {
  return document.visibilityState === "visible" && document.hasFocus();
}

/** Whether the messenger is in front of the reader. */
export function useInFront(): boolean {
  const [here, setHere] = useState(inFront);
  useEffect(() => {
    const look = () => setHere(inFront());
    window.addEventListener("focus", look);
    window.addEventListener("blur", look);
    document.addEventListener("visibilitychange", look);
    return () => {
      window.removeEventListener("focus", look);
      window.removeEventListener("blur", look);
      document.removeEventListener("visibilitychange", look);
    };
  }, []);
  return here;
}

const stands = (box: Element | null) => Boolean(box?.isConnected && box.getClientRects().length > 0);
/** Whether an element is on the screen: drawn, and not under what has its place. */
const shows = (box: Element | null) => stands(box) && getComputedStyle(box!).visibility === "visible";

// The conversations' own lists drawn now: the open one's, the split view's
// beside it, an app's talk in a conversation's place.
type List = { channel: string; box: Box; atEnd: () => boolean };
const lists = new Set<List>();
const told = new Set<() => void>();
const tell = () => told.forEach((one) => one());
const shown = (channel: string) => [...lists].filter((one) => one.channel === channel && shows(one.box.current));

/** Whether a conversation's messages are on the screen. */
export const showing = (channel: string): boolean => shown(channel).length > 0;
/** Whether they are before the reader now. */
export const before = (channel: string): boolean => inFront() && showing(channel);
/** Whether the reader is at their end, seeing what comes as it comes. */
export const watching = (channel: string): boolean => inFront() && shown(channel).some((one) => one.atEnd());

/** Whether a conversation is what stands before the reader, whichever of its tabs shows: what Esc reads. */
export const standing = (channel: string): boolean => inFront() && shows(document.querySelector(`main[data-conversation="${CSS.escape(channel)}"]`));

/** The same as it changes: whether a conversation's messages are on the screen. */
export const useShowing = (channel: string): boolean =>
  useSyncExternalStore((hear) => (told.add(hear), () => void told.delete(hear)), () => showing(channel));

/** Whether an element is on the screen. What hides it is drawn by whatever
 * holds it, so it is looked at as that is drawn and as its size comes or goes.
 * It counts from the frame after, once it really was there: a list passed
 * through on the way to another conversation never was. */
function useShows(box: Box): boolean {
  const [on, setOn] = useState(false);
  const now = useRef({ on: false, frame: 0, watched: null as Element | null, sized: undefined as ResizeObserver | undefined });
  const look = useRef(() => {
    const own = now.current;
    const set = (next: boolean) => {
      cancelAnimationFrame(own.frame);
      own.frame = 0;
      if (next !== own.on) setOn((own.on = next));
    };
    if (!shows(box.current)) set(false);
    else if (!own.on && !own.frame) own.frame = requestAnimationFrame(() => set(shows(box.current)));
  });
  useEffect(() => {
    const own = now.current;
    look.current();
    if (own.watched === box.current) return;
    own.sized?.disconnect();
    own.sized = new ResizeObserver(look.current);
    if (box.current) own.sized.observe(box.current);
    own.watched = box.current;
  });
  useEffect(() => () => (cancelAnimationFrame(now.current.frame), now.current.sized?.disconnect()), []);
  return on;
}

/** Whether an element is before the reader: on the screen, the messenger in front. */
export function useBefore(box: Box): boolean {
  const on = useShows(box);
  return useInFront() && on;
}

/**
 * Says a list's newest message (its ts) is seen while the list is before the
 * reader and at its end. Answers whether it is before them, and what to call
 * when the list is scrolled.
 */
export function useSeen(o: {
  box: Box;
  newest?: string;
  atEnd: () => boolean;
  onSeen?: (ts: string) => void;
  // The conversation whose own messages the list has, and what hears of them
  // coming before the reader (true) and leaving the screen for something else
  // (false) — not as a pane covers them, nor as another window is in front.
  channel?: string;
  onShown?: (on: boolean) => void;
}) {
  const { box, channel } = o;
  const on = useShows(box);
  const here = useInFront() && on;
  const latest = useRef({ ...o, here });
  latest.current = { ...o, here };
  const look = () => {
    const now = latest.current;
    if (now.here && now.newest && now.atEnd()) now.onSeen?.(now.newest);
  };
  useLayoutEffect(() => {
    if (!channel) return;
    const own: List = { channel, box, atEnd: () => latest.current.atEnd() };
    lists.add(own);
    tell();
    return () => {
      lists.delete(own);
      tell();
    };
  }, [channel]);
  // Whether it had been before the reader when it left.
  const was = useRef(false);
  const left = () => {
    if (was.current) latest.current.onShown?.(false);
    was.current = false;
  };
  useEffect(() => {
    tell();
    // Covered by a pane, it is there still.
    if (!on && !stands(box.current) && !box.current?.closest(".m-panel")?.querySelector(":scope > .m-thread")) left();
  }, [on]);
  useEffect(() => {
    if (here) (was.current = true), latest.current.onShown?.(true);
  }, [here, channel]);
  useEffect(() => left, []);
  useEffect(look, [o.newest, here]);
  return { here, look };
}
