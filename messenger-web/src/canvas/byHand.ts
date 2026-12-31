// A row or a column of a canvas's table chosen by its hand is what is done to next, and the caret is still where it was:
// what one types goes on there, and the choice is over. Known by its line and how far in it is, as others' changes draw
// the table anew. ⌫, copying, and ⇧ with an arrow are the choice's.
import { Extension } from "@tiptap/core";
import { Plugin, PluginKey, Selection, TextSelection, type EditorState, type Transaction } from "@tiptap/pm/state";
import { CellSelection } from "@tiptap/pm/tables";
import type { EditorView } from "@tiptap/pm/view";

import { fieldKey, imeComposing, imeContinuing } from "@leafen/shared-web/fieldKeyBoundary";
import { caretNow } from "./caretNow";
import { placeOf } from "./listLines";

type Caret = { line: string; in: number };
const CHOSEN = new PluginKey<Caret | null>("chosenByHand");

/** Where the caret is, or was as the rows or the columns now chosen were: in the table that starts there, or at the end of
 * the cell whose hand is pressed. */
function caretFor(state: EditorState, tableStart: number, cell: number): Caret {
  const held = CHOSEN.getState(state), { $head } = state.selection;
  if (held) return held;
  const here = state.selection instanceof TextSelection && Array.from({ length: $head.depth + 1 }, (_, depth) => $head.start(depth)).includes(tableStart);
  const $at = here ? $head : Selection.near(state.doc.resolve(cell + state.doc.nodeAt(cell)!.nodeSize), -1).$head;
  return { line: String($at.parent.attrs.id ?? ""), in: $at.parentOffset };
}

/** Says of a change that it chooses rows or columns by a cell's hand. */
export const byHand = (state: EditorState, change: Transaction, tableStart: number, cell: number): Transaction =>
  change.setMeta(CHOSEN, caretFor(state, tableStart, cell));

/** Whether what is chosen is rows or columns chosen so. */
export const isByHand = (state: EditorState): boolean => Boolean(CHOSEN.getState(state));

/** The caret back where it was — its line gone, at the end of the first cell chosen; false where nothing is chosen so. */
function goBack(view: EditorView): boolean {
  const { state } = view, { doc, selection } = state, held = CHOSEN.getState(state);
  if (!held || !(selection instanceof CellSelection)) return false;
  const at = placeOf(doc, held.line), cell = selection.$anchorCell;
  const there = at < 0 ? Selection.near(doc.resolve(cell.pos + cell.nodeAfter!.nodeSize), -1) : TextSelection.create(doc, at + 1 + Math.min(held.in, doc.nodeAt(at)!.content.size));
  view.dispatch(state.tr.setSelection(there).scrollIntoView());
  return true;
}

/** Whether a key writes, or goes on from where the caret is. */
const goesOn = (event: KeyboardEvent): boolean => {
  if (imeComposing(event)) return !imeContinuing(event);
  if ((event.ctrlKey || event.metaKey) && !event.getModifierState("AltGraph")) return false;
  const meant = fieldKey(event);
  return meant === "confirm" || meant === "tab" || [...event.key].length === 1 || (!event.shiftKey && /^(Arrow|Home$|End$)/.test(event.key));
};

export const ByHand = Extension.create({
  name: "byHand",
  // Before what else hears a key: the caret is there by then.
  priority: 1000,
  addProseMirrorPlugins: () => [
    new Plugin<Caret | null>({
      key: CHOSEN,
      state: {
        init: () => null,
        apply: (change, held, _before, now) => (now.selection instanceof CellSelection ? (change.getMeta(CHOSEN) as Caret | undefined) ?? held : null),
      },
      props: {
        handleDOMEvents: {
          keydown(view, event) {
            if (!isByHand(view.state) || !view.editable || !goesOn(event)) return false;
            caretNow(view);
            return goBack(view), false;
          },
        },
        // Letters no key said (dictated, chosen from a list).
        handleTextInput: (view, _from, _to, text) => goBack(view) && (view.dispatch(view.state.tr.insertText(text)), true),
      },
    }),
  ],
});
