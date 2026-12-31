// Words that come into a box from elsewhere than its writer's hands: those of
// a message that wasn't sent, a draft read late or written on another device.
// They come in here alone, so one writing never finds what they write broken:
//
// - Never while a Korean, Chinese or Japanese word is being put together: its
//   letters are the input method's, and the box changed under it ends the word
//   half made (안녕 coming out as ㅇ ㅏ녕) or drops it. They come once it is done.
// - Beside the box's lines, never in their place: the lines written stay the
//   very ones they were, the caret in them. Only an empty box is filled, and
//   one that holds nothing but what came before gives way (instead).
import { fieldGivesUp } from "@leafen/shared-web/fieldKeyBoundary";
import { keyboardAnew } from "@leafen/shared-web/keyboardAnew";
import { useRef, type KeyboardEvent } from "react";

import type { MouseEvent, RefObject } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";

import { caretInto } from "./editing";
import { phoneKeys } from "./phone";

const linesOf = (html: string): ChildNode[] => {
  const held = document.createElement("template");
  held.innerHTML = html;
  return [...held.content.childNodes];
};

// Whether a box, or a line, holds nothing: no words, and nothing that stands for some.
export const isEmpty = (box: HTMLElement) => !box.textContent?.replace(/\u200b/g, "") && box.dataset.kind !== "divider" && !box.querySelector('img, a, [data-emoji], [data-variable], [data-kind="divider"]');

/** Puts the caret at the end of the box's last line, inside it, where the box is being written in. */
export function caretToEnd(box: HTMLElement) {
  if (document.activeElement !== box) return;
  let end: HTMLElement = box;
  while (end.lastElementChild && /^(DIV|UL|OL|LI|PRE|BLOCKQUOTE)$/.test(end.lastElementChild.tagName)) end = end.lastElementChild as HTMLElement;
  caretInto(end);
}

/** Where a caret in a box is — the top of its line, and how far across from the window's start —, or the end of the
 * box's words with no caret in it. Between two things it is at the later, after the last at that one's end. */
export function caretPlace(box: HTMLElement, caret: Range | null): { top: number; start: number } {
  let at: Node = caret?.endContainer ?? box, offset = caret?.endOffset ?? box.childNodes.length, past = false;
  while (at.childNodes.length > 0) {
    past = offset >= at.childNodes.length;
    at = at.childNodes[offset] ?? at.lastChild!;
    offset = past ? (at.nodeValue?.length ?? at.childNodes.length) : 0;
  }
  const range = document.createRange(), held = at instanceof HTMLElement && at.tagName !== "BR" ? at : (at.parentElement ?? box);
  if (at instanceof Text) {
    range.setStart(at, offset);
    // On a line with nothing in it yet, the caret is where the break that ends that is.
    if (range.getClientRects().length === 0) range.setEnd(at, Math.min(offset + 1, at.length));
  }
  const drawn = [...range.getClientRects()].at(-1) ?? (at instanceof Element ? at : held).getBoundingClientRect();
  const { start, end } = sidesOf(drawn), seen = box.getBoundingClientRect(), high = parseFloat(getComputedStyle(held).lineHeight) || drawn.height;
  const top = Math.min(drawn.top, (drawn.top + drawn.bottom - high) / 2);
  return { top: Math.max(Math.min(top, seen.bottom - high), seen.top), start: past && !(at instanceof Text) ? end : start };
}

/** Goes on writing in a box after a press beside its words: the caret stays where it is, or comes to their end where
 * the box wasn't being written in. */
export function writeOn(box: HTMLElement) {
  if (document.activeElement === box) return;
  const kept = box.contains(window.getSelection()?.anchorNode ?? null);
  box.focus();
  if (!kept) caretToEnd(box);
}

/** A press on a tools row's own ground, beside its buttons, goes on writing in the box: the caret stays where it
 * is, or comes to the end of the words where the box wasn't being written in. */
export function blankPressed(event: { target: EventTarget; preventDefault: () => void }, box: HTMLElement | null) {
  if (!box || !(event.target instanceof Element) || event.target.getAttribute("role") !== "toolbar") return;
  event.preventDefault();
  writeOn(box);
}

