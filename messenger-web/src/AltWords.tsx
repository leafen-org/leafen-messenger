// What a picture shows, in words, at its corner: "ALT" where it has them —
// pressed, they are read in a small window over it, its uploader changing them
// from there — and "+ ALT" to its uploader where it has none yet.
import { useState } from "react";

import * as I from "./icons";
import type { ShownFile } from "./MessageFiles";
import { linkTarget } from "./mrkdwn";
import { InPlace } from "./Under";
import type { Words } from "./words";
import { useRules, type Where } from "./workspaceRules";

/** The workspace's own words on describing pictures, where its administrators
 * gave their address: the one a picture is put up in (where), else the one before the reader. */
export function AltPolicy({ t, where }: { t: Words; where?: Where }) {
  const link = linkTarget(useRules(where).altPolicy);
  return link ? <a className="m-link-button" href={link} target="_blank" rel="noreferrer noopener">{t("altPolicyLink")}</a> : null;
}

export function AltWords({ t, file, mine, onEdit }: { t: Words; file: ShownFile; mine: boolean; onEdit: () => void }) {
  const [open, setOpen] = useState(false);
  if (!file.alt && !mine) return null;
  return (
    <span className="m-file-alt-spot">
      <button type="button" className="m-file-alt" aria-label={t(file.alt ? "altShow" : "altEdit")} title={t(file.alt ? "altShow" : "altEdit")} aria-expanded={file.alt ? open : undefined}
        onClick={() => (file.alt ? setOpen(!open) : onEdit())}>
        {!file.alt && <I.Plus size={13} />}{t("altButton")}
      </button>
      {open && (
        <InPlace onClose={() => setOpen(false)}>{() => <div className="m-file-alt-words" role="dialog" aria-label={t("fileDescription")}>
          <div>
            <strong>{t("fileDescription")}</strong>
            {mine && <button type="button" className="m-icon-button" aria-label={t("altEdit")} title={t("altEdit")} onClick={() => (setOpen(false), onEdit())}><I.Edit size={18} /></button>}
            <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => setOpen(false)}><I.Close size={18} /></button>
          </div>
          <p>{file.alt}</p>
        </div>}</InPlace>
      )}
    </span>
  );
}
