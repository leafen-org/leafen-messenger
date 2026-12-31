// A canvas's table as the columns its cells are of. A column has a name, kept on each of its cells, for the shared
// document knows a table only as rows of cells: a row someone puts in while another puts in or takes away a column has a
// cell too few or too many, and by their places alone all that is written after it would stand under the wrong column.
// By the names every cell goes where it was written, and what is missing there is an empty cell (whole).
import type { Node } from "@tiptap/pm/model";
import type { Transaction } from "@tiptap/pm/state";
import { TableMap, tableNodeTypes } from "@tiptap/pm/tables";

import { newID } from "./blockIDs";

/** The names of the columns a cell is in, a space between them: one, or as many as it is wide. */
export const COLS = "cols";
/** When a row was put in, on it: none on those the table came with. */
export const SINCE = "since";
/** Whether a cell is a header, where it is another by now than it was made: made anew as the other, what someone writes
 * in it this moment would be lost with it. */
export const HEAD = "head";

/** Whether a cell is a header. */
export const isHead = (cell: Node): boolean => (cell.attrs[HEAD] as boolean | null) ?? cell.type.spec.tableRole === "header_cell";

/** A cell of the table that begins at a place made a header, or one like any other. */
export function asHead(change: Transaction, table: number, { node, at }: Placed, on: boolean): void {
  if (isHead(node) !== on) change.setNodeAttribute(table + 1 + at, HEAD, on === (node.type.spec.tableRole === "header_cell") ? null : on);
}

/** A cell where it stands: its columns from left to right, its rows from top to bottom, neither with its end. */
export type Placed = { node: Node; left: number; right: number; top: number; bottom: number; at: number };

/** A row's cell as it is to be, and where in the table it was: -1 for one put in. */
type Made = { node: Node; at: number };

type Cell = { node: Node; at: number; row: number; names: string[] };

/** A name for a column put in. */
export const newName = () => newID().slice(0, 6);

/** Whether anything is written in a cell, or stands in it. */
const says = (cell: Node) => {
  let said = false;
  cell.descendants((node) => ((said ||= node.isText || (node.isAtom && !node.isTextblock)), !said));
  return said;
};

function namesIn(cell: Node): string[] {
  const names = String(cell.attrs[COLS] ?? "").split(" ").filter(Boolean);
  return names.length === cell.attrs.colspan && new Set(names).size === names.length ? names : [];
}

/** A table's cells where they stand. */
export function placedOf(table: Node): Placed[] {
  const map = TableMap.get(table);
  const placed: Placed[] = [];
  map.map.forEach((at, i) => {
    const left = i % map.width, top = Math.floor(i / map.width);
    if ((left > 0 && map.map[i - 1] === at) || (top > 0 && map.map[i - map.width] === at)) return;
    const node = table.nodeAt(at);
    if (node && at > 0) placed.push({ node, at, left, top, right: Math.min(map.width, left + node.attrs.colspan), bottom: Math.min(map.height, top + node.attrs.rowspan) });
  });
  return placed;
}

/** The names of a table's columns, by where they are: by their number in one that has none yet, as every screen would name them. */
export function columnNames(table: Node): string[] {
  const names: (string | undefined)[] = Array.from({ length: TableMap.get(table).width }, () => undefined);
  let any = false;
  for (const { node, left } of placedOf(table)) namesIn(node).forEach((name, i) => {
    any = true;
    if (!names.includes(name)) names[left + i] ??= name;
  });
  return names.map((name, i) => name ?? (any ? newName() : String(i)));
}

/** Every cell of the table that begins at a place given the names of the columns it is in. */
export function named(change: Transaction, table: number, names: string[]): Transaction {
  const node = change.doc.nodeAt(table);
  if (node) for (const cell of placedOf(node)) {
    const cols = names.slice(cell.left, cell.right).join(" ");
    if (cell.node.attrs[COLS] !== cols) change.setNodeAttribute(table + 1 + cell.at, COLS, cols);
  }
  return change;
}

