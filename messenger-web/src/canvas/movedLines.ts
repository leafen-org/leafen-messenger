// Blocks of a canvas put elsewhere in it: a block, a list's line with what is under it, or all that is chosen when the
// one held is among it. Where they go is a place between two lines, whichever kind they are: a paragraph put between a
// list's lines parts the list, a list's line put there is one of it.
import { Fragment } from "@tiptap/pm/model";
import { NodeSelection, TextSelection, type EditorState, type Transaction } from "@tiptap/pm/state";

import { blocksOf, chosenOf, endOf, fits, joined, levelled, linesOf, pageAt, pageOf, placeOf, relined, standing, type Line, type Page } from "./listLines";

/** Some lines of a page, from one to before another; many: they are what is chosen, not one alone. */
export type Held = { page: Page; from: number; to: number; many: boolean };
/** Between which of a page's lines: before the one so many from its first. */
export type Goal = { page: Page; at: number };

/** What goes where the block at a place goes. */
export function heldAt({ doc, selection }: EditorState, place: number): Held | null {
  const page = pageAt(doc.resolve(place));
  const lines = linesOf(page.node.content);
  const at = lines.findIndex((line) => line.from === place - page.start);
  if (at < 0) return null;
  const chosen = !selection.empty && pageOf(selection).start === page.start ? chosenOf(lines, selection, page.start).filter((one) => lines[one]!.own[0]?.type.name !== "title") : [];
  const many = chosen.length > 1 && chosen.includes(at);
  return many ? { page, from: chosen[0]!, to: Math.max(...chosen.map((one) => endOf(lines, one))), many } : { page, from: at, to: endOf(lines, at), many };
}

/** The blocks held, whole. */
export const blocksHeld = ({ page, from, to }: Held): Fragment => Fragment.from(blocksOf(levelled(linesOf(page.node.content).slice(from, to))));

/** Lines put among others: each run of a list's as far in as it was, but not further than the line above it lets it, nor
 * less far than the one below, which would come under it. */
function among(lines: Line[], at: number, came: Line[]): Line[] {
  const all = [...lines.slice(0, at), ...came.map((line) => ({ ...line })), ...lines.slice(at)];
  const past = at + came.length;
  for (let from = at; from < past; from++) {
    if (!all[from]!.item) continue;
    let to = from + 1;
    while (to < past && (all[to]!.item || all[to]!.level > 0)) to++;
    const run = all.slice(from, to);
    const above = all[from - 1], below = to === past ? all[to] : undefined;
    const least = below?.item ? below.level : 0;
    const most = above?.item ? above.level + 1 : least;
    const by = Math.max(Math.min(Math.max(run[0]!.level, least), most) - run[0]!.level, -Math.min(...run.map((line) => line.level)));
    for (const line of run) line.level += by;
    joined(all, from, to);
    from = to;
  }
  return all;
}

const filled = (page: Page, lines: Line[]): Line[] => (lines.length > 0 ? lines : [{ level: 0, list: null, item: null, own: [page.node.type.schema.nodes.paragraph!.create()], from: 0, to: 0 }]);

/** Whether what is held may stand in a page: not in itself, nor where its kind has no place. */
export function mayGo(held: Held, { page, at }: Goal): boolean {
  const lines = linesOf(held.page.node.content);
  const from = held.page.start + lines[held.from]!.from;
  const last = lines[held.to - 1]!;
  if (page.start !== held.page.start && page.start > from && page.start <= held.page.start + last.to) return false;
  return page.start === held.page.start || fits(page.node, among(linesOf(page.node.content), at, linesOf(held.page.node.content).slice(held.from, held.to)));
}

/** What is held put elsewhere, or a copy of it; null where it is there already. */
export function moved(change: Transaction, held: Held, goal: Goal, copy = false): Transaction | null {
  const lines = linesOf(held.page.node.content);
  const going = lines.slice(held.from, held.to);
  const rest = copy ? lines : [...lines.slice(0, held.from), ...lines.slice(held.to)];
  const stand = standing(change);
  const id = String((going[0]!.item ?? going[0]!.own[0]!).attrs.id ?? "");
  if (goal.page.start === held.page.start) {
    if (!copy && goal.at >= held.from && goal.at <= held.to) return null;
    relined(change, held.page, among(rest, goal.at > held.from && !copy ? goal.at - going.length : goal.at, going));
  } else {
    if (!copy) relined(change, held.page, filled(held.page, rest));
    const page = pageAt(change.doc.resolve(change.mapping.map(goal.page.start)));
    if (page.node.type !== goal.page.node.type) return null;
    relined(change, page, among(linesOf(page.node.content), goal.at, going));
  }
  if (held.many) return stand();
  // The caret goes with it, to where its words end.
  const at = placeOf(change.doc, id);
  const block = at < 0 ? null : change.doc.nodeAt(at);
  if (!block) return stand();
  const words = block.isTextblock ? block : block.firstChild?.isTextblock ? block.firstChild : null;
  if (words) return change.setSelection(TextSelection.create(change.doc, at + (words === block ? 1 : 2) + words.content.size));
  return change.setSelection(NodeSelection.isSelectable(block) ? NodeSelection.create(change.doc, at) : TextSelection.near(change.doc.resolve(at + 1)));
}
