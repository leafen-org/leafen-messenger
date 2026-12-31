// "+" over the Files tab's files, canvases or lists: a new one, one from a
// template — ours or one someone here made, in the gallery
// (TemplateGallery.tsx) —, a template of one's own to write, and, for a list,
// one read from a CSV file. Over all the files it makes either kind.
import { useRef, useState } from "react";
import { readText } from "@leafen/shared-web/readText";
import { holdTyping } from "@leafen/shared-web/typedOnTheWay";

import { acted, sayWhy } from "./act";
import type { SlackAnswer } from "./api";
import { canvasFromTemplate } from "./canvas/builtInTemplates";
import { useFrontline } from "./guest";
import * as I from "./icons";
import { emptyList } from "./list/templates";
import { broadcast } from "./liveBus";
import { CanvasTemplates, ListTemplates } from "./TemplateGallery";
import { Under } from "./Under";
import { asName, type Word, type Words } from "./words";
import { madeHere } from "./workspaceRules";

const open = (id: unknown) => broadcast({ type: "open_list", file: String(id) });

/** A list made and opened: an empty one with nothing else said, whose name is typed from the press on. */
export async function makeList(t: Words, args?: Record<string, string>, blank = !args) {
  const drop = blank ? holdTyping(t("listName")) : undefined;
  const answer = await acted("slackLists.create", { ...madeHere(), ...(args ?? emptyList(t)) });
  if (answer.ok) open(answer.list_id);
  else drop?.();
}

/** An empty canvas made and opened, written from the press on; or one made from what is there (make). */
export async function makeCanvas(t: Words, make?: () => Promise<SlackAnswer>, blank = !make) {
  const drop = blank ? holdTyping(t("canvas")) : undefined;
  const answer = await (make ?? (() => acted("canvases.create")))();
  if (answer.ok) broadcast({ type: "open_canvas", file: String(answer.canvas_id) });
  else drop?.();
}

// A template of the reader's own, empty and theirs alone until it is shared or published, opened to be written.
async function makeTemplate(t: Words, kind: "canvas" | "list") {
  if (kind === "canvas") return makeCanvas(t, () => acted("canvases.create", { template: "true" }), true);
  return makeList(t, { name: asName(t("untitledList")), template: "true" }, true);
}

export function NewThing(props: { t: Words; names: Record<string, string>; kind: "all" | "canvas" | "list" }) {
  const { t, kind } = props;
  const [menu, setMenu] = useState(false);
  const [what, setWhat] = useState<"" | "list" | "canvas">("");
  const file = useRef<HTMLInputElement>(null);
  const frontline = useFrontline();
  const line = (word: Word, run: () => void) => <button type="button" role="menuitem" onClick={() => (setMenu(false), run())}><span>{t(word)}</span></button>;
  const read = async (from: File | undefined) => {
    if (!from) return;
    // Its bytes tell how its letters are saved: a Korean spreadsheet's CSV is in CP949.
    const csv = readText(new Uint8Array(await from.arrayBuffer()));
    if (!csv) return sayWhy("text_encoding_unknown");
    const answer = await acted("slackLists.import", { ...madeHere(), name: from.name.replace(/\.csv$/i, "") || asName(t("untitledList")), csv: csv.text });
    if (answer.ok) open(answer.list_id);
  };
  // A frontline member makes no canvas or list (guest.ts).
  if (frontline) return null;
  return (
    <span className="m-menu-holder">
      <button type="button" className="m-green" aria-haspopup="menu" aria-expanded={menu} onClick={() => setMenu(!menu)}><I.Plus size={14} /> {t("newThing")}</button>
      {menu && (
        <Under label={t("newThing")} className="m-new-thing" role="menu" onClose={() => setMenu(false)}>{() => <>
          {kind !== "list" && line("newCanvas", () => void makeCanvas(t))}
          {kind !== "canvas" && line("newList", () => void makeList(t))}
          {kind !== "all" && line("startFromTemplate", () => setWhat(kind))}
          <div className="m-menu-line" role="separator" />
          {kind === "all" ? (
            <>
              <div className="m-menu-group">{t("templatesWord")}</div>
              {line("canvasTemplates", () => setWhat("canvas"))}
              {line("listTemplates", () => setWhat("list"))}
              <div className="m-menu-line" role="separator" />
              {line("importCsvToList", () => file.current?.click())}
            </>
          ) : (
            <>
              {line("newTemplate", () => void makeTemplate(t, kind))}
              {kind === "list" && line("importCsv", () => file.current?.click())}
            </>
          )}
        </>}</Under>
      )}
      <input ref={file} type="file" accept=".csv,text/csv" hidden onChange={(event) => (void read(event.target.files?.[0]), (event.target.value = ""))} />
      {what === "list" && <ListTemplates t={t} names={props.names} onClose={() => setWhat("")} onPick={(args) => (setWhat(""), void makeList(t, args))} />}
      {what === "canvas" && <CanvasTemplates t={t} names={props.names} onClose={() => setWhat("")} onPick={(id) => (setWhat(""), void makeCanvas(t, () => canvasFromTemplate(t, id)))} />}
    </span>
  );
}