/** Whether a table's rows are of the same columns, and its cells in those they say; and (all) whether each says so, where any does. */
export function agrees(table: Node, all = false): boolean {
  if (TableMap.get(table).problems?.some((one) => all || one.type !== "colwidth mismatch")) return false;
  const names: string[] = [];
  let [some, none] = [false, false];
  for (const { node, left } of placedOf(table)) {
    const own = namesIn(node);
    if (own.length === 0) none = true;
    else some = true;
    if (own.some((name, i) => (names[left + i] ??= name) !== name)) return false;
    // The same lines twice in it: two screens put them there at once.
    const lines = node.content.content.map((line) => line.attrs.id).filter(Boolean);
    if (new Set(lines).size < lines.length) return false;
  }
  const said = names.filter(Boolean);
  return new Set(said).size === said.length && !(all && some && none);
}

/** A table's cells by rows, each with the names of its columns: those it says, else those of the place it is at. */
function cellsOf(table: Node): Cell[][] {
  const map = TableMap.get(table);
  const known = columnNames(table);
  const askew = map.problems?.some((one) => one.type !== "colwidth mismatch");
  const rows: Cell[][] = [];
  table.forEach((row, start, top) => {
    const cells: Cell[] = [];
    row.forEach((node, inRow) => {
      const at = start + 1 + inRow, left = map.map.indexOf(at) % map.width;
      const said = namesIn(node);
      // One that says none in a row of another width may be of any of them: of the first that no other there is of.
      const free = (i: number) => (known[i] && !(askew && row.content.content.some((one) => namesIn(one).includes(known[i]!))) ? known[i]! : `${top}-${left + i}`);
      cells.push({ node, at, row: top, names: said.length > 0 || left < 0 ? said : Array.from({ length: node.attrs.colspan }, (_, i) => free(left + i)) });
    });
    rows.push(cells);
  });
  return rows;
}

/** The columns there are, in their order. The rows that were there first tell: one they have not, someone took away while
 * another put in a row that has it still, and it goes unless something is written in it; one they have is a new one,
 * where a row put in this moment has it not. */
function columnsOf(rows: Cell[][], since: number[]): string[] {
  const order: string[] = [];
  // From the rows that say the most of them; what a row says twice, two screens put right at once: it is the last to ask.
  const lines = rows.map((row) => row.flatMap((cell) => cell.names)).map((all) => ({ all, twice: all.length - new Set(all).size }));
  for (const { all } of lines.sort((a, b) => a.twice - b.twice || b.all.length - a.all.length)) {
    let next = 0;
    for (const name of all) {
      const at = order.indexOf(name);
      if (at < 0) order.splice(next++, 0, name);
      else next = Math.max(next, at + 1);
    }
  }
  const all = rows.flat();
  const rowsOf = (cells: Cell[]) => new Set(cells.flatMap((cell) => Array.from({ length: Math.min(cell.node.attrs.rowspan, rows.length - cell.row) }, (_, i) => cell.row + i)));
  // One with no cell left says nothing.
  const said = [...rowsOf(all)], first = Math.min(...said.map((row) => since[row]!));
  const firsts = said.filter((row) => since[row] === first);
  const kept = new Set(order.filter((name) => {
    const its = all.filter((cell) => cell.names.includes(name)), has = rowsOf(its);
    return firsts.filter((row) => has.has(row)).length * 2 >= firsts.length || its.some((cell) => cell.names.length === 1 && says(cell.node));
  }));
  for (const cell of all) if (says(cell.node) && cell.names[0] && !cell.names.some((name) => kept.has(name))) kept.add(cell.names[0]);
  return order.filter((name) => kept.has(name));
}

/** What a cell holds, with another's after its own. Of a line that is there twice — two screens put it there at once —
 * the one that says all the other does; and where neither does both, the second as a line of its own. */
function joined(cell: Node, other?: Node): Node {
  const all = other && says(other) ? [...(says(cell) ? cell.content.content : []), ...other.content.content] : cell.content.content;
  const held: Node[] = [];
  for (const line of all) {
    const at = line.attrs.id ? held.findIndex((one) => one.attrs.id === line.attrs.id) : -1, one = held[at];
    if (!one) held.push(line);
    else if (line.eq(one) || (one.isTextblock && one.textContent.includes(line.textContent))) continue;
    else if (line.isTextblock && line.textContent.includes(one.textContent)) held[at] = line;
    else held.push(line.type.create({ ...line.attrs, id: newID() }, line.content, line.marks));
  }
  return held.length === cell.childCount && held.every((line, i) => line === cell.child(i)) ? cell : cell.type.create(cell.attrs, held);
}

