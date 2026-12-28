// The keys that move a list's line in and out: Tab a level in — the first line of a list too, which has none above it
// to stand under —, ⇧Tab, and ⌫ at its beginning or Enter in it while it is empty a level out, out of the list only
// from the margin. Tab in a list is always the list's: it never takes the focus out of the canvas.
import { Extension, type Editor } from "@tiptap/core";
import { CellSelection } from "@tiptap/pm/tables";

import { chosenOf, deepest, endOf, joined, LEVELS, LISTS, linesOf, pageOf, relined, standing, type Line } from "./listLines";

/** The lists' lines the caret is in, or that are chosen, a level in or out, with those under them; null where there is none. */
function shift(editor: Editor, by: 1 | -1): boolean | null {
  const { state, view } = editor;
  const { selection } = state;
  if (selection instanceof CellSelection) return null;
  const page = pageOf(selection);
  const lines = linesOf(page.node.content);
  const chosen = chosenOf(lines, selection, page.start).filter((at) => lines[at]!.item);
  if (chosen.length === 0) return null;
  const moved: number[] = [];
  let past = 0;
  for (const at of chosen) {
    // One under a line that went, or that couldn't, is as that one is.
    if (at < past) continue;
    past = endOf(lines, at);
    const level = lines[at]!.level + by;
    if (level < 0 || (by > 0 && level > deepest(lines[at - 1]))) continue;
    for (let one = at; one < past; one++) lines[one]!.level += by;
    moved.push(at);
  }
  if (moved.length === 0) return false;
  for (const at of moved) joined(lines, at, at + 1);
  const change = state.tr;
  const stand = standing(change);
  relined(change, page, lines);
  view.dispatch(stand().scrollIntoView());
  return true;
}

/** The line whose words the caret is at the beginning of, and how far in it is. */
function begun(editor: Editor): Line | null {
  const { selection } = editor.state;
  const { $from, empty } = selection;
  if (!empty || $from.parentOffset > 0 || $from.depth < 2) return null;
  const page = pageOf(selection);
  return linesOf(page.node.content).find((line) => line.item && line.from + 2 === $from.pos - page.start) ?? null;
}

export const LineKeys = Extension.create({
  name: "lineKeys",
  // Heard before a list's own keys.
  priority: 500,
  addGlobalAttributes: () => [{
    types: [...LISTS],
    attributes: {
      [LEVELS]: {
        default: null,
        parseHTML: (element: HTMLElement) => Math.min(8, Number(element.dataset.in) || 0) || null,
        renderHTML: (kept: Record<string, unknown>) => (kept[LEVELS] ? { "data-in": kept[LEVELS], style: `--in: ${Number(kept[LEVELS])}` } : {}),
      },
    },
  }],
  addKeyboardShortcuts() {
    const { editor } = this;
    // A line just made by its first signs ("- ") is those signs again first.
    const out = () => (begun(editor)?.level ?? 0) > 0 && (editor.commands.undoInputRule() || shift(editor, -1) === true);
    return {
      Tab: () => {
        const moved = shift(editor, 1);
        // In a table's cell, a Tab the line can't go in by is the table's.
        return moved === true || (moved === false && !editor.isActive("tableCell") && !editor.isActive("tableHeader"));
      },
      "Shift-Tab": () => shift(editor, -1) === true,
      Backspace: out,
      "Mod-Backspace": out,
      Enter: () => {
        const line = begun(editor);
        return line !== null && line.level > 0 && line.own.length === 1 && line.own[0]!.content.size === 0 && shift(editor, -1) === true;
      },
    };
  },
});
