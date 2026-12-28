// More files put in a box than a message takes: said over its Send for a
// moment, and gone by itself, the first of them in the box.
import { useEffect, useState, type RefObject } from "react";

import * as I from "./icons";
import { TipBubble } from "./tip";
import { MOST_FILES } from "./useAttachments";
import type { Words } from "./words";

const SAID_FOR = 5_000;

export function MostFiles({ t, box, onGone }: { t: Words; box: RefObject<HTMLDivElement | null>; onGone: () => void }) {
  const [at, setAt] = useState<Element | null>(null);
  useEffect(() => {
    const all = box.current?.closest(".m-composer") ?? null;
    setAt(all?.querySelector(".m-send, .m-edit-buttons > .m-green") ?? all);
    const timer = window.setTimeout(onGone, SAID_FOR);
    return () => window.clearTimeout(timer);
  }, []);
  return at && (
    <TipBubble at={at} className="m-most-files">
      <span role="alert"><I.Warning size={14} /> {t("mostFiles", { count: MOST_FILES })}</span>
    </TipBubble>
  );
}
