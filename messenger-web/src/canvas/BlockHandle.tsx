// The ⠿ beside the block the pointer is on: dragged, the block moves
// (useBlockDrag.ts); pressed, its menu — a link to it, what kind of line it
// is, in a callout or not, up or down, a place beside it, and taking it away —
// and who edited it last.
import type { Editor } from "@tiptap/core";
import { useLayoutEffect, useState, type DragEvent } from "react";

import * as I from "../icons";
import { clockShape } from "../myPrefs";
import { Submenu, SubmenuRow } from "../Submenu";
import { Under } from "../Under";
import type { Word, Words } from "../words";
import { holdLine } from "./heldLine";
import { placeOf } from "./listLines";
import { beside, besideIt, step, stepped } from "./lineMoves";
import type { Over } from "./useBlockOver";
import { useLineEdit } from "./useLineEdit";

export function BlockHandle(props: {
  t: Words;
  language: string;
  names: Record<string, string>;
  // The canvas.
  id: string;
  editor: Editor;
  over: Over | null;
  // Its menu open, which keeps the block it is of.
  open: boolean;
  onOpen: (open: boolean) => void;
  onGrab: (event: DragEvent, at: number) => void;
  onCopyLink: (section: string) => void;
  onComment: (over: Over) => void;
  onReact: (over: Over, at: DOMRect) => void;
}) {
  const { t, editor, over, open, onOpen: setOpen } = props;
  // Which of its lines has its own open beside it, and whether the pointer is at the ⠿.
  const [sub, setSub] = useState<"" | "kinds" | "move" | "beside">("");
  const [near, setNear] = useState(false);
  const edit = useLineEdit(props.id, over?.id ?? "", open || near);
  useLayoutEffect(() => {
    if (!open || !over?.id) return;
    holdLine(editor.view, over.id);
    return () => void (editor.isDestroyed || holdLine(editor.view, ""));
  }, [editor, open, over?.id]);
  if (!over) return null;
  // A line of a list leaves it to become something else.
  const listed = over.type === "listItem" || over.type === "taskItem";
  // Where the block is by now: others may have put it, or what is before it, elsewhere with its menu open.
  const here = () => (over.id ? placeOf(editor.state.doc, over.id) : over.at);
  const on = () => (listed ? editor.chain().focus(here() + 2).clearNodes() : editor.chain().focus(here() + 1));
  const line = listed || over.type === "paragraph" || over.type === "heading";
  const act = (run: () => void) => () => {
    setOpen(false);
    setSub("");
    if (here() >= 0) run();
  };
  // A line with others of its own beside it.
  const more = (what: typeof sub, word: Word, lines: [Word, () => void][]) =>
    lines.length > 0 && (
      <SubmenuRow open={sub === what} onOpen={() => setSub(what)} onClose={() => setSub("")} row={<><span>{t(word)}</span><I.CaretRight size={12} /></>}>
        <Submenu>
          {lines.map(([line, run]) => <button key={line} type="button" role="menuitem" onClick={act(run)}>{t(line)}</button>)}
        </Submenu>
      </SubmenuRow>
    );
  const rtl = open && getComputedStyle(editor.view.dom).direction === "rtl";
  const who = edit ? props.names[edit.updated_by] : "";
  const when = edit && new Date(edit.updated * 1000);
  return (
    <div className="m-canvas-handle" style={{ top: over.top }}>
      <button
        type="button"
        draggable
        aria-label={t("sectionMenu")}
        title={t("sectionMenu")}
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        onPointerEnter={() => setNear(true)}
        onPointerLeave={() => setNear(false)}
        onDragStart={(event) => props.onGrab(event, over.at)}
      >
        <span aria-hidden="true">⠿</span>
      </button>
      {open && (
        <Under role="menu" label={t("sectionMenu")} onClose={() => (setOpen(false), setSub(""))}>
          {over.id && <button type="button" role="menuitem" onClick={act(() => props.onCopyLink(over.id))}><span>{t("copySectionLink")}</span></button>}
          {over.id && <button type="button" role="menuitem" onClick={act(() => props.onComment(over))}><span>{t("addComment")}</span></button>}
          {over.id && (
            <button type="button" role="menuitem" onClick={(event) => {
              const at = event.currentTarget.getBoundingClientRect();
              act(() => props.onReact(over, at))();
            }}><span>{t("reactToSection")}</span></button>
          )}
          {line && more("kinds", "turnInto", [
            ["blockParagraph", () => on().setParagraph().run()],
            ["blockH1", () => on().setHeading({ level: 1 }).run()],
            ["blockH2", () => on().setHeading({ level: 2 }).run()],
            ["blockH3", () => on().setHeading({ level: 3 }).run()],
            ["blockChecklist", () => on().toggleTaskList().run()],
            ["blockBullet", () => on().toggleBulletList().run()],
            ["blockOrdered", () => on().toggleOrderedList().run()],
            ["blockQuote", () => on().toggleBlockquote().run()],
          ])}
          {(line || over.type === "callout") && (
            <button type="button" role="menuitem" onClick={act(() => void on().toggleWrap("callout").run())}><span>{t(over.type === "callout" ? "removeCallout" : "addCallout")}</span></button>
          )}
          {more("move", "moveLine", ([["moveUp", -1], ["moveDown", 1]] as const).filter(([, by]) => stepped(editor.state, here(), by)).map(([word, by]) => [word, () => step(editor, here(), by)]))}
          {more("beside", "addSectionBeside", ([["addOnLeft", rtl], ["addOnRight", !rtl]] as const).filter(([, after]) => besideIt(editor.state, here(), after)).map(([word, after]) => [word, () => beside(editor, here(), after)]))}
          <div className="m-menu-line" role="separator" />
          <button
            type="button"
            role="menuitem"
            className="m-danger"
            onClick={act(() => {
              const { doc } = editor.state;
              const at = doc.resolve(here());
              const node = at.nodeAfter;
              if (!node) return;
              // The only line of a list goes with the list.
              const gone = listed && at.parent.childCount === 1 ? { from: at.before(), to: at.after() } : { from: at.pos, to: at.pos + node.nodeSize };
              // A canvas always has a line to write on.
              if (doc.childCount <= 2 && doc.resolve(gone.from).depth === 0) editor.chain().focus().insertContentAt(gone, { type: "paragraph" }).run();
              else editor.chain().focus().deleteRange(gone).run();
            })}
          >
            <span>{t("removeSection")}</span>
          </button>
          {who && when && (
            <p className="m-menu-note">
              {t("lastUpdatedBy", {
                name: who,
                when: new Intl.DateTimeFormat(props.language, { ...(when.getFullYear() === new Date().getFullYear() ? {} : { year: "numeric" }), month: "long", day: "numeric", ...clockShape() }).format(when),
              })}
            </p>
          )}
        </Under>
      )}
    </div>
  );
}