/** A card under a box's words taken away by its ✕ leaves the keys in the box, to send what is left with Enter: pressed,
 * the ✕ takes none; done by the keys, it gives them back. */
export const cardTaken = (box: RefObject<HTMLElement | null>) => ({
  onMouseDown: (event: MouseEvent) => taking(event.target) && event.preventDefault(),
  onClick: (event: MouseEvent) => taking(event.target) && !phoneKeys() && box.current && writeOn(box.current),
});
const taking = (on: EventTarget) => on instanceof Element && on.closest(".m-attached-remove") !== null;

/** Puts lines (their HTML) in a box before or after the ones written there,
 * those and the caret left as they are; or in their place, the caret at the
 * end — as an empty box is always filled. */
export function bringIn(box: HTMLElement, html: string, where: "before" | "after" | "instead") {
  const lines = linesOf(html);
  if (lines.length === 0) return;
  if (where === "before" && !isEmpty(box)) return box.prepend(...lines);
  if (where === "after" && !isEmpty(box)) return box.append(...lines);
  box.replaceChildren(...lines);
  caretToEnd(box);
  keyboardAnew(box);
}

// Where the words given back to a box end.
const given = new WeakMap<HTMLElement, ChildNode>();

/** The box's words are taken to be sent: what was given back to it went with them, though the line it ended in stays. */
export const boxTaken = (box: HTMLElement) => void given.delete(box);

/** Puts the lines of a message that wasn't sent back in its box, as they were
 * written one after another: under those given back before it, and above what
 * is being written there now — or the empty line the caret is in, where the
 * next words go, not onto the end of these. A command that didn't run (asWas)
 * is written on: in a box still empty it stands as it was, the caret at its end. */
export function giveBack(box: HTMLElement, html: string, asWas = false) {
  if (asWas && isEmpty(box)) return bringIn(box, html, "instead");
  const lines = linesOf(html);
  while (lines.length > 1 && lines[lines.length - 1] instanceof HTMLElement && isEmpty(lines[lines.length - 1] as HTMLElement)) lines.pop();
  const last = lines[lines.length - 1];
  if (!last) return;
  const before = given.get(box);
  if (before?.parentNode === box) before.after(...lines);
  else if (isEmpty(box) && document.activeElement !== box) box.replaceChildren(...lines);
  else box.prepend(...lines);
  given.set(box, last);
}

// Some browsers (Chrome on Linux) end a word with nothing and put its letters
// in a moment after, as an input of its own: how long that is waited for.
const LETTERS_MS = 100;

/** Whether a word is being put together in a box, and what waits for it to be done. */
export function useComposing() {
  const word = useRef(false);
  const letters = useRef(0);
  const waiting = useRef<(() => void)[]>([]);
  return useRef({
    /** Whether a word is being put together now. */
    now: () => word.current,
    begun: () => void (word.current = true),
    /** The word is done: what waited is done once its letters are in the box, as they are where it ended with them. */
    done(ended: string) {
      word.current = false;
      window.clearTimeout(letters.current);
      if (ended) return this.settled();
      letters.current = window.setTimeout(() => {
        letters.current = 0;
        if (!word.current) this.settled();
      }, LETTERS_MS);
    },
    /** The letters typed are in the box, or it is let go of: what waited is done, in its order. */
    settled() {
      window.clearTimeout(letters.current);
      letters.current = 0;
      for (const run of waiting.current.splice(0)) run();
    },
    /** Does something to the box once no word is being put together in it: at once where none is. */
    whenDone: (run: () => void) => void (word.current || letters.current ? waiting.current.push(run) : run()),
  }).current;
}
export type Composing = ReturnType<typeof useComposing>;

/** Whether an Escape is for what a box stands in, a message being edited or a thread, and not for a menu or a window open
 * over it (its link's, its emojis'), which it closes first (useShortcuts.ts); one that ended a word is the word's. */
export const leavesBox = (event: KeyboardEvent<HTMLElement>) =>
  fieldGivesUp(event) && !event.shiftKey && !event.metaKey && !event.ctrlKey && !event.altKey && !event.defaultPrevented
  && ![...document.querySelectorAll(".m-menu-catch, .m-modal-back")].some((over) => !over.contains(event.currentTarget));
