// The block whose menu is open, marked while it is: what the menu does is to that one. Known by its ID, so it is marked
// still where others move it to meanwhile.
import { Extension } from "@tiptap/core";
import { Plugin, PluginKey } from "@tiptap/pm/state";
import { Decoration, DecorationSet, type EditorView } from "@tiptap/pm/view";

import { isList, placeOf } from "./listLines";

const key = new PluginKey<string>("canvas-held");

/** Marks a block by its ID; none any more with "". */
export function holdLine(view: EditorView, id: string) {
  if ((key.getState(view.state) ?? "") !== id) view.dispatch(view.state.tr.setMeta(key, { id }));
}

export const HeldLine = Extension.create({
  name: "heldLine",
  addProseMirrorPlugins: () => [
    new Plugin<string>({
      key,
      state: { init: () => "", apply: (transaction, id) => (transaction.getMeta(key) as { id: string } | undefined)?.id ?? id },
      props: {
        decorations(state) {
          const at = placeOf(state.doc, key.getState(state) ?? "");
          const node = at < 0 ? null : state.doc.nodeAt(at);
          if (!node) return null;
          const mark = (from: number, size: number) => Decoration.node(from, from + size, { class: "m-canvas-held" });
          if (!isList(state.doc.resolve(at).parent)) return DecorationSet.create(state.doc, [mark(at, node.nodeSize)]);
          // A list's line is its own words, not what is under it.
          const own: Decoration[] = [];
          node.forEach((child, offset) => void (isList(child) || own.push(mark(at + 1 + offset, child.nodeSize))));
          return DecorationSet.create(state.doc, own);
        },
      },
    }),
  ],
});
