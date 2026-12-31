// What a folded section hides — the reader's own, the channels', the starred, the
// direct messages' or the apps' —: its head's "더 많은 대화" (a list under a
// glass, on a hover) opens them as a menu beside it, "읽은 대화"; a right-click on
// the head lists them under its own lines. A press opens the conversation.
import { useState, type ReactNode } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";

import * as I from "./icons";
import { Below } from "./Under";
import type { Words } from "./words";

/** A conversation a folded section hides: its mark, its name — with what tells a person from another of it —, opening it. */
export type HiddenRow = { key: string; name: string; apart?: string; mark: ReactNode; go: () => void };

/** The hidden conversations as a menu's lines, under "읽은 대화". */
export function HiddenLines({ t, rows, close }: { t: Words; rows: HiddenRow[]; close: () => void }) {
  if (rows.length === 0) return null;
  return (
    <div className="m-hidden-lines" role="group" aria-label={t("sectionReadConversations")}>
      <div className="m-menu-group">{t("sectionReadConversations")}</div>
      {rows.map((row) => (
        <button key={row.key} type="button" role="menuitem" className="m-hidden-row" onClick={() => (close(), row.go())}>
          <span className="m-hidden-mark">{row.mark}</span>
          <span className="m-hidden-name">{row.name}{row.apart && <small className="m-namesake" dir="auto"> {row.apart}</small>}</span>
        </button>
      ))}
    </div>
  );
}

/** "더 많은 대화" on a folded section's head, and what it opens: its menu 8
 * right of the button, 4 under its top, or as low as the window takes it.
 * Nothing hidden, it says its name alone. */
export function MoreConversations({ t, rows }: { t: Words; rows: HiddenRow[] }) {
  const [open, setOpen] = useState<{ top: number; start: number } | null>(null);
  return (
    <>
      <button
        type="button"
        className="m-icon-button"
        tabIndex={-1}
        aria-label={t("sectionMoreConversations")}
        title={t("sectionMoreConversations")}
        aria-expanded={Boolean(open)}
        onClick={(event) => {
          const at = event.currentTarget.getBoundingClientRect();
          if (rows.length > 0) setOpen(open ? null : { top: at.top + 4, start: sidesOf(at).end + 8 });
        }}
      >
        <I.ListSearch size={16} />
      </button>
      {open && (
        <Below at={open} label={t("sectionMoreConversations")} className="m-hidden-menu" onClose={() => setOpen(null)}>
          <HiddenLines t={t} rows={rows} close={() => setOpen(null)} />
        </Below>
      )}
    </>
  );
}