/** The rows of a table made of the same columns again, however two people's changes to it came together: each cell in its
 * column, what is written there with it, and empty ones where there is none. */
export function whole(table: Node): Made[][] {
  const rows = cellsOf(table);
  const names = columnsOf(rows, table.content.content.map((row) => Number(row.attrs[SINCE]) || 0));
  const grid: (Placed | null)[][] = rows.map(() => names.map(() => null));
  // How many rows put in between others a cell over them all took in, their own cells there empty.
  const took = new Map<Placed, Set<number>>();
  const fill = (cell: Placed, value: Placed | null, from = cell.top, to = cell.bottom) => {
    for (let row = from; row < to; row++) for (let col = cell.left; col < cell.right; col++) if (value || grid[row]![col] === cell) grid[row]![col] = value;
  };
  rows.forEach((row, top) => row.forEach((cell) => {
    const places = cell.names.map((name) => names.indexOf(name)).filter((place) => place >= 0);
    if (places.length === 0) return;
    const left = Math.min(...places), right = Math.max(...places) + 1;
    let same: Placed | null = null;
    for (let col = left; col < right; col++) {
      const over = grid[top]![col];
      if (!over) continue;
      if (over.top === top && !says(over.node) && over.left >= left && over.right <= right) fill(over, null);
      else if (over.top === top) same ??= over;
      else if (!says(cell.node) && over.left <= left && over.right >= right) return void took.set(over, (took.get(over) ?? new Set()).add(top));
      else (fill(over, null, top), (over.bottom = top));
    }
    // Two of one column in a row: one of them, with all that is written in both.
    if (same) return void (same.node = joined(same.node, cell.node));
    const placed: Placed = { node: joined(cell.node), at: cell.at, left, right, top, bottom: Math.min(rows.length, top + cell.node.attrs.rowspan) };
    fill(placed, placed);
  }));
  for (const [cell, by] of took) for (let more = by.size; more > 0 && cell.bottom < rows.length && grid[cell.bottom]!.slice(cell.left, cell.right).every((one) => !one); more--) {
    cell.bottom++;
    fill(cell, cell, cell.bottom - 1);
  }
  return laid([...new Set(grid.flat())].filter((one) => one !== null), names, widthsOf(rows.flat(), names), rows.length);
}

/** How wide the columns were made, by their names: 0 for one that is as wide as there is room. */
export const widthsOf = (cells: { node: Node; names: string[] }[], names: string[]): number[] =>
  names.map((name) => cells.map((cell) => Number(cell.node.attrs.colwidth?.[cell.names.indexOf(name)]) || 0).find(Boolean) ?? 0);

/** Cells laid out in rows, those of one column as wide as one another, and an empty one wherever there is none. */
export function laid(cells: Placed[], names: string[], widths: number[], height: number): Made[][] {
  const grid = Array.from({ length: height }, () => names.map((): Placed | null => null));
  for (const cell of cells) for (let row = cell.top; row < cell.bottom; row++) for (let col = cell.left; col < cell.right; col++) grid[row]![col] = cell;
  if (cells.length === 0) return grid.map(() => []);
  const { cell: plain, header_cell: header } = tableNodeTypes(cells[0]!.node.type.schema);
  // The first row and the first column may be headers: past where they meet, what is beside one tells.
  const heads = (line: (Placed | null)[]) => line.slice(1).some(Boolean) && line.slice(1).every((one) => !one || isHead(one.node));
  const of = (node: Node, left: number, right: number, rowspan: number, at: number): Made => {
    const width = widths.slice(left, right);
    const cols = names.slice(left, right).join(" ");
    const { attrs } = node;
    const same = attrs.colspan === right - left && attrs.rowspan === rowspan && attrs[COLS] === cols && width.every((one, i) => (attrs.colwidth?.[i] || 0) === one);
    return { at, node: same ? node : node.type.create({ ...attrs, colspan: right - left, rowspan, [COLS]: cols, colwidth: width.some(Boolean) ? width : null }, node.content) };
  };
  return grid.map((row, top) => row.flatMap((cell, col) => {
    if (cell) return cell.top === top && cell.left === col ? [of(cell.node, cell.left, cell.right, cell.bottom - cell.top, cell.at)] : [];
    const head = heads(row) || heads(grid.map((one) => one[col]!));
    // Its line with its ID: given one after, that would be a step of someone's to take back.
    const line = plain.schema.nodes.paragraph!.create({ id: newID() });
    return [of((head ? header : plain).create(null, line), col, col + 1, 1, -1)];
  }));
}

