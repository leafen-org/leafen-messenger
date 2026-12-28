// A window to pick a file the reader may open, there already — for what is
// being written (FileAttach.tsx), or to stand at a conversation's top
// (useTabAdding.tsx): all of them, by kind beside them with how many there
// are, those shared with them or their own, the last opened or changed first,
// found by name or words (FileFind.tsx). A press picks one, a second press or
// the foot's last button is what it was picked for; what makes a new one
// stands at the foot's start.
import { useEffect, useState, type ReactNode } from "react";

import { callMethod } from "./api";
import { Over } from "./Confirm";
import { EmojiWords } from "./EmojiFace";
import { FileFace } from "./FileFace";
import { FileFind } from "./FileFind";
import { GIVEN_KINDS } from "./fileKinds";
import { seenWords } from "./fileSeen";
import * as I from "./icons";
import { ReadEnd } from "./ReadEnd";
import { readFiles, type Filed } from "./readFiles";
import { Under } from "./Under";
import { useRead } from "./useRead";
import type { Word, Words } from "./words";
import "./fileAttach.css";

const KINDS: [string, Word][] = [["canvas", "canvases"], ["list", "lists"], ["pdfs", "kindPdfs"], ["documents", "kindDocuments"], ["spreadsheets", "kindSpreadsheets"],
  ["presentations", "kindPresentations"], ["images", "kindImages"]];
// Those given to people and conversations, not shared in messages.
const GIVEN = KINDS.filter(([kind]) => kind === "canvas" || kind === "list");
const WHOSE = [["all", "all"], ["shared", "sharedWithMe"], ["mine", "createdByMe"]] as const;
const ORDERS = [["viewed", "orderViewed"], ["updated", "orderUpdated"]] as const;

// How many of each kind there are, asked once the files themselves are drawn.
function useCounts(kinds: typeof KINDS, find: string, ready: boolean) {
  const [counts, setCounts] = useState<Record<string, string>>({});
  useEffect(() => {
    if (!ready) return;
    let here = true;
    for (const [kind] of kinds) void callMethod("files.list", { types: kind, query: find, count: "1" }).then((answer) => {
      if (here && answer.ok) setCounts((now) => ({ ...now, [kind]: `${answer.paging.total}${answer.paging.total_more ? "+" : ""}` }));
    });
    return () => void (here = false);
  }, [kinds, find, ready]);
  return counts;
}

/** title names it and yes its last button; given offers canvases and lists alone; onChoose hears of the one picked so far, null for none. */
export function FileBrowse(props: {
  t: Words; language: string; names: Record<string, string>; me: string; title: string; yes: string; given?: boolean; foot?: ReactNode;
  onChoose?: (file: Filed | null) => void; onClose: () => void; onPick: (file: Filed) => void;
}) {
  const { t, language, me } = props;
  const [find, setFind] = useState("");
  const [kind, setKind] = useState("");
  const [whose, setWhose] = useState<(typeof WHOSE)[number][0]>("all");
  const [order, setOrder] = useState<(typeof ORDERS)[number][0]>("viewed");
  const [picked, setPicked] = useState<Filed | null>(null);
  const [ordering, setOrdering] = useState(false);
  const kinds = props.given ? GIVEN : KINDS;
  const choose = (file: Filed | null) => (setPicked(file), props.onChoose?.(file));
  const types = props.given ? GIVEN.map(([one]) => one).join(",") : "";
  const args = { types: kind || types, query: find, sort: order, ...(whose === "mine" ? { user: me } : {}) };
  const read = useRead<Filed>(JSON.stringify(args), (cursor) => readFiles(args, cursor));
  const counts = useCounts(kinds, find, read.known);
  const shown = read.items.filter((one) => whose !== "shared" || one.user !== me);
  const place = (one: string, word: Word, count?: string) => (
    <button key={one} type="button" role="tab" aria-selected={kind === one} onClick={() => (setKind(one), choose(null))}><span>{t(word)}</span>{count !== undefined && <small>{count}</small>}</button>
  );
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-file-attach" role="dialog" aria-label={props.title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{props.title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <FileFind t={t} among={props.given ? { types } : undefined} onFind={(words) => (setFind(words), choose(null))} onPick={props.onPick} />
        <div className="m-file-attach-body">
          <div className="m-file-attach-kinds" role="tablist" aria-orientation="vertical" aria-label={t("filesFilterBy")}>
            {place("", "allFiles")}
            {kinds.map(([one, word]) => place(one, word, counts[one] ?? ""))}
          </div>
          <div className="m-file-attach-files">
            <div className="m-file-attach-bar">
              {WHOSE.map(([one, word]) => <button key={one} type="button" className="m-activity-chip" aria-pressed={whose === one} onClick={() => (setWhose(one), choose(null))}>{t(word)}</button>)}
              <span className="m-menu-holder">
                <button type="button" className="m-activity-chip" aria-expanded={ordering} onClick={() => setOrdering(!ordering)}>{t(ORDERS.find(([one]) => one === order)![1])} <I.Caret size={10} /></button>
                {ordering && (
                  <Under label={t("orderBy")} onClose={() => setOrdering(false)}>
                    {ORDERS.map(([one, word]) => (
                      <button key={one} type="button" role="menuitemradio" aria-checked={order === one} onClick={() => (setOrdering(false), setOrder(one))}>
                        <span className="m-menu-check">{order === one && <I.Check size={14} />}</span><span>{t(word)}</span>
                      </button>
                    ))}
                  </Under>
                )}
              </span>
            </div>
            <div className="m-file-attach-list" role="listbox" aria-label={props.title}>
              {shown.map((one) => {
                const given = GIVEN_KINDS[one.mimetype];
                return (
                  <button key={one.id} type="button" role="option" aria-selected={picked?.id === one.id} className="m-files-line" onClick={() => choose(one)} onDoubleClick={() => props.onPick(one)}>
                    <FileFace file={one} />
                    <span className="m-attached-words">
                      <span className="m-files-title">
                        <strong><EmojiWords text={one.title || t(given === "list" ? "untitledList" : "untitled")} /></strong>
                        {one.template && <span className="m-template-badge">{t("templateBadge")}</span>}
                      </span>
                      <small>{[props.names[one.user], seenWords(t, language, one)].filter(Boolean).join(" · ")}</small>
                    </span>
                  </button>
                );
              })}
              <ReadEnd t={t} read={read} words={t("filesFailed")} />
              {read.known && !read.left && !read.why && shown.length === 0 && <p className="m-empty">{t("noFilesShown")}</p>}
            </div>
          </div>
        </div>
        <div className="m-modal-buttons">
          {props.foot}
          <button type="button" className="m-outline" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={!picked} onClick={() => picked && props.onPick(picked)}>{props.yes}</button>
        </div>
      </div>
    </Over>
  );
}
