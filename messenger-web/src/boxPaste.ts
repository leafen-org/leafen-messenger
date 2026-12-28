// What comes into a box: what is typed there by hand, and what is pasted.
import type { ClipboardEvent } from "react";

import { bringInto } from "./copiedMentions";
import { blockAt } from "./editing";
import { pasteFormatted, type Bring } from "./pastedRich";
import { chosenWords, copyWhole, insertChip, pastedLink } from "./simpleLink";

/** What a change typed into the box; undefined where it was made in any other way. */
export const typedIn = (event?: InputEvent) => (/^insert(Text|CompositionText|FromComposition)$/.test(event?.inputType ?? "") ? (event!.data ?? undefined) : undefined);

const ADDRESS = /^https?:\/\/\S+$/i;

/** The words chosen in a box made the link of an address, their formatting kept. A pasted address among them, which a
 * browser leaves alone — and everything chosen with it —, is its whole words, of the new link as the rest are. */
export function linkChosen(box: HTMLElement, address: string) {
  const selection = window.getSelection(), range = selection?.rangeCount ? selection.getRangeAt(0) : null;
  if (!range || ![...box.querySelectorAll("a[data-simple]")].some((chip) => range.intersectsNode(chip))) return void document.execCommand("createLink", false, address);
  const held = new DataTransfer();
  copyWhole(held, {});
  const whole = new DOMParser().parseFromString(held.getData("text/html"), "text/html").body;
  for (const link of whole.querySelectorAll("a")) link.replaceWith(...link.childNodes);
  pasteFormatted(box, whole.innerHTML, () => null, { link: address });
}

/** Puts what is pasted in a box: its words keep their formatting, not the page's look (pastedRich.ts); its files are the
 * box's. given: puts in what nobody typed, bring: calls again on whom it called on where it was copied
 * (useSuggestions.tsx); markup: the box takes marks, not formatting. An address pasted over words is their link, the
 * words chosen still; over another address, it takes its place. */
export function pasted(event: ClipboardEvent<HTMLDivElement>, o: { markup: boolean; given: (put: () => void) => void; bring: Bring; files?: (files: File[]) => void }) {
  event.preventDefault();
  const box = event.currentTarget, from = event.clipboardData, words = from.getData("text/plain"), html = from.getData("text/html");
  // In code an address is words, as the rest of it.
  const at = window.getSelection()?.anchorNode;
  const code = blockAt(box) === "pre" || Boolean((at instanceof Element ? at : at?.parentElement)?.closest("code"));
  const chip = code ? null : pastedLink(words);
  if (o.files && from.files.length > 0) return o.files([...from.files]);
  const over = chosenWords().trim(), links = !code && !o.markup && ADDRESS.test(words.trim()) && over !== "" && !ADDRESS.test(over);
  o.given(() => {
    if (links) linkChosen(box, words.trim());
    else if (chip) insertChip(box, chip);
    else if (code) document.execCommand("insertText", false, words);
    else if (o.markup || !pasteFormatted(box, html, o.bring)) document.execCommand("insertText", false, bringInto(words, html, o.bring));
  });
}
