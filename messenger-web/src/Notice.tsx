// What was just done, said for a while at the window's corner, whoever says it:
// a message kept, a to-do made, a conversation moved, deleted or muted from the
// sidebar. One at a time and one box for all: its mark, its words — running on
// into what can be done about it, a link kept whole on a line —, and a ✕ shown
// as it is pointed at, at once on one that stays till it is closed.
import { useRef } from "react";

import { ownPlaceLink } from "@leafen/shared-web/ownPlaces";
import { broadcast } from "./liveBus";
import * as I from "./icons";
import { useBackToTree } from "./SidebarTree";
import type { Shown } from "./useRail";
import type { Words } from "./words";

export function Notice({ t, shown, onView, onClose }: { t: Words; shown: Shown; onView?: () => void; onClose: () => void }) {
  const { text, title, bold, done, failed, erased, undo, again, gone, saved, stays, of } = shown;
  const own = useRef<HTMLDivElement>(null);
  useBackToTree(own, of === "sidebar");
  // Each closes the notice.
  const link = (words: string, act: () => void) => <button type="button" onClick={() => (onClose(), act())}>{words}</button>;
  // One that can be undone, or of the sidebar's, says its words and the way back alone.
  const mark = undo || of ? null
    : saved ? <I.Bookmark size={18} />
    : failed ? <I.Info size={16} />
    : gone ? <I.Trash size={18} />
    : erased ? <I.Eraser size={16} />
    : onView && !done ? <I.Clock size={16} />
    : <I.Check size={16} />;
  return (
    <div ref={own} className={gone ? "m-toast m-toast-gone" : "m-toast"} role={failed ? "alert" : "status"}>
      {mark}
      <span className={bold ? "m-bold" : undefined}>
        {title && <strong>{title}</strong>}
        {text}
        {undo && <> {link(t("undo"), undo)}</>}
        {again && <> {link(t("tryAgain"), again)}</>}
        {typeof stays === "object" && <> <a {...ownPlaceLink(stays.address)}>{stays.words}</a></>}
        {saved && <> · {link(t("viewSaved"), () => broadcast({ type: "open_saved" }))}</>}
        {onView && <> · {link(t("viewTodos"), onView)}</>}
      </span>
      <button type="button" className={stays ? "m-icon-button m-notice-stays" : "m-icon-button"} aria-label={t("close")} onClick={onClose}>
        <I.Close size={20} />
      </button>
    </div>
  );
}
