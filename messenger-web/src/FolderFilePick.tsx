// "파일 첨부": a file put in a folder at a conversation's top, found by its
// name — one shared in the conversation, or a canvas or a list the reader
// may open. One of those its people can't see yet is shared with them by
// standing there, asked first with what they may do with it, as one put on
// the tabs is (useTabAdding.tsx); and where another organization's people are
// that is asked too. One pressed goes in.
import { useState } from "react";

import { act } from "./act";
import { mayShare } from "./askShare";
import { Over } from "./Confirm";
import { EmojiWords } from "./EmojiFace";
import { GIVEN_KINDS } from "./fileKinds";
import { FolderFileMark } from "./FolderFileLine";
import { unseenIn, type Put } from "./givenAtTop";
import { GivenTopAsk } from "./GivenTopAsk";
import * as I from "./icons";
import { useSignedInID } from "./kept";
import { ReadEnd } from "./ReadEnd";
import { readFiles, useSoon, type Filed } from "./readFiles";
import type { ShareLevel } from "./ShareWithAsk";
import { useFolders } from "./useFolders";
import { useRead } from "./useRead";
import type { Words } from "./words";

/** ruled: a channel, which where names; else a direct message, by its people. */
export function FolderFilePick(o: { t: Words; names: Record<string, string>; channel: string; ruled: boolean; where: string; folder: string; onClose: () => void }) {
  const { t } = o;
  const me = useSignedInID();
  const [sharing, setSharing] = useState<(Put & { file: Filed }) | null>(null);
  const [find, setFind] = useState("");
  const [going, setGoing] = useState(false);
  const asked = useSoon(find.trim());
  // What the folder holds already isn't offered.
  const there = useFolders(o.channel).items.find((one) => one.id === o.folder)?.bookmarks.flatMap((one) => one.file?.id ?? []) ?? [];
  const here = useRead<Filed>(`folder here ${o.channel}|${asked}`, (cursor) => readFiles({ channel: o.channel, query: asked }, cursor));
  const given = useRead<Filed>(`folder given|${asked}`, (cursor) => readFiles({ types: "canvas,list", query: asked }, cursor));
  const shown = [...new Map([...here.items, ...given.items].map((file) => [file.id, file])).values()]
    .filter((file) => !there.includes(file.id)).sort((a, b) => b.created - a.created);
  // level: what the conversation's people may do with one shared with them so.
  const add = async (file: Filed, level?: ShareLevel) => {
    if (going) return;
    setGoing(true);
    const kind = GIVEN_KINDS[file.mimetype];
    if (kind && !level && (await unseenIn({ kind, id: file.id }, o.channel, o.ruled ? "" : me))) return (setGoing(false), setSharing({ kind, id: file.id, file }));
    if (kind && !(await mayShare("canvas", { channels: [o.channel] }))) return setGoing(false);
    const went = await act("bookmarks.add", { channel_id: o.channel, type: "file", title: file.title || file.name, entity_id: file.id, parent_id: o.folder, ...(level ? { access_level: level } : {}) });
    setGoing(false);
    if (went) o.onClose();
  };
  const read = (one: typeof here) => one.known && !one.left && !one.why;
  return (
    <Over onClose={o.onClose}>
      <div className="m-modal m-canvas-pick" role="dialog" aria-label={t("folderFileAdd")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("folderFileAdd")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={o.onClose}><I.Close size={18} /></button>
        </div>
        <label className="m-dms-find m-files-find">
          <I.Search size={14} />
          <input autoFocus value={find} placeholder={t("searchFiles")} onChange={(event) => setFind(event.target.value)} />
        </label>
        <div className="m-canvas-pick-list" role="listbox" aria-label={t("folderFileAdd")}>
          {shown.map((file) => (
            <button key={file.id} type="button" role="option" aria-selected="false" className="m-files-line" disabled={going} onClick={() => void add(file)}>
              <FolderFileMark file={file} />
              <span className="m-attached-words">
                <strong><EmojiWords text={file.title || file.name || t("untitled")} /></strong>
                <small>{o.names[file.user] ?? ""}</small>
              </span>
            </button>
          ))}
          <ReadEnd t={t} read={here} words={t("filesFailed")} />
          <ReadEnd t={t} read={given} words={t("filesFailed")} />
          {read(here) && read(given) && shown.length === 0 && <p className="m-empty">{t("noFilesShown")}</p>}
        </div>
      </div>
      {sharing && <GivenTopAsk t={t} put={sharing} where={o.where} onClose={() => setSharing(null)} onShare={(level) => void add(sharing.file, level)} />}
    </Over>
  );
}
