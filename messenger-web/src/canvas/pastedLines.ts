// What becomes of lists as something is taken out of them or put into them. A choice from words to a list's line cut,
// typed over or put something in place of leaves no empty line where the last of it was: what stood under that line goes
// on under the words. Lines pasted into a list's line are lines of that list, each of its kind; and lines pasted before
// a line of another kind (a list before a heading) leave it the line it was.
import { Extension } from "@tiptap/core";
import type { Node, Slice } from "@tiptap/pm/model";
import { Plugin, TextSelection, type Transaction } from "@tiptap/pm/state";
import { ReplaceAroundStep, ReplaceStep } from "@tiptap/pm/transform";

import { newID } from "./blockIDs";
import { endOf, fits, linesOf, pageAt, pageOf, placeOf, RELINED, relined, standing, type Line } from "./listLines";
import { isRemote } from "./remote";
import { LINES } from "./useBlockOver";

/** The list's lines whose words went, or their beginning, with what was before them: the last of them, and those it stood under, from the outermost, each by its ID. */
function lost(changes: readonly Transaction[]): string[] {
  return changes.flatMap((change) => change.steps.flatMap((step, at) => {
    if (!(step instanceof ReplaceStep || step instanceof ReplaceAroundStep) || step.from === step.to) return [];
    const $to = change.docs[at]!.resolve(step.to);
    const gone: string[] = [];
    for (let depth = $to.depth; depth > 0 && step.from < $to.before(depth); depth--) if (LINES.has($to.node(depth).type.name)) gone.unshift(String($to.node(depth).attrs.id ?? ""));
    return gone;
  }));
}

/** Those of them with no words left out of their lists, what is under them a level out where nothing is above it to stand under. */
function tidied(change: Transaction, gone: string[]): Transaction {
  for (const id of gone) {
    const place = placeOf(change.doc, id);
    if (place < 0 || change.doc.nodeAt(place)!.firstChild!.content.size > 0) continue;
    const page = pageAt(change.doc.resolve(place));
    const lines = linesOf(page.node.content);
    const at = lines.findIndex((line) => line.from === place - page.start);
    const above = lines[at - 1], line = lines[at]!;
    if (lines.length === 1) continue;
    const under = lines.slice(at + 1, endOf(lines, at));
    const by = under.length > 0 ? Math.min(0, (above?.item ? above.level + 1 : 0) - under[0]!.level) : 0;
    for (const one of under) one.level = Math.max(0, one.level + by);
    const more = line.own.slice(1);
    if (above?.item) above.own.push(...more);
    lines.splice(at, 1, ...(above?.item ? [] : more.map((own) => alone([own]))));
    const stand = standing(change);
    relined(change, page, lines);
    stand();
  }
  return change;
}

const kindOf = (block: Node, list: Node | null) => (list ? list.type.name : `${block.type.name}${block.attrs.level ?? ""}`);
const named = (block: Node) => (block.attrs.id ? block : block.type.create({ ...block.attrs, id: newID() }, block.content, block.marks));
const alone = (own: Node[]): Line => ({ level: 0, list: null, item: null, own, from: 0, to: 0 });

/** A change with what is chosen out, no line of a list left empty by it. */
export function withoutChosen(change: Transaction): Transaction {
  return change.selection.empty ? change : tidied(change.deleteSelection(), lost([change]));
}

