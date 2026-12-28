// Where the caret is, known to a canvas's editor before what is done there is.
// The browser says that a press or a key moved the caret only as it next
// draws: a Backspace right after Home, or a thread opened by the very press,
// would come upon the caret where it was before — the words joined where the
// line was to come out of its list, the caret back in the title.
import { Plugin, TextSelection } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";

import { imeComposing } from "@leafen/shared-web/fieldKeyBoundary";
import { placeOf } from "./listLines";
import { isOthers } from "./schema";

/** The editor hears now what it would at the next drawing. */
export function caretNow(view: EditorView): void {
  if (!imeComposing(view)) (view as unknown as { domObserver?: { flush?: () => void } }).domObserver?.flush?.();
}

/** Every key is heard so. */
export const keysWhereTheCaretIs = () =>
  new Plugin({ props: { handleDOMEvents: { keydown: (view, event) => (imeComposing(event) || caretNow(view), false) } } });

/** The caret stays in the block it is in as someone else moves that block: put elsewhere it is made anew, and the caret
 * would be left where it was, in the line that came to stand there. */
export const caretWithItsBlock = () =>
  new Plugin({
    appendTransaction: (changes, before, now) => {
      if (!(before.selection instanceof TextSelection) || !changes.some(isOthers)) return null;
      const [anchor, head] = (["$anchor", "$head"] as const).map((end) => {
        const was = before.selection[end], id = String(was.parent.attrs.id ?? "");
        const place = id && String(now.selection[end].parent.attrs.id ?? "") !== id ? placeOf(now.doc, id) : -1;
        return place < 0 ? null : now.doc.resolve(place + 1 + Math.min(was.parentOffset, now.doc.nodeAt(place)!.content.size));
      });
      return anchor || head ? now.tr.setSelection(TextSelection.between(anchor ?? now.selection.$anchor, head ?? now.selection.$head)) : null;
    },
  });