/** One place of a row that changes: cells made others, or some taken out, or put in. */
type Edit = { at: number; others: (Node | null)[] } | { at: number; out: number } | { at: number; put: Node[] };

function editsOf(row: Node, now: Made[], begins: number): Edit[] {
  let last = -1;
  const kept = now.map((one) => (one.at > last ? ((last = one.at), true) : false));
  const target = (at: number) => now.find((one, i) => kept[i] && one.at === at);
  const edits: Edit[] = [], line: { node: Node; made?: Made }[] = [];
  row.forEach((node, start) => line.push({ node, made: target(begins + start) }));
  const others = line.map(({ node, made }) => (made && made.node !== node ? made.node : null));
  if (others.some(Boolean)) edits.push({ at: 0, others });
  for (let to = line.length - 1; to >= 0; to--) {
    let from = to;
    while (from >= 0 && !line[from]!.made) from--;
    if (from < to) (edits.push({ at: from + 1, out: to - from }), line.splice(from + 1, to - from));
    to = from;
  }
  for (let to = now.length - 1, at = line.length; to >= 0; to--) {
    let from = to;
    while (from >= 0 && !kept[from]) from--;
    if (from < to) edits.push({ at, put: now.slice(from + 1, to + 1).map((one) => one.node) });
    (to = from), at--;
  }
  return edits;
}

/** What makes a table's rows others, in steps that each change a row in one place: the shared document tells a cell by
 * those on both sides of it being as they were, and what another writes in it this moment stays in it. The table that
 * has no cells left goes. */
export function rewriting(table: Node, rows: Made[][]): ((change: Transaction, at: number) => Transaction)[] {
  if (rows.every((row) => row.length === 0)) return [withoutTable];
  const edits = table.content.content.map((row, y) => editsOf(row, rows[y]!, table.content.content.slice(0, y).reduce((sum, one) => sum + one.nodeSize, 1)));
  return Array.from({ length: Math.max(...edits.map((row) => row.length)) }, (_, step) => (change, at) => {
    const now = change.doc.nodeAt(at)!;
    let end = at + now.nodeSize - 1;
    for (let y = now.childCount - 1; y >= 0; y--) {
      const row = now.child(y), edit = edits[y]![step];
      end -= row.nodeSize;
      const placeOf = (cell: number) => end + 1 + row.content.content.slice(0, cell).reduce((sum, one) => sum + one.nodeSize, 0);
      if (!edit) continue;
      if ("out" in edit) change.delete(placeOf(edit.at), placeOf(edit.at + edit.out));
      else if ("put" in edit) change.insert(placeOf(edit.at), edit.put);
      else for (let i = edit.others.length - 1; i >= 0; i--) {
        const [old, other, place] = [row.child(i), edit.others[i], placeOf(i)];
        if (!other) continue;
        if (!old.content.eq(other.content)) change.replaceWith(place + 1, place + 1 + old.content.size, other.content);
        if (!old.sameMarkup(other)) change.setNodeMarkup(place, other.type, other.attrs);
      }
    }
    return change;
  });
}

/** A table taken away; a canvas always has a line to write on. */
export function withoutTable(change: Transaction, at: number): Transaction {
  const { doc } = change;
  const end = at + doc.nodeAt(at)!.nodeSize, $at = doc.resolve(at);
  const only = $at.parent.childCount <= ($at.depth === 0 ? 2 : 1);
  return only ? change.replaceWith(at, end, doc.type.schema.nodes.paragraph!.create()) : change.delete(at, end);
}
