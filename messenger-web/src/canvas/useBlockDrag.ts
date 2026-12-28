// A canvas's block dragged: by its ⠿, or a card by itself. A line shows where it would go — between two lines, by how
// far down the pointer is alone, in the margin beside the words as on them — and there it goes as it is let go of. Of
// what stands side by side (columns, a table's cells), and of a callout or a quote, it is the one under the pointer.
import type { Editor } from "@tiptap/core";
import { Slice } from "@tiptap/pm/model";
import type { NodeSelection } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import { useEffect, useRef, useState, type DragEvent as Drag, type RefObject } from "react";

import { linesOf, pageAt, placeOf, type Page } from "./listLines";
import { blocksHeld, heldAt, mayGo, moved, type Goal, type Held } from "./movedLines";

const MAC = /Mac|iPhone|iPad/.test(navigator.platform);
const PAGES = "[data-callout], [data-column], blockquote, td, th";

/** Where the line to drop at shows, on the page the canvas is on. */
export type DropLine = { top: number; left: number; width: number };

/** Between which lines of a page something at a height goes, and how high that is. */
function between(view: EditorView, page: Page, y: number): { at: number; top: number } | null {
  const lines = linesOf(page.node.content);
  const boxOf = (at: number) => {
    const line = lines[at]!;
    const shown = (place: number) => (view.nodeDOM(page.start + place) as HTMLElement | null)?.getBoundingClientRect();
    const first = shown(line.from + (line.item ? 1 : 0)), last = line.own.length > 1 ? shown(line.to - line.own.at(-1)!.nodeSize) : first;
    return first && { top: first.top, bottom: (last ?? first).bottom };
  };
  // The first of them whose middle is under that height, the title never.
  let from = lines[0]?.own[0]?.type.name === "title" ? 1 : 0, to = lines.length;
  const first = from;
  while (from < to) {
    const middle = (from + to) >> 1, box = boxOf(middle);
    if (!box) return null;
    if (y < (box.top + box.bottom) / 2) to = middle;
    else from = middle + 1;
  }
  const above = from > first ? boxOf(from - 1) : null, below = from < lines.length ? boxOf(from) : null;
  if (!above && !below) return null;
  return { at: from, top: above && below ? (above.bottom + below.top) / 2 : below ? below.top - 3 : above!.bottom + 3 };
}

/** Where what is held goes, let go of at a point: in the innermost there that may have it. */
function goalAt(view: EditorView, held: Held, x: number, y: number): { goal: Goal; line: DropLine } | null {
  const pages: HTMLElement[] = [];
  const under = document.elementFromPoint(x, y);
  for (let one = under?.closest<HTMLElement>(PAGES); one && view.dom.contains(one); one = one.parentElement?.closest<HTMLElement>(PAGES)) {
    const box = one.getBoundingClientRect();
    // At its very edge, before it or after it is meant.
    if (one.matches("[data-callout], blockquote") ? y > box.top + 6 && y < box.bottom - 6 : true) pages.push(one);
  }
  for (const dom of [...pages, view.dom as HTMLElement]) {
    const page = dom === view.dom ? { node: view.state.doc, start: 0 } : pageAt(view.state.doc.resolve(view.posAtDOM(dom, 0)));
    const place = between(view, page, y);
    if (!place || !mayGo(held, { page, at: place.at })) continue;
    const box = dom.getBoundingClientRect(), style = getComputedStyle(dom);
    const [before, after] = [parseFloat(style.paddingLeft), parseFloat(style.paddingRight)];
    return { goal: { page, at: place.at }, line: { top: place.top, left: box.left + before, width: box.width - before - after } };
  }
  return null;
}

export function useBlockDrag(editor: Editor, box: RefObject<HTMLDivElement | null>): { line: DropLine | null; grab: (event: Drag, at: number) => void } {
  const [line, setLine] = useState<DropLine | null>(null);
  // The block held, by its ID: others may write above it meanwhile.
  const id = useRef("");
  useEffect(() => {
    const place = box.current;
    if (!place) return;
    const holding = (): Held | null => {
      const { state, view } = editor;
      const card = (view.dragging as { node?: NodeSelection } | null)?.node;
      const at = id.current ? placeOf(state.doc, id.current) : card?.node.isBlock ? card.from : -1;
      return at < 0 ? null : heldAt(state, at);
    };
    const heard = (event: DragEvent, held: Held) => {
      event.preventDefault();
      event.stopPropagation();
      return goalAt(editor.view, held, event.clientX, event.clientY);
    };
    const over = (event: DragEvent) => {
      const held = holding();
      if (!held) return;
      const found = heard(event, held);
      if (event.dataTransfer) event.dataTransfer.dropEffect = !found ? "none" : copies(event) ? "copy" : "move";
      const page = place.getBoundingClientRect();
      setLine(found && { ...found.line, top: found.line.top - page.top + place.scrollTop, left: found.line.left - page.left });
    };
    const drop = (event: DragEvent) => {
      const held = holding();
      if (!held) return;
      const found = heard(event, held);
      const change = found && moved(editor.state.tr, held, found.goal, copies(event));
      end();
      if (change) editor.view.dispatch(change.setMeta("uiEvent", "drop"));
      editor.view.focus();
    };
    const copies = (event: DragEvent) => (MAC ? event.altKey : event.ctrlKey);
    const left = (event: DragEvent) => !(event.relatedTarget instanceof Node && place.contains(event.relatedTarget)) && setLine(null);
    const end = () => ((id.current = ""), (editor.view.dragging = null), setLine(null));
    place.addEventListener("dragover", over, true);
    place.addEventListener("drop", drop, true);
    place.addEventListener("dragleave", left);
    window.addEventListener("dragend", end);
    return () => {
      place.removeEventListener("dragover", over, true);
      place.removeEventListener("drop", drop, true);
      place.removeEventListener("dragleave", left);
      window.removeEventListener("dragend", end);
    };
  }, [editor, box]);
  const grab = (event: Drag, at: number) => {
    const { state, view } = editor;
    const held = heldAt(state, at);
    if (!held) return event.preventDefault();
    id.current = String(state.doc.nodeAt(at)?.attrs.id ?? "");
    const { dom, text } = view.serializeForClipboard(new Slice(blocksHeld(held), 0, 0));
    event.dataTransfer.clearData();
    event.dataTransfer.setData("text/html", dom.innerHTML);
    event.dataTransfer.setData("text/plain", text);
    event.dataTransfer.effectAllowed = "copyMove";
    const shown = view.nodeDOM(at);
    if (held.many) {
      // All of it goes: all of it is what the pointer has.
      const all = document.createElement("div");
      all.className = "m-canvas-words m-canvas-carried";
      all.style.width = `${view.dom.clientWidth}px`;
      all.append(...dom.childNodes);
      document.body.append(all);
      event.dataTransfer.setDragImage(all, 0, 0);
      window.setTimeout(() => all.remove());
    } else if (shown instanceof HTMLElement) event.dataTransfer.setDragImage(shown, 0, 0);
  };
  return { line, grab };
}
