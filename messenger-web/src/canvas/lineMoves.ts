// What a block's menu does with where it stands: the block — or the list's line, with what is under it — put past the
// one before it or after it, and a place made beside it for another.
import type { Editor } from "@tiptap/core";
import { TextSelection, type EditorState, type Transaction } from "@tiptap/pm/state";

import { fits, isList, linesOf, relined, type Line } from "./listLines";
import { blocksHeld, heldAt, moved } from "./movedLines";

/** The most that stand side by side. */
const MOST = 3;

const change = (editor: Editor, made: Transaction | null) => {
  if (!made) return;
  editor.view.dispatch(made.scrollIntoView());
  editor.view.focus();
};

/** The block at a place put past the one before it (-1) or after it (1), and what is under that; null with none there, or
 * no block (its place under 0: gone meanwhile). */
export function stepped(state: EditorState, place: number, by: 1 | -1): Transaction | null {
  const held = place < 0 ? null : heldAt(state, place);
  if (!held) return null;
  const lines = linesOf(held.page.node.content);
  const { level } = lines[held.from]!;
  let at = by > 0 ? held.to : held.from - 1;
  // Past a line with others under it, past those too; never over the title.
  if (by > 0 && at < lines.length) for (at++; at < lines.length && lines[at]!.level > Math.min(level, lines[held.to]!.level); ) at++;
  else while (by < 0 && at > 0 && lines[at]!.level > level) at--;
  if (at < 0 || (by > 0 && held.to >= lines.length) || (by < 0 && lines[at]!.own[0]?.type.name === "title")) return null;
  return moved(state.tr, held, { page: held.page, at });
}

export const step = (editor: Editor, place: number, by: 1 | -1) => change(editor, stepped(editor.state, place, by));

/** An empty place to write in, made beside the block at a place, before it or after it: the two are columns then, or the
 * columns the block is in, or is, are one more; null where the block can't stand in one, or they are as many as there may be. */
export function besideIt(state: EditorState, place: number, after: boolean): Transaction | null {
  const block = place < 0 ? null : state.doc.nodeAt(place);
  const { columns, column, paragraph } = state.schema.nodes;
  if (!block || !columns || !column || !paragraph) return null;
  const empty = column.create(null, paragraph.create());
  const written = (made: Transaction, at: number) => made.setSelection(TextSelection.create(made.doc, at + 2));
  if (block.type === columns) {
    const at = after ? place + block.nodeSize - 1 : place + 1;
    return block.childCount < MOST ? written(state.tr.insert(at, empty), at) : null;
  }
  const held = heldAt(state, place);
  if (!held) return null;
  const { page } = held;
  if (page.node.type === column) {
    const at = after ? page.start + page.node.content.size + 1 : page.start - 1;
    return state.doc.resolve(page.start - 1).parent.childCount < MOST ? written(state.tr.insert(at, empty), at) : null;
  }
  const its = blocksHeld(held);
  if (page.node.type !== state.doc.type || !column.validContent(its)) return null;
  const own = column.create(null, its);
  const pair: Line = { level: 0, list: null, item: null, own: [columns.create(null, after ? [own, empty] : [empty, own])], from: 0, to: 0 };
  const lines = linesOf(page.node.content);
  const now = [...lines.slice(0, held.from), pair, ...lines.slice(held.to)];
  if (!fits(page.node, now)) return null;
  const made = relined(state.tr, page, now);
  let at = -1;
  made.doc.descendants((node, pos) => {
    if (at < 0 && node.type === columns && node.eq(pair.own[0]!)) at = pos;
    return at < 0 && !isList(node) && !node.isTextblock;
  });
  return at < 0 ? made : written(made, after ? at + 1 + own.nodeSize : at + 1);
}

export const beside = (editor: Editor, place: number, after: boolean) => change(editor, besideIt(editor.state, place, after));
