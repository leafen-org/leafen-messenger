// Messages copied, chosen across several: what each says, one after another, with who said it where its name stands
// over it and when — "Ada [3:05 PM]", then "[3:07 PM] and this" — and none of what the screen has around them: faces,
// marks, day and new lines, the time under the pointer alone. The first says who and when only where its name is
// chosen too. Lines of one message are copied as they stand in it, a quote's a quote's; words of one line are the
// browser's to copy.
import { chosenWithin, mentionOf } from "./copiedMentions";
import { clockShape } from "./myPrefs";

const ROW = '[role="listitem"][data-ts]';
// Where a row's words stand: a message's, an app's, a file's name, a line of the messenger's own (after its mark).
const WORDS = ".m-text, .m-kit, .m-kit-attached, .m-attached-words > strong, .m-system-icon + *";
const AROUND = ".m-time, .m-reactions, .m-edited, .m-copy-code, .m-green, .m-block-actions, .m-link-button, svg, input, select, textarea, [aria-hidden=true]";
const KEPT = new Set(["B", "STRONG", "I", "EM", "S", "U", "CODE", "PRE", "BLOCKQUOTE", "UL", "OL", "LI", "H1", "H2", "H3", "BR", "DIV"]);
const BLOCKS = new Set(["PRE", "BLOCKQUOTE", "UL", "OL", "LI", "H1", "H2", "H3", "DIV"]);

// The spaces and breaks in it are the words' own.
const KEEPING = { style: "white-space: pre-wrap" };

const wordsIn = (row: Element) => [...row.querySelectorAll(WORDS)].filter((one) => !one.parentElement?.closest(WORDS));

function made(tag: string, inside: (Node | string)[], given: Record<string, string> = {}): HTMLElement {
  const one = document.createElement(tag);
  for (const [name, value] of Object.entries(given)) one.setAttribute(name, value);
  one.append(...inside);
  return one;
}

// What is chosen of an element, null for nothing.
function chosenIn(range: Range, element: Element): DocumentFragment | null {
  if (!range.intersectsNode(element)) return null;
  const own = document.createRange();
  own.selectNodeContents(element);
  if (range.compareBoundaryPoints(Range.START_TO_START, own) > 0) own.setStart(range.startContainer, range.startOffset);
  if (range.compareBoundaryPoints(Range.END_TO_END, own) < 0) own.setEnd(range.endContainer, range.endOffset);
  return own.collapsed ? null : chosenWithin(own, element);
}

// Drawn words as they are copied: their formatting, links, emoji and mentions, and nothing of the screen's own.
function plainly(node: Node): (Node | string)[] {
  if (node.nodeType === Node.TEXT_NODE) return [node.textContent ?? ""];
  const inside = () => [...node.childNodes].flatMap(plainly);
  if (!(node instanceof HTMLElement)) return node instanceof Element ? [] : inside();
  if (node.matches(AROUND)) return [];
  const mention = mentionOf(node), { person, mention: called, emoji } = node.dataset;
  if (mention) return [made("span", [mention.said], { class: "m-mention", ...(person ? { "data-person": person } : { "data-mention": called! }) })];
  if (emoji) return [made("span", [node.textContent || `:${emoji}:`], { "data-emoji": emoji })];
  if (node.tagName === "IMG") return node.classList.contains("m-own-emoji") ? [node.getAttribute("alt") ?? ""] : [];
  if (node instanceof HTMLAnchorElement && node.href) return [made("a", inside(), { href: node.href })];
  if (!KEPT.has(node.tagName)) return inside();
  const level = node.style.getPropertyValue("--indent"), start = node.getAttribute("start");
  return [made(node.tagName, inside(), { ...(level && { style: `--indent: ${level}` }), ...(start && { start }) })];
}

// The words of what is copied for a reader of words alone, each block and break a line.
function wordsOf(element: Node): string {
  let said = "", due = false;
  const walk = (node: Node) => {
    if (node.nodeType === Node.TEXT_NODE && node.textContent) (said += (due && said ? "\n" : "") + node.textContent, due = false);
    else if (node.nodeName === "BR") (said += (due && said ? "\n" : "") + "\n", due = false);
    else {
      const block = BLOCKS.has(node.nodeName);
      if (block) due = true;
      node.childNodes.forEach(walk);
      if (block) due = true;
    }
  };
  walk(element);
  return said;
}

// "[3:07 PM]" before the first words, or over a list, a quote or code that they begin with.
function timed(words: HTMLElement, when: string) {
  let first: Element = words;
  while (first.firstChild instanceof HTMLDivElement) first = first.firstChild;
  if (first.firstChild && !BLOCKS.has(first.firstChild.nodeName)) first.prepend(`${when} `);
  else words.prepend(made("div", [when]));
}

function copied(event: ClipboardEvent) {
  const selection = window.getSelection();
  if (event.defaultPrevented || !event.clipboardData || !selection?.rangeCount || selection.isCollapsed) return;
  const range = selection.getRangeAt(0);
  const rowOf = (node: Node | null) => {
    let row = (node instanceof Element ? node : node?.parentElement)?.closest(ROW);
    for (let over = row; over; over = over.parentElement?.closest(ROW)) row = over;
    return row;
  };
  // Those of the list it was begun in, or ends in: chosen past its end, what stands there isn't among them.
  const begun = rowOf(selection.anchorNode) ?? rowOf(selection.focusNode);
  if (!begun) return;
  const put = (words: string, whole: HTMLElement) => {
    event.preventDefault();
    event.clipboardData!.setData("text/plain", words);
    event.clipboardData!.setData("text/html", whole.outerHTML);
  };
  const said = String(selection), within = wordsIn(begun).find((one) => one.contains(range.startContainer) && one.contains(range.endContainer));
  if (within && said.includes("\n")) return put(said, made("div", plainly(chosenIn(range, within)!), KEEPING));
  if (begun.contains(range.startContainer) && begun.contains(range.endContainer)) return;
  const clock = new Intl.DateTimeFormat(document.documentElement.lang, clockShape());
  const whole = made("div", [], KEEPING);
  for (const row of (begun.closest('[role="list"]') ?? begun.parentElement!).querySelectorAll<HTMLElement>(ROW)) {
    if (rowOf(row) !== row || !range.intersectsNode(row)) continue;
    const words = made("div", wordsIn(row).flatMap((one) => {
      const chosen = chosenIn(range, one), said = chosen ? plainly(chosen) : [];
      return said.length > 0 ? [made("div", said)] : [];
    }));
    if (!(words.textContent ?? "").trim()) continue;
    const name = row.querySelector(".m-sender")?.textContent ?? "", first = !whole.firstChild;
    const named = name && chosenIn(range, row.querySelector(".m-sender")!)?.textContent === name;
    const when = `[${clock.format(new Date(Number(row.dataset.ts) * 1000))}]`;
    if (named) words.prepend(made("div", [made("b", [name]), ` ${when}`]));
    else if (!first) timed(words, when);
    whole.append(words);
  }
  if (whole.firstChild) put(wordsOf(whole), whole);
}

/** Has what is copied across messages say who said what and when, wherever messages stand. */
export const followCopies = () => document.addEventListener("copy", copied);
