// "Show simple links" (Preferences › Advanced, on by default): a link from
// outside pasted alone into the box stands as a chip — a link mark and the
// address without https:// and www., a long path's middle as … — and is the
// address itself wherever its words go: sent, copied, cut, put in code
// (wordsIn).
import { ownAddress } from "./address";
import { chosenWithin, markMentions } from "./copiedMentions";
import { choose } from "./editing";
import { prefNow } from "./myPrefs";

/** An address said short: "example.com/some/…/page?with=query". */
export function simpleAddress(address: string): string {
  try {
    const url = new URL(address);
    const parts = url.pathname.split("/").filter(Boolean);
    const path = parts.length > 2 ? `/${parts[0]}/…/${parts[parts.length - 1]}` : url.pathname.replace(/\/$/, "");
    return `${url.host.replace(/^www\./, "")}${path}${url.search}${url.hash}`;
  } catch {
    return address;
  }
}

const escaped = (words: string) => words.replace(/[&<>"]/g, (one) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[one]!);

/** The chip a pasted address becomes, or null when it stays words. A message's
 * link always is one, named by the message (MessageLinksInBox.tsx). */
export function pastedLink(pasted: string): string | null {
  const address = pasted.trim();
  if (!/^https?:\/\/\S+$/i.test(address) || (prefNow("simple_links") === "false" && ownAddress(address).kind !== "message")) return null;
  return `<a href="${escaped(address)}" data-simple="1" class="m-simple-link">${escaped(simpleAddress(address))}</a>\u200b`;
}

/** The chip of a link put in by what it opens: a canvas's or a list's name. */
export const linkChip = (address: string, words: string) => `<a href="${escaped(address)}" data-simple="1" class="m-simple-link">${escaped(words)}</a>\u200b`;

/** The links of a box that go without the card of the message they name. */
export const cardlessIn = (box: HTMLElement) =>
  [...new Set([...(box.dataset.cardless ?? "").split(" ").filter(Boolean), ...[...box.querySelectorAll("a[data-cardless]")].map((link) => link.getAttribute("href") ?? "")])];
export function setCardless(box: HTMLElement, links: string[]) {
  if (links.length > 0) box.dataset.cardless = links.join(" ");
  else delete box.dataset.cardless;
}

/** A message's link brought back into a box, the chip it was pasted as; null for a link to anything else. */
export const messageChip = (address: string, without: boolean) => (ownAddress(address).kind !== "message" ? null
  : `<a href="${escaped(address)}" data-simple="1"${without ? ' data-cardless="1"' : ""} class="m-simple-link" contenteditable="false">${escaped(simpleAddress(address))}</a>`);

/** What a box holds as rich text, its links that go without their card saying so. */
export function withoutCards<T>(box: HTMLElement, elements: T[]): T[] {
  const without = cardlessIn(box);
  const said = (node: unknown): unknown => {
    if (Array.isArray(node)) return node.map(said);
    if (!node || typeof node !== "object") return node;
    const one = node as { type?: string; url?: string; elements?: unknown };
    if (one.type === "link" && without.includes(one.url ?? "")) return { ...one, card: false };
    return one.elements ? { ...one, elements: said(one.elements) } : one;
  };
  return without.length > 0 ? (said(elements) as T[]) : elements;
}

/** Puts a chip where the caret is, the caret right after it: what is typed
 * next stands against it — what holds the caret there is nothing in the words (wordsIn). It is one
 * thing to the caret only once it is in: a browser puts what can't be edited on a line of its
 * own. */
export function insertChip(box: HTMLElement, chip: string) {
  document.execCommand("insertHTML", false, chip);
  for (const one of box.querySelectorAll<HTMLElement>("a[data-simple]:not([contenteditable])")) one.contentEditable = "false";
}

// The caret put right beside a chip, in the words there where there are any: past what holds it after the chip (wordsIn).
function caretBeside(chip: HTMLElement, after: boolean) {
  let at = after ? chip.nextSibling : chip.previousSibling;
  while (at instanceof HTMLElement && at.contentEditable !== "false") at = after ? at.firstChild : at.lastChild;
  const range = document.createRange();
  if (at instanceof Text) range.setStart(at, after ? Number(at.data.startsWith("\u200b")) : at.length);
  else if (after) range.setStartAfter(chip);
  else range.setStartBefore(chip);
  range.collapse(true);
  choose(range);
}

/** A chip pressed in what is being written is words pressed, though to a browser it is a link of the page: the caret comes
 * to the side of it that was pressed, and what is open stays. With ⌘, Ctrl or ⇧, or by the wheel, it opens in a window of
 * its own as any link does. Either way the keys stay with the box: a chip that has them takes no letter. */
export function chipPressed(event: MouseEvent, box: HTMLElement) {
  const chip = event.target instanceof Element ? event.target.closest<HTMLElement>("a[data-simple]") : null;
  if (!chip) return;
  const onItsOwn = event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey;
  if (event.type === "mousedown" || !onItsOwn) event.preventDefault();
  if (event.type !== "mousedown" || onItsOwn) return;
  const { left, width } = chip.getBoundingClientRect(), leftward = getComputedStyle(chip.parentElement!).direction === "rtl";
  box.focus();
  caretBeside(chip, event.clientX > left + width / 2 !== leftward);
}

/** The words in a part of the box as they are written: a link's chip its
 * whole address, each of the box's lines a line. */
export function wordsIn(node: Node): string {
  if (node.nodeType === Node.TEXT_NODE) return (node.textContent ?? "").replace(/\u200b/g, "");
  if (node instanceof HTMLElement && node.dataset.simple) return node.getAttribute("href") ?? "";
  if (node instanceof HTMLElement && node.tagName === "BR") return node.nextSibling ? "\n" : "";
  let words = "";
  for (const [at, child] of [...node.childNodes].entries()) {
    if (at > 0 && child instanceof HTMLElement && child.dataset.kind) words += "\n";
    words += wordsIn(child);
  }
  return words;
}

/** The words chosen now, as they are written. */
export function chosenWords(): string {
  const selection = window.getSelection();
  return selection?.rangeCount ? wordsIn(selection.getRangeAt(0).cloneContents()) : "";
}

/** Puts the chosen words on the clipboard with each link's chip as its whole
 * address, and the names picked among them saying whom they call on (copiedMentions.ts); false where neither is among
 * them, and the browser's own copy does. */
export function copyWhole(clipboard: DataTransfer, picked: Record<string, string>): boolean {
  const selection = window.getSelection();
  if (!selection?.rangeCount) return false;
  // Chosen inside words of one style, they keep it.
  const range = selection.getRangeAt(0), inside = range.commonAncestorContainer;
  const line = (inside instanceof Element ? inside : inside.parentElement)?.closest("[data-kind], [contenteditable=true]");
  const part = line ? chosenWithin(range, line) : range.cloneContents();
  markMentions(part, picked);
  const chips = [...part.querySelectorAll<HTMLElement>("a[data-simple]")];
  if (chips.length === 0 && !part.querySelector(".m-mention")) return false;
  clipboard.setData("text/plain", wordsIn(part));
  for (const chip of chips) {
    const link = document.createElement("a");
    link.href = chip.getAttribute("href") ?? "";
    link.textContent = chip.getAttribute("href") ?? "";
    chip.replaceWith(link);
  }
  const whole = document.createElement("div");
  whole.style.whiteSpace = "pre-wrap";
  whole.append(part);
  clipboard.setData("text/html", whole.outerHTML.replace(/\u200b/g, ""));
  return true;
}
