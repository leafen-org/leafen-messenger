// What is done to a canvas's table by its rows and columns: one more, one fewer, cells made one and parted again, the
// first row or column a header, and what cells hold taken out of them; and Tab, on to the next cell, past the last to a
// row put in for it. The caret is then in the cell one goes on in.
import { Extension } from "@tiptap/core";
import type { Node } from "@tiptap/pm/model";
import { Selection, type EditorState, type Transaction } from "@tiptap/pm/state";
import {
  addColumn, addRow, CellSelection, deleteCellSelection, isInTable, mergeCells, removeColumn, removeRow,
  selectedRect, selectionCell, TableMap, tableNodeTypes, type TableRect,
} from "@tiptap/pm/tables";
import type { EditorView } from "@tiptap/pm/view";

import { agrees, columnNames, laid, named, newName, placedOf, rewriting, SINCE, widthsOf, withoutTable, type Placed } from "./tableGrid";
import { putRight } from "./tableWhole";
import { stepEnds } from "./undoing";

export type Side = "row" | "column";

/** The caret at the end of what a cell of a table holds. */
const into = (change: Transaction, table: number, cell: Placed | undefined): Transaction =>
  cell ? change.setSelection(Selection.near(change.doc.resolve(table + cell.at + cell.node.nodeSize), -1)) : change;

const cellAt = (table: Node, row: number, col: number): Placed | undefined =>
  placedOf(table).find((cell) => cell.top <= row && cell.bottom > row && cell.left <= col && cell.right > col);

/** Where a cell is once its table, others' changes to it still coming, is put right: -1 where it is there no more, its
 * column taken away by another — unless any of its row will do. */
function right(view: EditorView, cell: number, row = false): number {
  const { table, tableStart, map } = tableOf(view.state, cell);
  if (agrees(table, true)) return cell;
  const { top } = map.findCell(cell - tableStart);
  const { pos, deleted } = putRight(view, table, tableStart - 1).mapResult(cell);
  if (!deleted) return pos;
  const now = view.state.doc.nodeAt(tableStart - 1);
  const other = row && now?.type === table.type ? cellAt(now, top, 0) : undefined;
  return other ? tableStart + other.at : -1;
}

/** Something done to a table — the one a cell is in, that where the caret is unless told —, as a step of its own to take
 * back; one goes on in the canvas. The table is put right and its columns given their names before, not with it: the
 * shared document tells a row put in from those that were there by these being as they were, and would else take one
 * for another. */
export function does(view: EditorView, run: (state: EditorState, cell: number) => Transaction | null, cell = selectionCell(view.state).pos): void {
  const at = right(view, cell);
  if (at < 0) return;
  const { table, tableStart } = tableOf(view.state, at);
  const names = named(view.state.tr, tableStart - 1, columnNames(table));
  if (names.docChanged) view.dispatch(names.setMeta("addToHistory", false));
  const change = run(view.state, at);
  if (!change) return;
  stepEnds(view.state);
  view.dispatch(change.scrollIntoView());
  stepEnds(view.state);
  view.focus();
}

const isHead = (cell: Placed) => cell.node.type.spec.tableRole === "header_cell";
/** A table's cells by its rows or by its columns, one over several of them in each. */
function linesOf(table: Node, side: Side): Placed[][] {
  const { width, height } = TableMap.get(table), cells = placedOf(table);
  return Array.from({ length: side === "row" ? height : width }, (_, at) => cells.filter((cell) => (side === "row" ? cell.top <= at && cell.bottom > at : cell.left <= at && cell.right > at)));
}

/** Whether a table's first row, or its first column, is a header. Where it is but one cell, and the others of the other are headers too, that one is of them. */
export function headed(table: Node, side: Side): boolean {
  const [own, other] = [linesOf(table, side)[0]!, linesOf(table, side === "row" ? "column" : "row")[0]!];
  return own.every(isHead) && (own.length > 1 || (side === "row" && other.length === 1) || !other.every(isHead));
}

/** The cells of a row or a column put in headers where it crosses a column or a row of them. Those that were there are
 * left as they are: made anew, what another writes in one this moment would be lost with it. */
