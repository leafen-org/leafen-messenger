// A canvas's lists as they are read: line after line, each so far in. The document has them one in the other — a list
// in a list's line —, and what moves a line (a level in or out, elsewhere, among others pasted) would else be a case for
// each way they may stand. Here the lines are taken out, changed and put together again; one with none above it to stand
// under is in a list that begins further in (LEVELS), which a screen of before draws at the margin, its words whole.
import { Fragment, type Node, type ResolvedPos } from "@tiptap/pm/model";
import { NodeSelection, TextSelection, type Selection, type Transaction } from "@tiptap/pm/state";

/** How far in a list begins, past where it stands: none for most. */
export const LEVELS = "in";

export const LISTS = new Set(["bulletList", "orderedList", "taskList"]);
export const isList = (node: Node) => LISTS.has(node.type.name);

/** A list's line, or — with no item — what stands between lists: a block of none, or more of the line above that the lists under it part from it. */
export type Line = {
  level: number;
  list: Node | null;
  item: Node | null;
  // Its words first, then what else is in it before any list.
  own: Node[];
  // Where it begins in the content it was taken from, and where its own end; none for one that comes from elsewhere.
  from: number;
  to: number;
};

/** The lines of what a block holds. */
export function linesOf(content: Fragment, level = 0, start = 0): Line[] {
  const lines: Line[] = [];
  content.forEach((block, offset) => {
    const at = start + offset;
    if (!isList(block)) return void lines.push({ level, list: null, item: null, own: [block], from: at, to: at + block.nodeSize });
    const deep = level + (Number(block.attrs[LEVELS]) || 0);
    block.forEach((item, inList) => {
      const from = at + 1 + inList;
      const own: Node[] = [];
      while (own.length < item.childCount && !isList(item.child(own.length))) own.push(item.child(own.length));
      const size = own.reduce((sum, one) => sum + one.nodeSize, 0);
      lines.push({ level: deep, list: block, item, own, from, to: from + 1 + size }, ...linesOf(item.content.cut(size), deep + 1, from + 1 + size));
    });
  });
  return lines;
}

/** Where what stands under a line ends. */
export function endOf(lines: Line[], at: number): number {
  let end = at + 1;
  if (lines[at]!.item) while (end < lines.length && lines[end]!.level > lines[at]!.level) end++;
  return end;
}

/** The blocks some lines are: lines of one list side by side are one again, what a list was parted into lists of their own. */
export function blocksOf(lines: Line[]): Node[] {
  const used = new Set<Node>();
  const made = (from: number, to: number, base: number): Node[] => {
    const blocks: (Node | { list: Node; level: number; items: Node[] })[] = [];
    for (let at = from; at < to; ) {
      const line = lines[at]!;
      const end = Math.min(to, endOf(lines, at));
      if (!line.item || !line.list) blocks.push(...line.own);
      else {
        const last = blocks.at(-1);
        const item = line.item.copy(Fragment.from([...line.own, ...made(at + 1, end, line.level + 1)]));
        if (last && "items" in last && last.list === line.list && last.level === line.level) last.items.push(item);
        else blocks.push({ list: line.list, level: line.level, items: [item] });
      }
      at = end;
    }
    return blocks.map((block) => {
      if (!("items" in block)) return block;
      const { list, level, items } = block;
      const settings = used.has(list) ? {} : list.attrs;
      used.add(list);
      return list.type.create({ ...settings, [LEVELS]: level - base || null }, items, list.marks);
    });
  };
  return made(0, lines.length, 0);
}

/** Lines on their own: the least far in of them at the margin. */
export function levelled(lines: Line[]): Line[] {
  const least = Math.min(...lines.map((line) => line.level));
  return lines.map((line) => ({ ...line, level: line.level - least }));
}

/** How far in a line may go: one past the line above it, and one past the margin with none. */
export const deepest = (above: Line | undefined): number => Math.max(1, (above?.level ?? 0) + (above?.item ? 1 : 0));

