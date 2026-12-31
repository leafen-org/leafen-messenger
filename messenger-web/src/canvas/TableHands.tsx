// What a canvas's table is worked with: at the row and the column of the cell pointed at — of the one written in, where
// nothing points — what opens their menus, and a dot at the table's end and one at its foot, for one more of either.
// ⌃⇧Enter in a cell goes to them, Tab from one to the next, and Esc back to the cell.
import type { Editor } from "@tiptap/core";
import type { EditorState, Transaction } from "@tiptap/pm/state";
import { CellSelection, isInTable, selectedRect, selectionCell } from "@tiptap/pm/tables";
import { useEffect, useLayoutEffect, useReducer, useRef, useState, type CSSProperties, type RefObject } from "react";

import { goTo } from "../focusRing";
import * as I from "../icons";
import { Under } from "../Under";
import type { Word, Words } from "../words";
import { choose, clear, does, head, headed, join, mayJoin, mayPart, part, put, tableOf, take, type Side } from "./tableEdits";
import "./tableHands.css";

type Place = { top: number; left: number };
/** Where each stands on the page the canvas is on: none for a column that has gone by, out of sight. */
type Hands = { row: Place; column: Place | null; end: Place; foot: Place };

const rtlOf = (editor: Editor) => getComputedStyle(editor.view.dom).direction === "rtl";

function handsAt(editor: Editor, page: HTMLElement, cell: HTMLElement): Hands | null {
  const frame = cell.closest(".tableWrapper"), table = cell.closest("table");
  if (!frame || !table) return null;
  const [box, shown, whole, own] = [page, frame, table, cell].map((one) => one.getBoundingClientRect()) as [DOMRect, DOMRect, DOMRect, DOMRect];
  // From within its edges: read from right to left, a page has its scroll bar on the left.
  const at = (left: number, top: number): Place => ({ left: left - box.left - page.clientLeft + page.scrollLeft, top: top - box.top - page.clientTop + page.scrollTop });
  // What shows of a table wider than its place.
  const left = Math.max(shown.left, whole.left), right = Math.min(shown.right, whole.right);
  const from = Math.max(left, own.left), to = Math.min(right, own.right);
  const rtl = rtlOf(editor);
  return {
    row: at(rtl ? right : left, (own.top + own.bottom) / 2),
    column: to - from > 12 ? at((from + to) / 2, whole.top) : null,
    end: at(rtl ? left : right, (whole.top + whole.bottom) / 2),
    foot: at((left + right) / 2, whole.bottom),
  };
}

/** The cell the caret is in, or the last of those chosen, drawn. */
function cellHere(editor: Editor): HTMLElement | null {
  const shown = isInTable(editor.state) ? editor.view.nodeDOM(selectionCell(editor.state).pos) : null;
  return shown instanceof HTMLElement ? shown : null;
}

