// The mark of what a link's card is of: a page's own emoji or picture, else a
// page or a table; a drive's file by its kind, and a folder, as the drive's
// own lists mark them (shared-web driveKinds).
import { DRIVE_FOLDER_SHAPE, DRIVE_KIND_LETTERS, driveKindOf } from "@leafen/shared-web/driveKinds";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import type { SyntheticEvent } from "react";

import * as I from "./icons";
import type { ServiceCard } from "./serviceCards";
import "./serviceCards.css";

/** A picture that doesn't come leaves its place empty. */
export const hideBroken = (event: SyntheticEvent<HTMLImageElement>) => {
  event.currentTarget.style.display = "none";
};

export function ServiceMark({ card }: { card: ServiceCard }) {
  if (card.icon) {
    const at = card.icon.startsWith("/") ? serverPath(card.icon) : /^https?:/.test(card.icon) ? card.icon : "";
    return <span className="m-service-mark" aria-hidden="true">{at ? <img src={at} alt="" onError={hideBroken} /> : card.icon}</span>;
  }
  if (card.kind === "page" || card.kind === "database") {
    return <span className="m-service-mark" aria-hidden="true">{card.kind === "page" ? <I.File size={24} /> : <I.ListTable size={24} />}</span>;
  }
  const kind = card.kind === "file" ? driveKindOf(card.mimetype ?? "") : "folder";
  const letters = DRIVE_KIND_LETTERS[kind];
  return (
    <span className="m-service-mark" data-kind={kind} data-letters={letters ? (letters.length > 1 ? "many" : "one") : undefined} aria-hidden="true">
      {letters || (kind === "folder" ? <svg width={36} height={36} viewBox="0 0 24 24" fill="currentColor"><path d={DRIVE_FOLDER_SHAPE} /></svg> : <I.File size={32} />)}
    </span>
  );
}
