// What is pasted or dropped is there after. The editor's package fits words chosen from the middle of lists, columns or
// callouts into where they go; at some of them it fails, and nothing would be put in. Those are put in as their lines
// (pastedLines.ts), out of what was chosen only in part.
import { Extension } from "@tiptap/core";
import { Fragment, Slice, type Node } from "@tiptap/pm/model";
import { Plugin, Selection, type EditorState, type Transaction } from "@tiptap/pm/state";
import { dropPoint } from "@tiptap/pm/transform";

import { blocksOf, isList, levelled, linesOf, pageAt } from "./listLines";
import { pasted, withoutChosen } from "./pastedLines";

/** The blocks of a choice, each whole and one the page may hold: those of what it only begins or ends in, or that can't
 * stand there, without that. */
function whole(content: Fragment, start: number, end: number, page: Node): Node[] {
  const stands = (block: Node) => page.contentMatchAt(page.childCount).matchType(block.type) !== null;
  const { paragraph } = page.type.schema.nodes;
  const blocks: Node[] = [];
  content.forEach((block, _, at) => {
    const [first, last] = [at === 0 ? start : 0, at === content.childCount - 1 ? end : 0];
    if (isList(block)) {
      const items = block.children.map((item, nth) =>
        item.copy(Fragment.from(whole(item.content, nth === 0 ? first - 2 : 0, nth === block.childCount - 1 ? last - 2 : 0, item))));
      blocks.push(block.copy(Fragment.from(items)));
    } else if (block.isTextblock && !stands(block)) {
      const { code } = block.type.spec;
      blocks.push(...(code ? block.textContent.split("\n").map((line) => paragraph!.create(null, line ? page.type.schema.text(line) : null)) : [paragraph!.create(null, block.content)]));
    } else if (block.isTextblock || (stands(block) && first <= 0 && last <= 0)) blocks.push(block);
    else if (!block.isLeaf) blocks.push(...whole(block.content, first - 1, last - 1, page));
  });
  return blocks;
}

/** A change as it is made, where it can be; else null. */
function made(make: () => Transaction | null): Transaction | null {
  try {
    const change = make();
    change?.doc.check();
    return change;
  } catch {
    return null;
  }
}

/** Puts a slice in place of what is chosen in a change, begun anew for each way there is: as the package does (usual), or as its lines. */
function put(begin: () => Transaction, slice: Slice, usual: () => Transaction): { change: Transaction; lined: boolean } | null {
  const as = made(usual);
  if (as) return { change: as, lined: false };
  const page = pageAt(begin().selection.$from).node;
  const lines = linesOf(Fragment.from(whole(slice.content, slice.openStart, slice.openEnd, page))).filter((line) => line.own.length > 0);
  if (lines.length === 0) return null;
  const blocks = blocksOf(levelled(lines)), open = (block: Node) => (block.type.name === "paragraph" ? 1 : 0);
  const change = made(() => pasted(begin(), new Slice(Fragment.from(blocks), 0, 0)))
    ?? made(() => begin().replaceSelection(new Slice(Fragment.from(blocks), open(blocks[0]!), open(blocks.at(-1)!))))
    ?? made(() => begin().replaceSelection(new Slice(Fragment.from(blocks), 0, 0)));
  return change && { change, lined: true };
}

/** A block alone and whole, a card or a picture say, has a way of its own. */
const oneBlock = ({ content, openStart, openEnd }: Slice) => content.childCount === 1 && openStart === 0 && openEnd === 0;

function dropped(state: EditorState, slice: Slice, at: number, move: boolean) {
  const place = dropPoint(state.doc, at, slice) ?? at;
  const begin = () => {
    const change = move ? withoutChosen(state.tr) : state.tr;
    return change.setSelection(Selection.near(change.doc.resolve(change.mapping.map(place))));
  };
  return put(begin, slice, () => {
    const change = move ? state.tr.deleteSelection() : state.tr, to = change.mapping.map(place);
    return change.replaceRange(to, to, slice);
  });
}

export const PastedWhole = Extension.create({
  name: "pastedWhole",
  // After all that has a way of its own with what is pasted.
  priority: 1,
  addProseMirrorPlugins: () => [
    new Plugin({
      props: {
        handlePaste(view, _event, slice) {
          if (slice.size === 0 || oneBlock(slice)) return false;
          const now = put(() => view.state.tr, slice, () => view.state.tr.replaceSelection(slice));
          if (now) view.dispatch(now.change.scrollIntoView().setMeta("paste", true).setMeta("uiEvent", "paste"));
          return now !== null;
        },
        handleDrop(view, event, slice, move) {
          const at = view.posAtCoords({ left: event.clientX, top: event.clientY });
          if (!at || slice.size === 0 || oneBlock(slice)) return false;
          const now = dropped(view.state, slice, at.pos, move);
          if (!now?.lined) return false;
          view.focus();
          view.dispatch(now.change.scrollIntoView().setMeta("uiEvent", "drop"));
          return true;
        },
      },
    }),
  ],
});