/** The line one stands beside at its level, before it or after it. */
export function beside(lines: Line[], at: number, by: 1 | -1): Line | null {
  for (let i = at + by; lines[i]; i += by) {
    const line = lines[i]!;
    if (line.level === lines[at]!.level) return line.item ? line : null;
    if (line.level < lines[at]!.level) return null;
  }
  return null;
}

/** Lines put elsewhere are of the list they came to stand in, the one before them or else the one after, if it is of their kind; else of one of their own. */
export function joined(lines: Line[], from: number, to: number): void {
  const came = new Set(lines.slice(from, to));
  const take = (at: number, by: 1 | -1) => {
    const line = lines[at]!;
    const near = came.has(line) ? beside(lines, at, by) : null;
    if (!line.list || !near || came.has(near) || near.list!.type !== line.list.type) return;
    line.list = near.list;
    came.delete(line);
  };
  for (let at = from; at < to; at++) take(at, -1);
  for (let at = to - 1; at >= from; at--) take(at, 1);
}

export type Page = { node: Node; start: number };

/** Whether a page may have some lines as its content. */
export const fits = (page: Node, lines: Line[]): boolean => page.type.contentMatch.matchFragment(Fragment.from(blocksOf(lines)))?.validEnd === true;

/** What a place is within, out of the lists it is in: a page, a column, a callout or a cell, its content from start on. */
export function pageAt($at: ResolvedPos, depth = $at.depth): Page {
  const inList = (at: number) => isList($at.node(at)) || (at > 0 && isList($at.node(at - 1)));
  while (depth > 0 && ($at.node(depth).isTextblock || inList(depth))) depth--;
  return { node: $at.node(depth), start: $at.start(depth) };
}
export const pageOf = ({ $from, to }: Selection): Page => pageAt($from, $from.sharedDepth(to));

/** The lines some of whose own is chosen, the one the choice only comes to the beginning of not among them. */
export function chosenOf(lines: Line[], { from, to }: Selection, start: number): number[] {
  return lines.flatMap((line, at) => {
    const words = start + line.from + (line.item ? 2 : 1);
    return start + line.from <= to && start + line.to >= from && (from >= words || to > words || from === to) ? [at] : [];
  });
}

/** Where a block with an ID is. */
export function placeOf(doc: Node, id: string): number {
  let found = -1;
  if (id) doc.descendants((node, at) => {
    if (found < 0 && !node.isInline && node.attrs.id === id) found = at;
    return found < 0 && !node.isTextblock;
  });
  return found;
}

/** What is chosen now, to be chosen again once its blocks are elsewhere: known by their IDs, not their places. */
export function standing(change: Transaction): () => Transaction {
  const { selection, doc } = change;
  const steps = change.steps.length;
  const ends = [selection.anchor, selection.head].map((at) => {
    const $at = doc.resolve(at);
    return { id: String($at.parent.attrs.id ?? ""), in: $at.parentOffset, at };
  });
  const card = selection instanceof NodeSelection ? String(selection.node.attrs.id ?? "") : "";
  return () => {
    const chosen = placeOf(change.doc, card);
    if (chosen >= 0) return change.setSelection(NodeSelection.create(change.doc, chosen));
    const [anchor, head] = ends.map((end) => {
      const now = placeOf(change.doc, end.id);
      return change.doc.resolve(now >= 0 ? now + 1 + end.in : change.mapping.slice(steps).map(end.at));
    });
    return change.setSelection(TextSelection.between(anchor!, head!));
  };
}

/** Says of a change that lines were moved by it, their words left as they are. */
export const RELINED = "relined";

/** A page's content made anew from its lines, only what differs of it. */
export function relined(change: Transaction, page: Page, lines: Line[]): Transaction {
  const was = page.node.content, now = Fragment.from(blocksOf(lines));
  const start = was.findDiffStart(now);
  if (start === null) return change;
  let { a, b } = was.findDiffEnd(now)!;
  const over = start - Math.min(a, b);
  if (over > 0) (a += over), (b += over);
  return change.setMeta(RELINED, true).replace(page.start + start, page.start + a, page.node.copy(now).slice(start, b));
}