export function TableHands({ t, editor, box, asked }: {
  t: Words; editor: Editor; box: RefObject<HTMLDivElement | null>;
  // How many times the keyboard has asked for them.
  asked: number;
}) {
  const [hands, setHands] = useState<Hands | null>(null);
  const [open, setOpen] = useState<Side | "">("");
  const [, again] = useReducer((times: number) => times + 1, 0);
  const own = useRef<HTMLDivElement>(null);
  const cell = useRef<HTMLElement | null>(null);
  // They stay where they are while one of them is pressed, or its menu is open: a press takes the caret off the canvas.
  const [pressed, opened] = [useRef(false), useRef(false)];
  opened.current = open !== "";
  // Asked for by the keyboard: those of the caret's cell, wherever the pointer is, till it goes on to another or the focus
  // leaves them. "coming" until they are there to have it.
  const called = useRef<"" | "coming" | "here">("");
  const look = useRef(() => undefined as void);
  useEffect(() => {
    const page = box.current;
    if (!page) return;
    let pointed: HTMLElement | null = null;
    const hovers = window.matchMedia("(hover: hover)");
    look.current = () => {
      if (editor.isDestroyed) return;
      if (opened.current) {
        // Others' changes may draw the cell anew: the menu is of the row or the column chosen, and goes with it.
        if (!(editor.state.selection instanceof CellSelection)) cell.current = null;
        else if (!cell.current?.isConnected) cell.current = cellHere(editor);
        if (cell.current) again();
        else setOpen("");
      } else if (called.current) {
        if (!cell.current?.isConnected) cell.current = cellHere(editor);
      } else if (!pressed.current) cell.current = pointed?.isConnected ? pointed : !hovers.matches && editor.view.hasFocus() ? cellHere(editor) : null;
      const now = cell.current?.isConnected ? handsAt(editor, page, cell.current) : null;
      setHands((was) => (JSON.stringify(was) === JSON.stringify(now) ? was : now));
    };
    const see = () => look.current();
    const point = (event: MouseEvent) => {
      const under = event.target instanceof Element ? event.target : null;
      if (own.current?.contains(under)) return;
      const on = under?.closest<HTMLElement>("td, th");
      const edge = pointed?.isConnected && pointed.closest(".tableWrapper")?.getBoundingClientRect();
      // Still that cell a little past the table's edge, on the way to what stands on it.
      const near = edge && event.clientX > edge.left - 16 && event.clientX < edge.right + 16 && event.clientY > edge.top - 16 && event.clientY < edge.bottom + 16;
      const next = on && editor.view.dom.contains(on) ? on : near ? pointed : null;
      if (next === pointed) return;
      pointed = next;
      called.current = "";
      see();
    };
    const away = () => ((pointed = null), see());
    // Once what was pressed is done: a menu keeps its presses to itself, so it is heard before.
    const letGo = () => void window.setTimeout(() => {
      if (!pressed.current) return;
      pressed.current = false;
      see();
    });
    page.addEventListener("mousemove", point);
    page.addEventListener("mouseleave", away);
    page.addEventListener("scroll", see, true);
    window.addEventListener("click", letGo, true);
    window.addEventListener("pointercancel", letGo);
    const sized = new ResizeObserver(see);
    sized.observe(page);
    sized.observe(editor.view.dom);
    editor.on("transaction", see).on("focus", see).on("blur", see);
    return () => {
      page.removeEventListener("mousemove", point);
      page.removeEventListener("mouseleave", away);
      page.removeEventListener("scroll", see, true);
      window.removeEventListener("click", letGo, true);
      window.removeEventListener("pointercancel", letGo);
      sized.disconnect();
      editor.off("transaction", see).off("focus", see).off("blur", see);
    };
  }, [editor, box]);
  useEffect(() => {
    const here = asked ? cellHere(editor) : null;
    if (!here) return;
    cell.current = here;
    called.current = "coming";
    here.scrollIntoView({ block: "nearest", inline: "nearest" });
    look.current();
    again();
  }, [asked]);
  useLayoutEffect(() => {
    if (called.current !== "coming" || !own.current) return;
    goTo(own.current.querySelector("button"));
    called.current = "here";
  });
  if (!hands) return null;

  // Its menu is of the whole row or column of the cell, chosen.
  const openAt = (side: Side) => {
    if (!cell.current?.isConnected) return;
    if (choose(editor.view, editor.view.posAtDOM(cell.current, 0) - 1, side)) setOpen(side);
  };
  // What was chosen stays so, and the keys are the canvas's again — or the hand's, where they opened it (menuKeys.ts).
  const closed = () => {
    setOpen("");
    if (!called.current) editor.view.focus();
  };
  const act = (run: (state: EditorState) => Transaction | null) => () => {
    setOpen("");
    if (isInTable(editor.state)) does(editor.view, run);
  };
  const more = (side: Side) => {
    if (!cell.current?.isConnected) return;
    // At the end of the table that cell is in, wherever the caret is.
    does(editor.view, (state, at) => {
      const table = tableOf(state, at);
      return put(state, side, side === "row" ? table.bottom : table.right, table);
    }, editor.view.posAtDOM(cell.current, 0) - 1);
  };
  const line = (word: Word, run: (state: EditorState) => Transaction | null, danger = false) => (
    <button type="button" role="menuitem" className={danger ? "m-danger" : undefined} onClick={act(run)}><span>{t(word)}</span></button>
  );
  const menu = (side: Side) => {
    const { state } = editor;
    if (!isInTable(state)) return null;
    const rect = selectedRect(state), row = side === "row", rtl = rtlOf(editor);
    // Only the first may be the header.
    const atFirst = (row ? rect.top : rect.left) === 0, first = headed(rect.table, side);
    const before = (now: EditorState) => put(now, side, row ? selectedRect(now).top : selectedRect(now).left);
    const after = (now: EditorState) => put(now, side, row ? selectedRect(now).bottom : selectedRect(now).right);
    return (
      <Under role="menu" label={t(row ? "rowMenu" : "columnMenu")} onClose={closed}>
        {line(row ? "rowAbove" : "columnOnLeft", rtl && !row ? after : before)}
        {line(row ? "rowBelow" : "columnOnRight", rtl && !row ? before : after)}
        {(mayPart(state) || mayJoin(state)) && <div className="m-menu-line" role="separator" />}
        {mayPart(state) ? line("unmergeCells", part) : mayJoin(state) && line("mergeCells", join)}
        <div className="m-menu-line" role="separator" />
        {atFirst && (
          <button type="button" role="menuitemcheckbox" aria-checked={first} onClick={act((now) => head(now, side))}>
            <span>{t(row ? "headerRow" : "headerColumn")}</span>
            {first && <I.Check size={16} />}
          </button>
        )}
        {line("clearCells", clear)}
        {line(row ? "deleteRow" : "deleteColumn", (now) => take(now, side), true)}
      </Under>
    );
  };
  const hand = (side: Side, at: Place) => {
    const word = t(side === "row" ? "rowMenu" : "columnMenu");
    return (
      <div className="m-table-hand" data-side={side} style={at as CSSProperties}>
        <button type="button" aria-label={word} title={word} aria-expanded={open === side} onClick={() => (open === side ? closed() : openAt(side))}><I.Dots size={12} /></button>
        {open === side && menu(side)}
      </div>
    );
  };
  const dot = (side: Side, at: Place) => {
    const word = t(side === "row" ? "addRow" : "addColumn");
    return <button type="button" className="m-table-more" style={at as CSSProperties} aria-label={word} title={word} onClick={() => more(side)}><I.Plus size={10} /></button>;
  };
  return (
    <div className="m-canvas-hands" ref={own} onPointerDown={() => (pressed.current = true)}
      onBlur={() => requestAnimationFrame(() => {
        if (called.current !== "here" || own.current?.contains(document.activeElement)) return;
        called.current = "";
        look.current();
      })}
      onKeyDown={(event) => {
        if (event.key !== "Escape" || open) return;
        event.preventDefault();
        event.stopPropagation();
        editor.view.focus();
      }}>
      {hand("row", hands.row)}
      {hands.column && hand("column", hands.column)}
      {dot("column", hands.end)}
      {dot("row", hands.foot)}
    </div>
  );
}
