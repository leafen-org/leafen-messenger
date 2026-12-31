// A change another screen made, brought in by the shared document.
import { ySyncPluginKey } from "y-prosemirror";

export const isRemote = (transaction: { getMeta: (key: typeof ySyncPluginKey) => unknown }): boolean =>
  (transaction.getMeta(ySyncPluginKey) as { isChangeOrigin?: boolean } | undefined)?.isChangeOrigin === true;

// Among those, one a person made there just now: not the document drawn
// whole as the editor opens (binding), nor this screen's own undo.
export const isOthers = (transaction: { getMeta: (key: typeof ySyncPluginKey) => unknown }): boolean => {
  const meta = transaction.getMeta(ySyncPluginKey) as { isChangeOrigin?: boolean; binding?: unknown; isUndoRedoOperation?: boolean } | undefined;
  return meta?.isChangeOrigin === true && !meta.binding && !meta.isUndoRedoOperation;
};
