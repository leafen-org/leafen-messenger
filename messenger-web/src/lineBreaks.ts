// What a browser does to the box's lines on its own. Its line breaks: Shift+Enter in
// a plain, quote or code line is left to the browser, which breaks the line
// where it is (a <br>, or a "\n" in the words where they keep their spaces)
// rather than beginning another: changing the box's lines under a key leaves
// an input method a step behind, and the first letter typed next is lost.
// What the box sends takes such a break as a new line of the same kind, as it
// does two lines of one kind side by side (richtext.ts); what is done to "the
// caret's line" first makes each part of it a line of its own. And a line it
// takes away under an input method's word, put back in its kind.
import { kindOf, lineAt, setIndent, setKindOf } from "./editing";

/** A break the browser put in a line: a <br> that does not just hold the
 * line's end open (the line's last), or a "\n" in its words. */
function isBreak(node: Node, line: Node): boolean {
  if (node instanceof HTMLBRElement) return Boolean(node.nextSibling) || node.parentNode !== line;
  return node.nodeType === Node.TEXT_NODE && (node.textContent ?? "").includes("\n");
}

function nodesIn(root: Node): Node[] {
  const out: Node[] = [];
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) out.push(node);
  return out;
}

const empty = (line: HTMLElement) => !line.textContent && !line.querySelector("br, img, [contenteditable='false']");

type Point = [node: Node, offset: number];

/** A line with breaks in it made a line of the same kind for each part, and where some points in it are then. */
function parted(line: HTMLElement, points: Point[]): Point[] {
  if (!nodesIn(line).some((node) => isBreak(node, line))) return points;
  // Each "\n" a text of its own; the points, live ranges, stay with their words.
  const held = points.map(([node, offset]) => {
    const at = document.createRange();
    at.setStart(node, offset);
    return at;
  });
  for (const node of nodesIn(line)) {
    if (!(node instanceof Text)) continue;
    let rest = node;
    for (let at = rest.data.indexOf("\n"); at >= 0 && rest.data.length > 1; at = rest.data.indexOf("\n")) {
      rest = rest.splitText(at > 0 ? at : 1);
    }
  }
  // The line's last "\n" holds its end open, as its last <br> does.
  const end = nodesIn(line).at(-1);
  if (end instanceof Text && end.data === "\n") end.remove();
  const breaks = nodesIn(line).filter((node) => isBreak(node, line));
  // Where each is: in words, just before or after a break, before a node, or at the line's end.
  const places = held.map(({ startContainer: node, startOffset: offset }) => {
    const before = node.nodeType !== Node.TEXT_NODE ? (node.childNodes[offset] ?? null) : null;
    const atBreak = breaks.indexOf(before ?? node);
    return { node, offset, before, atBreak, afterBreak: atBreak >= 0 && !before && offset > 0 };
  });
  const lines = [line];
  for (const brk of [...breaks].reverse()) {
    const rest = document.createRange();
    rest.setStartAfter(brk);
    rest.setEnd(line, line.childNodes.length);
    const next = line.cloneNode(false) as HTMLElement;
    next.append(rest.extractContents());
    brk.parentNode?.removeChild(brk);
    if (empty(next)) next.replaceChildren(document.createElement("br"));
    line.after(next);
    lines.splice(1, 0, next);
  }
  if (empty(line)) line.replaceChildren(document.createElement("br"));
  const within = (node: Node) => lines.some((one) => one.contains(node));
  return places.map(({ node, offset, before, atBreak, afterBreak }): Point => {
    if (atBreak >= 0) {
      const at = lines[afterBreak ? atBreak + 1 : atBreak]!;
      return [at, afterBreak ? 0 : at.childNodes.length];
    }
    if (before && within(before)) return [before.parentNode!, [...before.parentNode!.childNodes].indexOf(before as ChildNode)];
    if (node === line || !within(node)) return [lines.at(-1)!, lines.at(-1)!.childNodes.length];
    return [node, Math.min(offset, node.nodeType === Node.TEXT_NODE ? (node.textContent ?? "").length : node.childNodes.length)];
  });
}

/** The caret's line on its own: a line with breaks in it made a line of the
 * same kind for each part, the caret in the one it was in. */
export function ownLine(box: HTMLElement): HTMLElement | null {
  const line = lineAt(box), selection = window.getSelection();
  if (!line || !selection?.anchorNode) return line;
  const [at] = parted(line, [[selection.anchorNode, selection.anchorOffset]]) as [Point];
  if (at[0] !== selection.anchorNode || at[1] !== selection.anchorOffset) selection.collapse(...at);
  return lineAt(box);
}

/** The lines what is chosen begins and ends in on their own, as the caret's is (ownLine), it chosen still. */
export function ownLines(box: HTMLElement) {
  const selection = window.getSelection();
  if (!selection?.rangeCount) return;
  const { startContainer, startOffset, endContainer, endOffset } = selection.getRangeAt(0);
  let from: Point = [startContainer, startOffset], to: Point = [endContainer, endOffset];
  const [first, last] = [from, to].map(([node]) => ([...box.children] as HTMLElement[]).find((line) => line.contains(node)));
  if (first && first === last) [from, to] = parted(first, [from, to]) as [Point, Point];
  else {
    if (first) [from] = parted(first, [from]) as [Point];
    if (last) [to] = parted(last, [to]) as [Point];
  }
  selection.setBaseAndExtent(...from, ...to);
}

/** The box's lines as a word is begun in it, the caret's first. */
export function linesAtWord(box: HTMLElement | null): HTMLElement[] {
  const line = box && lineAt(box);
  return line ? [line, ...([...box.children] as HTMLElement[])] : [];
}

/** WebKit takes away a line that held nothing but a word as the word is
 * done, its letters left beside the lines for the box to put in a plain line
 * of their own (ensureLines): that new line made a line of the kind the word
 * was begun in — a list item stays one. */
export function lineAfterWord(box: HTMLElement, lines: HTMLElement[]) {
  const [began, ...before] = lines;
  if (!began || began.isConnected || kindOf(began) === "p") return;
  const line = lineAt(box);
  if (!line || before.includes(line) || kindOf(line) !== "p") return;
  setKindOf(line, kindOf(began), Boolean(began.dataset.quoted));
  setIndent(line, Number(began.dataset.indent ?? 0));
}
