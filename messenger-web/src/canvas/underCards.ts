// A picture or a card that is chosen isn't words: what is typed or pasted then goes on a line under it, and never in its
// place. One just put in is left chosen where lines follow it, so what one types next goes under it.
import { Extension } from "@tiptap/core";
import type { Slice } from "@tiptap/pm/model";
import { NodeSelection, Plugin, TextSelection, type EditorState, type Transaction } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";

import { imeComposing, imeContinuing } from "@leafen/shared-web/fieldKeyBoundary";
import { caretNow } from "./caretNow";

/** The line right under the card chosen, the empty one there or a new one, with the caret in it; null where no card is chosen. */
function under({ selection, schema, tr }: EditorState): Transaction | null {
  if (!(selection instanceof NodeSelection) || !selection.node.isBlock || !selection.node.isAtom) return null;
  const { $to, to } = selection, line = schema.nodes.paragraph!;
  if ($to.nodeAfter?.type !== line || $to.nodeAfter.content.size > 0) {
    if (!$to.parent.canReplaceWith($to.index(), $to.index(), line)) return null;
    tr.insert(to, line.create());
  }
  return tr.setSelection(TextSelection.create(tr.doc, to + 1));
}

function goUnder(view: EditorView): boolean {
  const change = view.editable ? under(view.state) : null;
  if (change) view.dispatch(change.scrollIntoView());
  return change !== null;
}

/** A card pasted alone goes where any block pasted does, and is left chosen, as one put in is. */
function cardPasted(view: EditorView, { content, openStart }: Slice): boolean {
  const card = content.firstChild;
  if (!card?.isBlock || !card.isAtom || content.childCount > 1 || openStart > 0) return false;
  const tr = view.state.tr.replaceSelectionWith(card, false);
  let at = -1;
  tr.doc.descendants((node, place) => void (node === card && (at = place)));
  if (at < 0) return false;
  view.dispatch(tr.setSelection(NodeSelection.create(tr.doc, at)).scrollIntoView().setMeta("paste", true).setMeta("uiEvent", "paste"));
  return true;
}

/** Whether a key writes a letter, or begins one that is put together from several (229). */
const writes = (event: KeyboardEvent) =>
  imeComposing(event) || (event.key.length === 1 && (!(event.ctrlKey || event.metaKey) || event.getModifierState("AltGraph")));

export const UnderCards = Extension.create({
  name: "underCards",
  // Before what else hears what is pasted: that finds the caret in the line.
  priority: 1000,
  addProseMirrorPlugins: () => [
    new Plugin({
      props: {
        // The caret is there before the key is anything else's: a letter is written as in any line, and "/" opens its menu.
        handleDOMEvents: {
          keydown(view, event) {
            if (imeContinuing(event) || !writes(event) || !(view.state.selection instanceof NodeSelection)) return false;
            caretNow(view);
            return goUnder(view), false;
          },
        },
        // Letters no key said (dictated, chosen from a list).
        handleTextInput: (view, _from, _to, text) => goUnder(view) && (view.dispatch(view.state.tr.insertText(text)), true),
        handlePaste: (view, _event, slice) => (goUnder(view), cardPasted(view, slice)),
      },
    }),
  ],
});
