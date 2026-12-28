// Cells chosen in a canvas's table, known by the lines in them: where they are is another place with every change of the
// others, and with every one taken back.
import type { Node } from "@tiptap/pm/model";
import type { Selection } from "@tiptap/pm/state";
import { cellAround, CellSelection } from "@tiptap/pm/tables";

import { placeOf } from "./listLines";

/** The first and the last cell chosen, by the ID of a line in each: null where no cells are. */
export type Cells = [string, string];

export function cellsChosen(selection: Selection): Cells | null {
  if (!(selection instanceof CellSelection)) return null;
  const [first, last] = [selection.$anchorCell, selection.$headCell].map(($cell) => {
    let id = "";
    $cell.nodeAfter?.descendants((node) => ((id ||= String(node.attrs.id ?? "")), !id));
    return id;
  });
  return first && last ? [first, last] : null;
}

/** Those cells chosen again, where they are now; null where they are not there, or of two tables. */
export function chosenAgain(doc: Node, cells: Cells): CellSelection | null {
  const [anchor, head] = cells.map((id) => {
    const at = placeOf(doc, id);
    return at < 0 ? null : cellAround(doc.resolve(at + 1));
  });
  return anchor && head && anchor.start(-1) === head.start(-1) ? new CellSelection(anchor, head) : null;
}
