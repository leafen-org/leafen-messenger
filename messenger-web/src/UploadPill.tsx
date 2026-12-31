// How far the files put in a box are up: a pill over the conversation the box
// writes in, right under its head, a thread's over the channel beside it — the name of the one going up and how much
// of it is up, filled as far; then that the server works on it, and that it is
// done, before it goes. One up in a moment shows none. A box with no
// conversation over it (a window's) has the same in it.
import { useEffect, useLayoutEffect, useRef, useState, type RefObject } from "react";
import { createPortal } from "react-dom";

import { conversationCovered } from "./paneRoom";
import { useGoingUp } from "./uploadsGoing";
import type { Words } from "./words";
import "./uploads.css";

const SHOWS_AFTER = 400;
const DONE_FOR = 2_000;

// The messages it stands over: the conversation's, a thread's own where none can be seen beside it.
const listOf = (box: Element | null) => {
  const thread = box?.closest(".m-thread");
  if (!thread) return box?.closest(".m-composer")?.parentElement?.querySelector(":scope > .m-list > .m-messages") ?? null;
  const beside = conversationCovered() ? null : thread.closest(".m-panel")?.querySelector(":scope > .m-view > .m-list > .m-messages");
  return beside ?? thread.querySelector(":scope > .m-thread-body");
};

export function UploadPill({ t, place, box }: { t: Words; place: string; box: RefObject<HTMLDivElement | null> }) {
  const { files: [first], up } = useGoingUp(place);
  const goes = first !== undefined;
  const [shown, setShown] = useState(false);
  const was = useRef(shown);
  was.current = shown;
  useEffect(() => {
    if (!goes && !was.current) return;
    const timer = window.setTimeout(() => setShown(goes), goes ? SHOWS_AFTER : up ? DONE_FOR : 0);
    return () => window.clearTimeout(timer);
  }, [goes]);
  const [over, setOver] = useState<Element | null>(null);
  useLayoutEffect(() => {
    if (shown) setOver(listOf(box.current));
  }, [shown]);
  if (!shown || (!goes && !up)) return null;
  const part = first && first.size > 0 ? Math.min(100, Math.floor((first.sent / first.size) * 100)) : 0;
  const works = first !== undefined && first.size > 0 && first.sent >= first.size;
  const words = !first ? t("uploadsDone") : works ? t("processingUpload") : t("uploadingNamed", { name: first.name });
  const pill = (
    <div className="m-upload-pill" data-works={works || undefined} style={over instanceof HTMLElement ? { insetBlockStart: over.offsetTop + 6 } : undefined}
      {...(first ? { role: "progressbar", "aria-label": words, "aria-valuenow": part, "aria-valuemin": 0, "aria-valuemax": 100 } : { role: "status" })}>
      {first && !works && <span className="m-upload-part" style={{ inlineSize: `${part}%` }} />}
      <span className="m-upload-words">{words}</span>
      {first && !works && <span className="m-upload-count">{part}%</span>}
    </div>
  );
  return over?.parentElement ? createPortal(pill, over.parentElement) : <div className="m-upload-here">{pill}</div>;
}
