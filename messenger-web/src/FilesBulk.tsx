// The Files tab's "파일 일괄 관리" (its list's ⚙): every file under 최근 본
// 항목, Starred and the reader's sections gets a box, a press ticks it, and a
// bar at the list's foot says how many are ticked — "선택 지우기" unticks them,
// its ✕ ends it — over "+ 새 섹션 생성" while none is, and "다음으로 이동..."
// (Starred, a section, a new one) and "모든 섹션에서 제거" once some are. Taken
// out of every section, a file stays among those opened last.
import { useState } from "react";

import "./bulk.css";

import { holds, linksIn, useFileSections } from "./FileSections";
import { MoveLines } from "./HeaderMenus";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { setStarred, useStarredLinks } from "./keptLinks";
import { useMyPref } from "./myPrefs";
import { Menu } from "./Under";
import type { Words } from "./words";

/** A file's box, before its line while files are managed together. */
export function FileTick(props: { t: Words; on: boolean; name: string; onChange: () => void }) {
  return (
    <button type="button" role="checkbox" className="m-row-tick m-file-tick" aria-checked={props.on} aria-label={props.name} onClick={props.onChange}>
      {props.on && <I.Check size={12} />}
    </button>
  );
}

export function FilesBulkBar(props: { t: Words; chosen: string[]; onClear: () => void; onDone: () => void }) {
  const { t, chosen } = props;
  const [moving, setMoving] = useState(false);
  const own = useFileSections();
  const starredLinks = useStarredLinks(), starred = [...useMyPref("starred_files").split(","), ...starredLinks.map(({ link }) => link)];
  // Those ticked: a link's with its name, as it is kept where it was ticked.
  const links = [...starredLinks, ...own.sections.flatMap(linksIn)];
  const things = chosen.map((id) => links.find(({ link }) => link === id) ?? id);
  // Starred and a section of the reader's, as a file's own menu moves it.
  const star = async (on: boolean) => {
    props.onClear();
    for (const thing of things) await setStarred(thing, on);
  };
  const move = (section: string | null) => {
    props.onClear();
    own.place(things, section);
  };
  // It ends the bulk management.
  const removeAll = async () => {
    props.onDone();
    own.place(things, null);
    for (const thing of things.filter((_, at) => starred.includes(chosen[at]!))) await setStarred(thing, false);
  };
  const here = (id: string) => things.length > 0 && own.sections.some((section) => section.id === id && things.every((thing) => holds(section, thing)));
  return (
    <div className="m-bulk-bar m-files-bulk" role="region" aria-label={t("filesBulkManage")}>
      <p>
        <span>
          {t("filesBulkChosen", { count: chosen.length })}
          {chosen.length > 0 && (
            <>
              {" | "}
              <button type="button" className="m-link-button" onClick={props.onClear}>{t("bulkClear")}</button>
            </>
          )}
        </span>
        <button type="button" className="m-icon-button" aria-label={t("bulkDone")} title={t("bulkDone")} onClick={props.onDone}><I.Close size={16} /></button>
      </p>
      {chosen.length === 0 ? (
        <button type="button" className="m-outline" onClick={() => broadcast({ type: "new_file_section" })}><I.Plus size={16} /> {t("filesBulkNewSection")}</button>
      ) : (
        <>
          <span className="m-menu-holder">
            <button type="button" className="m-outline" aria-expanded={moving} onClick={() => setMoving(!moving)}><I.ArrowRight size={16} /> {t("moveTo")}</button>
            {moving && (
              <Menu className="m-move-menu m-bulk-move" onClose={() => setMoving(false)}>{() => <>
                <MoveLines
                  t={t}
                  starred={chosen.every((id) => starred.includes(id))}
                  starredWord={t("filesStarred")}
                  newWord={t("fileSectionNew")}
                  onStar={(on) => void star(on)}
                  onDone={() => setMoving(false)}
                  move={{
                    places: own.sections.map((one) => ({ id: one.id, name: one.name, emoji: one.emoji, here: here(one.id) })),
                    onMove: move,
                    onNewSection: () => (broadcast({ type: "new_file_section", things }), props.onClear()),
                  }}
                />
              </>}</Menu>
            )}
          </span>
          <button type="button" className="m-outline" onClick={() => void removeAll()}><I.Trash size={16} /> {t("filesBulkRemoveAll")}</button>
        </>
      )}
    </div>
  );
}
