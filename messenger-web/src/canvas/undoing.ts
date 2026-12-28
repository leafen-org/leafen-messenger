// Taking back this screen's own changes to a canvas, and doing them again:
// one history for as long as its editor lasts.
import { AllSelection, NodeSelection, TextSelection } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import { redo, relativePositionToAbsolutePosition, undo, ySyncPluginKey, yUndoPlugin, yUndoPluginKey } from "y-prosemirror";
import { ContentType, isDeleted, Item, Text, UndoManager, XmlElement, type Doc, type RelativePosition, type XmlFragment } from "yjs";
import { fieldEnter } from "@leafen/shared-web/fieldKeyBoundary";

import { cellsChosen, chosenAgain, type Cells } from "./chosenCells";

// Where the caret stood, by the words it stood at (y-prosemirror).
// A block that was chosen is known by its ID too, and a table's cells by those in them: put elsewhere, a block is made anew.
type Stood = { type: string; anchor: RelativePosition | null; head: RelativePosition | null; id?: string; cells?: Cells };
type Binding = { doc: Doc; type: XmlFragment; mapping: Parameters<typeof relativePositionToAbsolutePosition>[3]; beforeTransactionSelection: Stood | null };
type Step = { type: "undo" | "redo"; stackItem: { meta: Map<unknown, unknown> } };

function standAt(view: EditorView, { doc, type, mapping }: Binding, stood: Stood) {
  // All of it, however much of it is there now: no words it stood at to look for.
  if (stood.type === "all") return view.dispatch(view.state.tr.setSelection(new AllSelection(view.state.doc)));
  const cells = stood.cells && chosenAgain(view.state.doc, stood.cells);
  if (cells) return view.dispatch(view.state.tr.setSelection(cells).scrollIntoView());
  const placeOf = (place: RelativePosition | null) => place && relativePositionToAbsolutePosition(doc, type, place, mapping);
  const anchor = placeOf(stood.anchor);
  const head = placeOf(stood.head);
  if (anchor === null || head === null) return;
  const { state } = view;
  let at = anchor;
  if (stood.id) state.doc.descendants((one, place) => (one.attrs.id === stood.id && (at = place), true));
  const node = stood.type === "node" ? state.doc.nodeAt(at) : null;
  const chosen = node ? NodeSelection.create(state.doc, at)
    : TextSelection.between(state.doc.resolve(anchor), state.doc.resolve(head));
  view.dispatch(state.tr.setSelection(chosen).scrollIntoView());
}

/** Whether anything is still in what was put in, once all that was put in it with it is gone: others' words, or a card
 * or a picture of theirs (one that nothing can be in: leaf). */
function holds(type: unknown, leaf: (name: string) => boolean): boolean {
  if (type instanceof Text) return type.length > 0;
  if (!(type instanceof XmlElement)) return false;
  return type.toArray().some((one) => (one instanceof XmlElement && leaf(one.nodeName)) || holds(one, leaf));
}

/** The editor's undo. An editor makes every plugin's view anew whenever one
 * joins or leaves it — the bar over chosen words does as it is drawn —, and
 * y-prosemirror's own view ends the history as it goes. Here the history is
 * the editor's: a view only keeps where the caret stood and puts it back,
 * and the history ends with the editor (endUndoing). */
export function undoing(fragment: XmlFragment) {
  let leaf = (_name: string): boolean => false;
  // The steps there were as one is taken back, or done again.
  let steps: UndoManager["undoStack"] = [];
  const history = new UndoManager(fragment, {
    trackedOrigins: new Set([ySyncPluginKey]),
    // What others wrote in a line, a list or a table one put in stays as that is taken back, and what it stands in with
    // it, as it was put in: its ID, or which column it is of.
    deleteFilter: (item) => {
      if (!(item instanceof Item)) return true;
      if (item.content instanceof ContentType) return !holds(item.content.type, leaf);
      const of = item.parentSub !== null && item.parent instanceof XmlElement ? item.parent : null;
      return !(of?._item && steps.some((step) => isDeleted(step.insertions, item.id) && isDeleted(step.insertions, of._item!.id)) && holds(of, leaf));
    },
    captureTransaction: (change) => change.meta.get("addToHistory") !== false,
  });
  const [back, again] = [history.undo.bind(history), history.redo.bind(history)];
  history.undo = () => ((steps = [...history.undoStack]), back());
  history.redo = () => ((steps = [...history.redoStack]), again());
  const plugin = yUndoPlugin({ undoManager: history });
  const kept = plugin.spec.state!;
  const apply = kept.apply;
  kept.apply = function (this: typeof plugin, transaction, was, before, state) {
    const now = apply.call(this, transaction, was, before, state);
    // What a plugin adds to a change (a new line's ID) is of that change: it stood where it did before that.
    if (transaction.getMeta("appendedTransaction") && now.prevSel !== was.prevSel) return { ...now, prevSel: was.prevSel };
    const stood = now.prevSel as Stood | null;
    if (stood && stood !== was.prevSel) {
      if (before.selection instanceof NodeSelection) stood.id = String(before.selection.node.attrs.id ?? "") || undefined;
      stood.cells = cellsChosen(before.selection) ?? undefined;
    }
    return now;
  };
  plugin.spec.view = (view: EditorView) => {
    const binding = (ySyncPluginKey.getState(view.state) as { binding: Binding }).binding;
    leaf = (name) => view.state.schema.nodes[name]?.isLeaf === true;
    // Before what was written, or before the step that took it back.
    const added = ({ stackItem, type }: Step) => {
      const stepped = type === "redo" || history.redoing;
      stackItem.meta.set(undoing, stepped ? binding.beforeTransactionSelection : (yUndoPluginKey.getState(view.state) as { prevSel: Stood | null }).prevSel);
    };
    const popped = ({ stackItem }: Step) => {
      const stood = stackItem.meta.get(undoing) as Stood | null | undefined;
      if (stood) standAt(view, binding, stood);
    };
    history.on("stack-item-added", added);
    history.on("stack-item-popped", popped);
    return {
      destroy: () => {
        history.off("stack-item-added", added);
        history.off("stack-item-popped", popped);
      },
    };
  };
  // A new line is taken back with the words before it, and what is written
  // in it is a step of its own: told once the line is there.
  const lineMade = () => void window.setTimeout(() => history.stopCapturing());
  plugin.props.handleDOMEvents = {
    keydown: (_view, event) => {
      if (fieldEnter(event)) lineMade();
      return false;
    },
    beforeinput: (view, event) => {
      if (event.inputType === "insertParagraph") lineMade();
      // Undo and redo of the browser's own menu, or a shake of the phone.
      const step = event.inputType === "historyUndo" ? undo : event.inputType === "historyRedo" ? redo : null;
      if (!step) return false;
      event.preventDefault();
      step(view.state);
      return true;
    },
  };
  return plugin;
}

/** What is done next is a step of its own to take back, however soon. */
export function stepEnds(state: Parameters<typeof yUndoPluginKey.getState>[0]): void {
  (yUndoPluginKey.getState(state) as { undoManager: UndoManager } | undefined)?.undoManager.stopCapturing();
}

/** Ends an editor's history, as the editor goes. */
export function endUndoing(state: Parameters<typeof yUndoPluginKey.getState>[0]): void {
  (yUndoPluginKey.getState(state) as { undoManager: UndoManager } | undefined)?.undoManager.destroy();
}
