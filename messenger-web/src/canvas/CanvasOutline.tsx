// A canvas's headings in the margin before its words: a short line for each,
// the one being read blue; pointed at, or its keys there, the headings by
// their words, each going to its own.
import type { Editor } from "@tiptap/core";
import { useEditorState } from "@tiptap/react";
import { useEffect, useState, type RefObject } from "react";

import type { Words } from "../words";

export function CanvasOutline({ t, editor, box }: { t: Words; editor: Editor; box: RefObject<HTMLDivElement | null> }) {
  const heads = useEditorState({
    editor,
    selector: ({ editor: now }) => {
      const found: { id: string; level: number; words: string }[] = [];
      now.state.doc.descendants((node) => {
        if (node.type.name === "heading" && node.attrs.id && node.textContent.trim()) found.push({ id: String(node.attrs.id), level: Number(node.attrs.level), words: node.textContent });
        return !node.isTextblock;
      });
      return found;
    },
  });
  const [at, setAt] = useState("");
  const placeOf = (id: string) => box.current?.querySelector(`[data-id="${CSS.escape(id)}"]`);
  const ids = heads.map((one) => one.id).join(",");
  // The last one whose words have come to the page's upper part; the page's end is the last one's.
  useEffect(() => {
    const page = box.current;
    if (!page || !ids) return;
    const look = () => {
      const line = page.getBoundingClientRect().top + 80;
      const all = ids.split(",");
      const come = all.filter((id) => (placeOf(id)?.getBoundingClientRect().top ?? Infinity) <= line);
      const ended = page.scrollTop > 0 && page.scrollTop + page.clientHeight >= page.scrollHeight - 1;
      setAt((ended ? all : come).at(-1) ?? all[0]!);
    };
    look();
    page.addEventListener("scroll", look, { passive: true });
    return () => page.removeEventListener("scroll", look);
  }, [ids, box]);
  if (heads.length === 0) return null;
  return (
    <nav className="m-canvas-outline" aria-label={t("canvasOutline")}>
      <div aria-hidden="true">{heads.map((one) => <i key={one.id} data-level={one.level} data-now={one.id === at || undefined} />)}</div>
      <div className="m-menu">
        {heads.map((one) => (
          <button key={one.id} type="button" data-level={one.level} aria-current={one.id === at ? "location" : undefined}
            onMouseDown={(event) => event.preventDefault()} onClick={() => (placeOf(one.id)?.scrollIntoView({ block: "start" }), setAt(one.id))}>
            <span>{one.words}</span>
          </button>
        ))}
      </div>
    </nav>
  );
}
