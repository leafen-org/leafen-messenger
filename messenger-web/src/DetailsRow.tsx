// The lines of a details window's cards — a channel's, a group's, a direct
// message's — and the ID under them. A line something is done with is pressed
// anywhere on it: its button lies over the whole of it, under the links, names
// and buttons its own words hold.
import type { ReactNode } from "react";

import type { Copied } from "./copy";
import * as I from "./icons";
import type { Words } from "./words";

/** A line that says something and is edited from there, by whoever may (onEdit); label: its button's name. */
export function EditRow({ t, label, onEdit, children }: { t: Words; label: string; onEdit?: false | (() => void); children: ReactNode }) {
  return (
    <div className={`m-card-row${onEdit ? " m-card-press" : ""}`}>
      <div>{children}</div>
      {onEdit && <button type="button" className="m-link-button" aria-label={label} onClick={onEdit}>{t("edit")}</button>}
    </div>
  );
}

/** A line that goes somewhere, a button itself. */
export function GoRow({ onGo, children }: { onGo: () => void; children: ReactNode }) {
  return <button type="button" className="m-card-row m-card-press" onClick={onGo}><span>{children}</span></button>;
}

/** The conversation's ID, to copy: said for a moment when it copied. */
export function DetailsId({ t, id, copied }: { t: Words; id: string; copied: Copied }) {
  const said = t(copied.said === "id" ? "copied" : "copyChannelId");
  return (
    <p className="m-details-id">
      {t("channelId", { id })}
      <button type="button" className="m-icon-button" aria-label={said} title={said} onClick={() => void copied.copy("id", id)}>
        {copied.said === "id" ? <I.Check size={14} /> : <I.Files size={14} />}
      </button>
    </p>
  );
}
