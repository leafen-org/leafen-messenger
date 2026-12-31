// A list made one of another kind, by the bar, a menu or its keys, has its lines as far in as they were. The editor's
// package makes the list anew without how far in it begins, and joins it to the lists beside it however far in those are.
import { commands, Extension } from "@tiptap/core";
import type { Node } from "@tiptap/pm/model";

import { beside, isList, joined, linesOf, pageAt, relined, standing } from "./listLines";

export const ListKinds = Extension.create({
  name: "listKinds",
  addCommands: () => ({
    toggleList: (listKind, itemKind, keepMarks, attributes) => (props) => {
      const { tr, dispatch } = props;
      const { $from, $to } = tr.selection, { nodes } = tr.doc.type.schema;
      const kind = typeof listKind === "string" ? nodes[listKind]! : listKind, item = typeof itemKind === "string" ? nodes[itemKind]! : itemKind;
      let depth = $from.depth;
      while (depth > 0 && !isList($from.node(depth))) depth--;
      const within = $from.blockRange($to), list = $from.node(depth);
      // Not in a list, or in one of that kind: it is wrapped in one, or taken out, as the package does.
      if (depth === 0 || !within || within.depth === 0 || within.depth - depth > 1 || list.type === kind) return commands.toggleList(listKind, itemKind, keepMarks, attributes)(props);
      const page = pageAt($from), lines = linesOf(page.node.content);
      const begins = $from.before(depth) - page.start, ends = begins + list.nodeSize;
      const from = lines.findIndex((line) => line.from > begins), to = from + lines.filter((line) => line.from > begins && line.from < ends).length;
      // Between a list to check and the others its lines are of another kind too, and those of the lists under them go with it.
      const all = list.firstChild!.type !== item;
      const made = new Map<Node, Node>(), as = (one: Node) => kind.create({ id: one.attrs.id, ...attributes });
      for (const line of lines.slice(from, to)) {
        if (!line.list || !line.item || (!all && line.list !== list)) continue;
        if (!made.has(line.list)) made.set(line.list, as(line.list));
        line.list = made.get(line.list)!;
        if (line.item.type !== item) line.item = item.create({ id: line.item.attrs.id });
      }
      joined(lines, from, to);
      // The list after it is one with it too.
      let last = to - 1;
      while (lines[last]!.level > lines[from]!.level) last--;
      const next = beside(lines, last, 1)?.list, now = lines[last]!.list;
      if (next?.type === kind) for (const line of lines) if (line.list === next) line.list = now;
      if (dispatch) {
        const stand = standing(tr);
        relined(tr, page, lines);
        stand();
      }
      return true;
    },
  }),
});
