// A canvas's tables stay tables: rows of the same columns, whatever is done to them. What is done here is put right with
// it. What others' changes and one's own came to together is put right by the screens that changed the table, as no step
// of anyone's to take back; a screen that only looks on writes nothing, for what it writes is said to be its person's.
import type { Node } from "@tiptap/pm/model";
import { Plugin, type Transaction } from "@tiptap/pm/state";
import { CellSelection } from "@tiptap/pm/tables";
import { Mapping } from "@tiptap/pm/transform";
import type { EditorView } from "@tiptap/pm/view";
import { ySyncPluginKey } from "y-prosemirror";

import { cellsChosen, chosenAgain } from "./chosenCells";
import { isRemote } from "./remote";
import { agrees, rewriting, whole } from "./tableGrid";

// Others' changes come one by one: a table is put right once no more of them come for a while — a cell with nothing in
// it yet may have words the next moment —, or after a longer one however many do.
const QUIET = 400;
const LONG = 3_000;
// Of the screens that would, each waits another while, so that one does and the others find it done. Two that do at once
// come to the same (tableGrid.ts).
const TURNS = 8;
const TURN = 120;

type Found = { node: Node; at: number };

/** The tables in a part of a document, from the last. */
function tablesIn(doc: Node, from = 0, to = doc.content.size): Found[] {
  const found: Found[] = [];
  if (from <= to) doc.nodesBetween(from, to, (node, at) => {
    if (node.type.name === "table") found.unshift({ node, at });
    return node.type.name !== "table" && !node.isTextblock;
  });
  return found;
}

/** The tables some changes were in. */
function changed(changes: readonly Transaction[], doc: Node): Found[] {
  let [from, to] = [doc.content.size, 0];
  changes.forEach((change, i) => change.mapping.maps.forEach((map, at) => map.forEach((_from, _to, start, end) => {
    const place = (pos: number, side: number) => changes.slice(i + 1).reduce((now, next) => next.mapping.map(now, side), change.mapping.slice(at + 1).map(pos, side));
    from = Math.min(from, place(start, -1));
    to = Math.max(to, place(end, 1));
  })));
  return tablesIn(doc, from, to);
}

/** Puts a table right, as no step to take back. */
export function putRight(view: EditorView, table: Node, at: number): Mapping {
  const moved = new Mapping();
  for (const step of rewriting(table, whole(table))) {
    const change = step(view.state.tr, at).setMeta("addToHistory", false);
    moved.appendMapping(change.mapping);
    view.dispatch(change);
  }
  return moved;
}

export function tablesWhole(): Plugin {
  // The tables this screen changed, by their IDs; and since when others' changes to the canvas wait to be looked at.
  const mine = new Set<string>();
  let since = 0;
  let timer = 0;
  const mend = (view: EditorView) => {
    since = 0;
    if (view.isDestroyed || !view.editable) return;
    for (const { node, at } of tablesIn(view.state.doc)) if (mine.has(String(node.attrs.id)) && !agrees(node)) putRight(view, node, at);
  };
  let came = false;
  return new Plugin({
    appendTransaction(changes, before, now) {
      if (changes.some((one) => one.docChanged && isRemote(one))) {
        came = true;
        // The document comes anew with theirs: the cells chosen are chosen in it still.
        const cells = now.selection instanceof CellSelection ? null : cellsChosen(before.selection);
        const still = cells && chosenAgain(now.doc, cells);
        return still && now.tr.setSelection(still);
      }
      if (!changes.some((one) => one.docChanged)) return null;
      const change = now.tr;
      let were: Found[] | null = null;
      for (const { node, at } of changed(changes, now.doc)) {
        mine.add(String(node.attrs.id));
        if (agrees(node, true)) continue;
        // One that was awry before is no doing of this change: it waits for the rest of the others'.
        const was = (were ??= tablesIn(before.doc)).find((one) => one.node.attrs.id === node.attrs.id);
        if (!was || agrees(was.node, true)) for (const step of rewriting(node, whole(node))) step(change, at);
      }
      return change.docChanged ? change : null;
    },
    view: () => ({
      update(view) {
        if (!came) return;
        came = false;
        if (mine.size === 0) return;
        since ||= Date.now();
        window.clearTimeout(timer);
        const turn = ((ySyncPluginKey.getState(view.state) as { doc?: { clientID: number } } | undefined)?.doc?.clientID ?? 0) % TURNS;
        timer = window.setTimeout(() => mend(view), Math.min(QUIET, Math.max(0, since + LONG - Date.now())) + turn * TURN);
      },
    }),
  });
}
