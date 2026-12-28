// A forwarded or linked message in its card, cut where it is long: the first
// few lines of its words, or the first few of an app's blocks — the rest is a
// press away (SharedCard.tsx).
import type { Block } from "./kit/model";
import type { RichBlock, RichElement } from "./richtext";

/** What is shown of a card before it is opened out: lines of words, letters of them, and an app's blocks. */
const LINES = 5, LETTERS = 700, BLOCKS = 4;

type Left = { lines: number; letters: number; cut: boolean };

/** As much of a run of words as is left, counting it off. */
function take(text: string, left: Left): string {
  if (left.cut) return "";
  let at = 0;
  while (at < text.length) {
    if (text[at] === "\n" && --left.lines === 0) return (left.cut = true), text.slice(0, at);
    // An emoji or a letter of two halves is never split.
    const step = text.codePointAt(at)! > 0xffff ? 2 : 1;
    if ((left.letters -= step) < 0) return (left.cut = true), `${text.slice(0, at)}…`;
    at += step;
  }
  return text;
}

function some<Item extends { type: string }>(items: Item[], left: Left): Item[] {
  const kept: Item[] = [];
  for (const item of items) {
    if (left.cut) break;
    const text = (item as { text?: string }).text;
    if (typeof text === "string") kept.push({ ...item, text: take(text, left) });
    else if ((left.letters -= 2) >= 0) kept.push(item);
    else left.cut = true;
  }
  return kept;
}

/** The end of a line of words: one line less, none left being where it is cut. */
function lineEnds(left: Left, more: boolean) {
  if (!left.cut && more && --left.lines === 0) left.cut = true;
}

function cutElements(elements: RichElement[], left: Left): RichElement[] {
  const kept: RichElement[] = [];
  elements.forEach((element, at) => {
    if (left.cut) return;
    const last = at === elements.length - 1;
    if (element.type === "rich_text_divider") kept.push(element);
    else if (element.type === "rich_text_list") {
      const items: typeof element.elements = [];
      element.elements.forEach((item, index) => {
        if (left.cut) return;
        items.push({ ...item, elements: some(item.elements, left) });
        lineEnds(left, !last || index < element.elements.length - 1);
      });
      kept.push({ ...element, elements: items });
      return;
    } else kept.push({ ...element, elements: some(element.elements, left) } as RichElement);
    lineEnds(left, !last);
  });
  return kept;
}

/** Rich text as its card first shows it, and whether anything of it is left out. */
export function foldRich(blocks: RichBlock[]): { blocks: RichBlock[]; cut: boolean } {
  const left: Left = { lines: LINES, letters: LETTERS, cut: false };
  const kept = blocks.map((block) => ({ ...block, elements: cutElements(block.elements, left) }));
  return left.cut ? { blocks: kept.filter((block) => block.elements.length > 0), cut: true } : { blocks, cut: false };
}

/** Words with their marks (mrkdwn), as foldRich: never cut inside a link or a name, whose mark would show. */
export function foldText(text: string): { text: string; cut: boolean } {
  const left: Left = { lines: LINES, letters: LETTERS, cut: false };
  let shown = "";
  for (const part of text.split(/(<[^<>\n]+>)/)) {
    if (left.cut) break;
    if (!part.startsWith("<")) shown += take(part, left);
    else if ((left.letters -= (part.split("|")[1] ?? part).length) >= 0) shown += part;
    else (left.cut = true), (shown += "…");
  }
  return left.cut ? { text: shown, cut: true } : { text, cut: false };
}

/** An app's blocks and its cards of before, the first few of them all. */
export function foldKit<Card>(blocks: Block[], cards: Card[]): { blocks: Block[]; cards: Card[]; cut: boolean } {
  if (blocks.length + cards.length <= BLOCKS) return { blocks, cards, cut: false };
  return { blocks: blocks.slice(0, BLOCKS), cards: cards.slice(0, Math.max(0, BLOCKS - blocks.length)), cut: true };
}