function crossed(change: Transaction, table: number, side: Side, at: number): Transaction {
  const node = change.doc.nodeAt(table)!, { cell: plain, header_cell: header } = tableNodeTypes(node.type.schema);
  const own = linesOf(node, side), across = linesOf(node, side === "row" ? "column" : "row");
  const heads = new Set(own.filter((line, i) => i !== at && line.every(isHead)).flat());
  for (const cell of own[at]!) {
    if ((side === "row" ? cell.bottom - cell.top : cell.right - cell.left) > 1) continue;
    const others = across[side === "row" ? cell.left : cell.top]!.filter((one) => one !== cell && !heads.has(one));
    const type = others.length > 0 && others.every(isHead) ? header : plain;
    if (cell.node.type !== type) change.setNodeMarkup(table + 1 + cell.at, type, cell.node.attrs);
  }
  return change;
}

/** The table a cell is in, whole. */
export function tableOf(state: EditorState, cell: number): TableRect {
  const $cell = state.doc.resolve(cell), table = $cell.node(-1), map = TableMap.get(table);
  return { table, map, tableStart: $cell.start(-1), left: 0, top: 0, right: map.width, bottom: map.height };
}

/** An empty row or column put in before the one at a place: in the table the caret is in, unless told another. */
export function put(state: EditorState, side: Side, at: number, rect = selectedRect(state)): Transaction {
  const change = state.tr, table = rect.tableStart - 1;
  const names = columnNames(rect.table);
  if (side === "row") {
    addRow(change, rect, at);
    change.setNodeAttribute(change.doc.resolve(rect.tableStart).posAtIndex(at), SINCE, Date.now());
  } else (addColumn(change, rect, at), names.splice(at, 0, newName()));
  crossed(named(change, table, names), table, side, at);
  return into(change, table, placedOf(change.doc.nodeAt(table)!).find((cell) => (side === "row" ? cell.top : cell.left) === at));
}

/** The rows or the columns chosen taken out; the table, where they are all of it. */
export function take(state: EditorState, side: Side): Transaction {
  const rect = selectedRect(state), change = state.tr, table = rect.tableStart - 1;
  const names = columnNames(rect.table);
  const [from, to, all] = side === "row" ? [rect.top, rect.bottom, rect.map.height] : [rect.left, rect.right, rect.map.width];
  if (to - from >= all) return withoutTable(change, table);
  for (let at = to - 1; at >= from; at--) {
    (side === "row" ? removeRow : removeColumn)(change, rect, at);
    rect.table = change.doc.nodeAt(table)!;
    rect.map = TableMap.get(rect.table);
  }
  if (side === "column") names.splice(from, to - from);
  const now = named(change, table, names).doc.nodeAt(table)!;
  const next = Math.min(from, all - (to - from) - 1);
  return into(change, table, side === "row" ? cellAt(now, next, rect.left) : cellAt(now, rect.top, next));
}

/** Whether the cells chosen may be made one. */
export const mayJoin = (state: EditorState): boolean => mergeCells(state);

/** The cells chosen made one, which holds what they held. */
export function join(state: EditorState): Transaction | null {
  const { table: was, tableStart } = selectedRect(state), table = tableStart - 1;
  const names = columnNames(was);
  let change: Transaction | null = null;
  mergeCells(state, (made) => (change = made));
  if (!change) return null;
  const made: Transaction = named(change, table, names);
  const at = made.selection instanceof CellSelection ? made.selection.$anchorCell.pos - tableStart : -1;
  return into(made, table, placedOf(made.doc.nodeAt(table)!).find((cell) => cell.at === at));
}

const isWide = (cell: Placed) => cell.right - cell.left > 1 || cell.bottom - cell.top > 1;
const chosenIn = (state: EditorState) => {
  const { left, right, top, bottom, table } = selectedRect(state);
  return placedOf(table).filter((cell) => cell.left < right && cell.right > left && cell.top < bottom && cell.bottom > top);
};

/** Whether any of the cells chosen is of several. */
export const mayPart = (state: EditorState): boolean => chosenIn(state).some(isWide);

