// A file there is already picked for what is being written (+ › 파일,
// FileBrowse.tsx): at its foot a new canvas or list, which opens among the
// Files, and a file of this computer.
import { useState } from "react";
import { holdTyping } from "@leafen/shared-web/typedOnTheWay";

import { acted } from "./act";
import { FileBrowse } from "./FileBrowse";
import * as I from "./icons";
import { emptyList } from "./list/templates";
import { broadcast } from "./liveBus";
import { narrow } from "./phone";
import type { Filed } from "./readFiles";
import { Under } from "./Under";
import type { Words } from "./words";
import { madeHere } from "./workspaceRules";

export function FileAttach(props: { t: Words; language: string; names: Record<string, string>; me: string; onClose: () => void; onPick: (file: Filed) => void; onUpload: () => void }) {
  const { t } = props;
  const [making, setMaking] = useState(false);
  const make = async (given: "canvas" | "list") => {
    setMaking(false);
    const drop = holdTyping(t(given === "canvas" ? "canvas" : "listName"));
    const answer = given === "canvas" ? await acted("canvases.create", {}) : await acted("slackLists.create", { ...madeHere(), ...emptyList(t) });
    if (!answer.ok) return drop();
    props.onClose();
    broadcast("canvas_id" in answer ? { type: "open_canvas", file: answer.canvas_id, among: "files" } : { type: "open_list", file: answer.list_id, among: "files" });
  };
  const foot = (
    <>
      <span className="m-menu-holder">
        <button type="button" className="m-outline" aria-expanded={making} onClick={() => setMaking(!making)}><I.Plus size={16} /> {t("makeNew")}</button>
        {making && (
          <Under label={t("makeNew")} role="menu" onClose={() => setMaking(false)}>
            <button type="button" role="menuitem" onClick={() => void make("canvas")}><I.Canvas size={16} /><span>{t("canvas")}</span></button>
            <button type="button" role="menuitem" onClick={() => void make("list")}><I.ListTable size={16} /><span>{t("listWord")}</span></button>
          </Under>
        )}
      </span>
      <button type="button" className="m-outline" onClick={() => (props.onClose(), props.onUpload())}><I.CloudUpload size={16} /> {t(narrow() ? "uploadFromPhone" : "uploadFromComputer")}</button>
    </>
  );
  return (
    <FileBrowse t={t} language={props.language} names={props.names} me={props.me} title={t("attachFile")} yes={t("insertWord")} foot={foot}
      onClose={props.onClose} onPick={(file) => (props.onClose(), props.onPick(file))} />
  );
}
