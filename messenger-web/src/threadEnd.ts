// A thread opens at its end, its last reply and the whole box after it in sight, or whole where it fits; one read higher
// up on this screen opens where it was read (listPlaces.ts), or from the first of what others said since. Read to its end
// it stays there as a reply comes, the last ones grow — kept for later, reacted to, a picture loading —, the box does or
// the pane gets lower: they stay in sight, and the box after them. One read higher up stays where it is, till something
// is written in its box: that brings the box back whole, the button that sends it too.
import { useEffect, useLayoutEffect, useRef, type RefObject } from "react";
import { imeComposing } from "@leafen/shared-web/fieldKeyBoundary";

import { goToPlace, keepPlace, keptPlace, letGoOfPlace, rowOf } from "./listPlaces";
import type { ShownMessage } from "./Message";
import { newestThere } from "./outgoing";

// How far a thread's last reply goes on under the pane's foot, its box or what stands in the box's place after it.
const FOOT = ":scope > :is(.m-composer, .m-archived-bar, .m-join-card)";
const lastUnder = (list: HTMLElement) =>
  ((list.querySelector(FOOT)?.previousElementSibling ?? list.lastElementChild)?.getBoundingClientRect().bottom ?? 0) - list.getBoundingClientRect().bottom;
const toEnd = (list: HTMLElement) => void (list.scrollTop = list.scrollHeight);
/** How far a list may be scrolled with the box of a message in it being changed still in sight, its top just under the
 * list's head; undefined with none being changed, or one the reader has scrolled over the head already. */
export function overHead(list: HTMLElement): number | undefined {
  const edited = list.querySelector(".m-message .m-composer");
  const top = edited ? edited.getBoundingClientRect().top - list.getBoundingClientRect().top : -1;
  return top < 0 ? undefined : list.scrollTop + top - 8;
}
// How long what comes late into an opened thread — a picture, a card — is made room for.
const SETTLES_MS = 3000;

// How near its end a thread is left at it.
const NEAR = 40;
/** Its end, or as near it as leaves the first of what came in sight, the line over it too. */
function toFirstOf(list: HTMLElement, came: string) {
  toEnd(list);
  const row = rowOf(list, came), line = row?.previousElementSibling, first = line?.matches(".m-new-line") ? line : row;
  if (first) list.scrollTop += Math.min(0, first.getBoundingClientRect().top - list.getBoundingClientRect().top - 8);
}

/** Opens a thread (place) once its replies are read (whole): at the reply it was opened at (at), where the reader left
 * it, from the first of what others said since, or at its end; left there as its pictures and cards come, till the
 * reader does something in it. Answers what keeps where they are, for each scroll. */
export function useOpensThread(body: RefObject<HTMLDivElement | null>, whole: boolean, place: string,
  o: { at?: { ts: string }; replies: ShownMessage[]; me?: string; atEnd: () => boolean }): () => void {
  const latest = useRef(o);
  latest.current = o;
  // The thread that stands where it opened, and its newest reply the reader knows of: there as it opened, or come to since.
  const stands = useRef({ place: "", known: "" });
  const keep = () => {
    const list = body.current, now = latest.current, newest = newestThere(now.replies)?.ts;
    if (!list || !newest || stands.current.place !== place || list.clientHeight === 0) return;
    if (now.atEnd()) stands.current.known = newest;
    if (list.scrollHeight - list.scrollTop - list.clientHeight < NEAR) letGoOfPlace(place);
    else keepPlace(place, list, stands.current.known);
  };
  const { at } = o;
  useLayoutEffect(() => {
    const list = body.current;
    if (!whole || !list) return;
    const { replies, me } = latest.current, left = keptPlace(place);
    const came = left && replies.find((one) => Number(one.ts) > Number(left.newest) && one.user !== me && !one.ephemeral);
    const settle = () => {
      const to = at && list.querySelector(`[data-ts="${at.ts}"]`);
      if (to) to.scrollIntoView({ block: "center" });
      else if (came) toFirstOf(list, came.ts);
      else if (!left || !goToPlace(list, left)) toEnd(list);
    };
    settle();
    stands.current = { place, known: newestThere(replies)?.ts ?? "" };
    keep();
    const grows = new ResizeObserver(settle);
    for (const row of list.children) if (!row.matches(".m-composer")) grows.observe(row);
    const done = () => {
      window.clearTimeout(late);
      grows.disconnect();
      for (const kind of DOES) list.removeEventListener(kind, done);
    };
    const late = window.setTimeout(done, SETTLES_MS);
    for (const kind of DOES) list.addEventListener(kind, done, { passive: true });
    return () => {
      done();
      stands.current.place = "";
    };
  }, [whole, place, at]);
  return keep;
}

/** Opens a list of replies at its end each time, wherever it was left (a call's window). */
export function useOpensAtEnd(body: RefObject<HTMLDivElement | null>, whole: boolean, place: string) {
  useOpensThread(body, whole, `end|${place}`, { replies: [], atEnd: () => false });
}

const DOES = ["wheel", "touchstart", "pointerdown", "keydown"] as const;

/** Keeps a thread's list, its replies read (whole), at its end while it is there. inList: its box is in the list;
 * place: the thread. */
export function useKeptAtEnd(body: RefObject<HTMLDivElement | null>, whole: boolean, inList: boolean, place: string) {
  useEffect(() => {
    const list = body.current;
    if (!whole || !list) return;
    // Its end is measured against where it was before, so a scroll not yet told doesn't make it seem away from it; all
    // of one that fits is its end.
    let tall = list.scrollHeight, high = list.clientHeight;
    const grew = () => {
      const was = Math.abs(tall - high - list.scrollTop) < 2, grown = list.scrollHeight - tall + high - list.clientHeight;
      (tall = list.scrollHeight), (high = list.clientHeight);
      if (grown <= 0) return;
      // At its end, or with its last reply at the foot of the pane.
      const under = lastUnder(list), by = was ? grown : under > 0 && under <= grown + 1 ? under : 0;
      // A reply being edited isn't sent over the pane's head.
      list.scrollTop = Math.max(list.scrollTop, Math.min(list.scrollTop + by, overHead(list) ?? Infinity));
    };
    const itsBox = () => list.querySelector<HTMLElement>(":scope > .m-composer");
    // Nothing moves under a word an input method is putting together.
    const written = (event: Event) => {
      const box = itsBox();
      if (box?.contains(event.target as Node) && !imeComposing(event as InputEvent) && box.offsetHeight < list.clientHeight) toEnd(list);
    };
    const sized = new ResizeObserver(grew), box = itsBox();
    sized.observe(list);
    if (box) sized.observe(box);
    // The room under the last reply, as a card over it comes and goes (early.css).
    const foot = list.querySelector(":scope > .m-messages-foot");
    if (foot) sized.observe(foot, { box: "border-box" });
    const grown = new MutationObserver(grew);
    grown.observe(list, { childList: true, subtree: true });
    list.addEventListener("load", grew, true);
    list.addEventListener("input", written);
    list.addEventListener("compositionend", written);
    return () => {
      sized.disconnect();
      grown.disconnect();
      list.removeEventListener("load", grew, true);
      list.removeEventListener("input", written);
      list.removeEventListener("compositionend", written);
    };
  }, [whole, inList, place]);
}