/** Those of the cells chosen that were made one of several, several again: the first of them with what it held. */
export function part(state: EditorState): Transaction {
  const { table: was, tableStart, map } = selectedRect(state), table = tableStart - 1;
  const names = columnNames(was), cells = placedOf(was);
  const parted = new Set(chosenIn(state).filter(isWide).map((cell) => cell.at));
  const widths = widthsOf(cells.map((cell) => ({ node: cell.node, names: names.slice(cell.left, cell.right) })), names);
  const rows = laid(cells.map((cell) => (parted.has(cell.at) ? { ...cell, right: cell.left + 1, bottom: cell.top + 1 } : cell)), names, widths, map.height);
  const change = rewriting(was, rows).reduce((now, step) => step(now, table), state.tr);
  const first = cells.find((cell) => parted.has(cell.at));
  return into(change, table, first && cellAt(change.doc.nodeAt(table)!, first.top, first.left));
}

/** The first row, or the first column, made a header — or cells like any other, and any other that was one with it. */
export function head(state: EditorState, side: Side): Transaction {
  const { table, tableStart } = selectedRect(state), change = state.tr;
  const { cell: plain, header_cell: header } = tableNodeTypes(state.schema);
  const on = !headed(table, side), first = side === "row" ? "top" : "left", across = side === "row" ? "left" : "top";
  // Where the two meet is a header for as long as either is.
  const other = headed(table, side === "row" ? "column" : "row");
  const heads = linesOf(table, side).filter((line, at) => at === 0 || line.every(isHead)).flat();
  for (const cell of new Set(heads)) {
    const type = (on && cell[first] === 0) || (other && cell[across] === 0) ? header : plain;
    if (cell.node.type !== type) change.setNodeMarkup(tableStart + cell.at, type, cell.node.attrs);
  }
  return change;
}

/** What the cells chosen hold taken out of them. */
export function clear(state: EditorState): Transaction | null {
  let change: Transaction | null = null;
  const { top, left, tableStart } = selectedRect(state);
  deleteCellSelection(state, (made) => (change = made));
  return change && into(change, tableStart - 1, cellAt((change as Transaction).doc.nodeAt(tableStart - 1)!, top, left));
}

/** Chooses the rows or the columns a cell is in — the cells wholly in them: one that reaches past them is cut short or
 * grows as they go or more come, and chosen would have all it reaches chosen — or leaves those chosen that are, that
 * cell's row or column among theirs, but not all there are: a row chosen is in every column, and its cells are no choice
 * of columns. False where there is none to choose, its column taken away by another. */
export function choose(view: EditorView, cell: number, side: Side): boolean {
  const at = right(view, cell, side === "row");
  if (at < 0) return false;
  const { state } = view, { selection } = state, { table, map, tableStart } = tableOf(state, at);
  const { left, right: end, top, bottom } = map.findCell(at - tableStart);
  if (selection instanceof CellSelection && selection.$anchorCell.pos !== selection.$headCell.pos && selection.$anchorCell.start(-1) === tableStart) {
    const now = selectedRect(state), all = side === "row" ? now.bottom - now.top === map.height : now.right - now.left === map.width;
    if (!all && (side === "row" ? now.top <= top && now.bottom >= bottom : now.left <= left && now.right >= end)) return true;
  }
  const own = placedOf(table).filter((one) => (side === "row" ? one.top >= top && one.bottom <= bottom : one.left >= left && one.right <= end));
  const [first, last] = [own[0]!, own.at(-1)!].map((one) => state.doc.resolve(tableStart + one.at));
  view.dispatch(state.tr.setSelection(new CellSelection(first!, last)));
  return true;
}

/** On to the next cell, or back to the one before: a row more past the last, and nowhere before the first. */
function goes(view: EditorView, by: 1 | -1): boolean {
  const { state } = view;
  if (!isInTable(state)) return false;
  const $cell = selectionCell(state), table = $cell.start(-1) - 1;
  const cells = placedOf($cell.node(-1));
  const next = cells[cells.findIndex((cell) => table + 1 + cell.at === $cell.pos) + by];
  if (next) view.dispatch(into(state.tr, table, next).scrollIntoView());
  else if (by > 0) does(view, (now) => put(now, "row", selectedRect(now).map.height));
  return true;
}

export const TableKeys = Extension.create({
  name: "tableKeys",
  addKeyboardShortcuts() {
    return { Tab: () => goes(this.editor.view, 1), "Shift-Tab": () => goes(this.editor.view, -1) };
  },
});
