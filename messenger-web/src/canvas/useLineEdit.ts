// Who last edited a line of a canvas, and when, asked as its ⠿ is come to: the menu under it says it. Nothing where
// nobody knows.
import { useEffect, useState } from "react";

import { callMethod } from "../api";
import type { CanvasSectionEdit } from "../canvasesWire.generated";

export function useLineEdit(file: string, section: string, wanted: boolean): CanvasSectionEdit | null {
  const [edit, setEdit] = useState<CanvasSectionEdit | null>(null);
  useEffect(() => {
    if (!wanted || !section) return;
    let alive = true;
    void callMethod("canvases.info", { canvas_id: file, section }).then((answer) => {
      if (alive && answer.ok) setEdit(answer.canvas.section ?? null);
    });
    return () => void (alive = false);
  }, [file, section, wanted]);
  return edit?.id === section ? edit : null;
}