/** Several lines put where the caret of a change is, in place of what is chosen; null where the editor's own way does. */
export function pasted(change: Transaction, slice: Slice): Transaction | null {
  const came = linesOf(slice.content).filter((line) => line.own.length > 0);
  if (came.length < 2 || !came[0]!.own[0]!.isTextblock || came.some((line) => line.own.some((one) => !one.isTextblock && !one.isAtom))) return null;
  withoutChosen(change);
  const { $from } = change.selection;
  const words = $from.parent, at = $from.parentOffset;
  if (!(change.selection instanceof TextSelection) || !words.isTextblock || words.type.spec.code || words.type.name === "title") return null;
  const page = pageOf(change.selection);
  const lines = linesOf(page.node.content);
  const place = lines.findIndex((line) => page.start + line.from + (line.item ? 2 : 1) === $from.start());
  const line = lines[place], last = came.at(-1)!;
  if (!line) return null;
  // Before a line of another kind: it stays the line it is. After words, a list's first line goes on in them, and the rest follow.
  const before = !line.item && at === 0;
  if (!line.item && (before ? words.content.size === 0 || kindOf(last.own.at(-1)!, last.list) === kindOf(words, null) : !came[0]!.item)) return null;
  const least = line.item ? came[0]!.level : Math.min(...came.slice(before ? 0 : 1).map((one) => one.level));
  const { paragraph } = change.doc.type.schema.nodes;
  const [head, tail] = [words.content.cut(0, at), words.content.cut(at)];
  const made: Line[] = [];
  // The lines above one that it may stand beside or under: how far in each was, and is now. And which lists go on in others.
  const stood: { was: number; now: number; list: Node | null }[] = [], within = new Map<Node, Node>();
  for (const one of came) {
    const [block, ...more] = one.own as [Node, ...Node[]];
    const above = made.at(-1);
    let past: (typeof stood)[number] | undefined;
    while (stood.length > 0 && (!one.item || stood.at(-1)!.was > one.level)) past = stood.pop();
    const beside = stood.at(-1)?.was === one.level ? stood.pop()! : null;
    const level = beside?.now ?? Math.max(0, Math.min(line.level + one.level - least, above?.item ? above.level + 1 : above ? 0 : line.item ? line.level : 1));
    // Come to stand beside a line that was further in, it is of that one's list, numbered on from it.
    if (!beside && past?.now === level && past.list && past.list.type === one.list?.type) within.set(one.list, past.list);
    const list = one.list && (within.get(one.list) ?? one.list);
    if (one.item && (above || before || line.item)) stood.push({ was: one.level, now: level, list });
    const own = above || before ? block : words.copy(head.append(block.content));
    if (!line.item) made.push(!above && !before ? { ...line, own: [own] } : { ...one, list, level: one.item ? level : 0, own: [named(own)] }, ...more.map((rest) => alone([rest])));
    else if (above && (!block.isTextblock || block.type.spec.code)) above.own.push(...one.own);
    else {
      // Each a line of the list it is put in, checked as it was where both are lines to check.
      const checked = one.item?.type === line.item.type && (above || words.content.size === 0) ? { checked: one.item.attrs.checked } : {};
      const item = line.item.type.create({ ...(above ? { id: newID() } : line.item.attrs), ...checked });
      made.push({ ...line, level, item, own: [above ? paragraph!.create({ id: newID() }, block.content) : own, ...more] });
    }
  }
  // What is after the caret goes on after the last of them.
  const end = made.at(-1)!, ended = end.own.at(-1)!;
  if (!before && tail.size > 0) {
    if (ended.isTextblock && !ended.type.spec.code) end.own = [...end.own.slice(0, -1), ended.copy(ended.content.append(tail))];
    else made.push({ ...end, item: end.item && end.item.type.create(), own: [paragraph!.create(null, tail)] });
  }
  if (line.item) made.at(-1)!.own.push(...line.own.slice(1));
  const all = [...lines.slice(0, place), ...made, ...lines.slice(before ? place : place + 1)];
  if (!fits(page.node, all)) return null;
  relined(change, page, all);
  const caret = placeOf(change.doc, String(ended.attrs.id ?? ""));
  if (caret < 0) return change;
  return change.setSelection(ended.isTextblock ? TextSelection.create(change.doc, caret + 1 + ended.content.size) : TextSelection.near(change.doc.resolve(caret + ended.nodeSize)));
}

export const PastedLines = Extension.create({
  name: "pastedLines",
  addProseMirrorPlugins: () => [
    new Plugin({
      props: {
        handlePaste: (view, _event, slice) => {
          const change = pasted(view.state.tr, slice);
          if (change) view.dispatch(change.scrollIntoView().setMeta("paste", true).setMeta("uiEvent", "paste"));
          return change !== null;
        },
      },
      appendTransaction(changes, _before, now) {
        const gone = lost(changes.filter((change) => !isRemote(change) && !change.getMeta(RELINED)));
        if (gone.length === 0) return null;
        const change = tidied(now.tr, gone);
        return change.docChanged ? change : null;
      },
    }),
  ],
});
