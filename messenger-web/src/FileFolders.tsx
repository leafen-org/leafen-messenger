// A file put at its conversation's top from its ⋮: "탭으로 추가" — it stands
// there as a tab of its own — and "폴더에 추가 ›" — into one of the
// conversation's folders, or a new one named first (or "사용 가능한 폴더 없음"
// above "새 폴더" where there are none). Each says where it went.
import { useState } from "react";
import { fileNameInLine } from "@leafen/shared-web/fileNames";

import { acted, sayDone } from "./act";
import { useChannelRules } from "./channelRules";
import { FolderNameWindow } from "./FolderWindows";
import * as I from "./icons";
import { linkToKeep } from "./linkNamed";
import type { ShownFile } from "./MessageFiles";
import type { ShareLevel } from "./ShareWithAsk";
import { folderNamed, useFolders, type Folder } from "./useFolders";
import type { Words } from "./words";

/** Puts a file at a conversation's top as a tab of its own, and says so. */
export async function addFileTab(t: Words, file: ShownFile, channel: string) {
  const answer = await acted("conversations.tabs.add", { channel, file_id: file.id });
  if (answer.ok) sayDone(t("fileTabAdded", { name: fileNameInLine(file.title || file.name) }));
}

type Into = Pick<Folder, "id" | "title">;
const called = (file: ShownFile) => ({ id: file.id, title: file.title || file.name });

/** Puts a file in a folder, and says so; level: what the conversation's people may do with one shared with them so. */
export async function intoFolder(t: Words, file: { id: string; title: string }, channel: string, folder: Into, level?: ShareLevel) {
  const answer = await acted("bookmarks.add", { channel_id: channel, type: "file", title: file.title, entity_id: file.id, parent_id: folder.id, ...(level ? { access_level: level } : {}) });
  if (answer.ok) sayDone(t("fileFolderAdded", { name: fileNameInLine(file.title), folder: folderNamed(t, folder.title) }));
}

/** Puts a link in a folder, and says so by its title, kept with it unless own: the name of a thing of this server's, which
 * isn't told to whoever can't open it (linkNamed.ts). */
export async function linkIntoFolder(t: Words, link: { url: string; title: string; own?: boolean }, channel: string, folder: Into) {
  const { link: address, title } = await linkToKeep(link);
  const answer = await acted("bookmarks.add", { channel_id: channel, type: "link", title: title || address, link: address, parent_id: folder.id });
  if (answer.ok) sayDone(t("linkFolderAdded", { name: fileNameInLine(link.title || title || address), folder: folderNamed(t, folder.title) }));
}

/** The lines of "폴더에 추가 ›": the conversation's folders, then "새 폴더", a tab of its own, for whoever adds one. */
export function FolderLines(o: { t: Words; channel: string; onPut: (folder: Into) => void; onDone: () => void; onNew: () => void }) {
  const { t } = o;
  const folders = useFolders(o.channel);
  const { mayTab } = useChannelRules(o.channel);
  return (
    <>
      {folders.known && folders.items.length === 0 && <div className="m-menu-group">{t("folderNone")}</div>}
      {folders.items.map((folder) => (
        <button key={folder.id} type="button" role="menuitem" onClick={() => (o.onDone(), o.onPut(folder))}>
          <I.Folder size={16} /><span className="m-menu-name">{folderNamed(t, folder.title)}</span>
        </button>
      ))}
      {mayTab && (
        <>
          <div className="m-menu-line" role="separator" />
          <button type="button" role="menuitem" onClick={() => (o.onDone(), o.onNew())}><I.Plus size={16} /><span>{t("folderNew")}</span></button>
        </>
      )}
    </>
  );
}

/** A file's. */
export function FileFolderLines(o: { t: Words; file: ShownFile; channel: string; onDone: () => void; onNew: () => void }) {
  return <FolderLines {...o} onPut={(folder) => void intoFolder(o.t, called(o.file), o.channel, folder)} />;
}

/** "폴더 만들기" for what is put in the folder made. */
export function useNewFolder(t: Words) {
  const [asked, setAsked] = useState<{ channel: string; put: (folder: Into) => void } | null>(null);
  const window = asked && <FolderNameWindow t={t} channel={asked.channel} onClose={() => setAsked(null)} onMade={asked.put} />;
  return { ask: (channel: string, put: (folder: Into) => void) => setAsked({ channel, put }), window };
}

/** The same for a file. */
export function useNewFileFolder(t: Words) {
  const { ask, window } = useNewFolder(t);
  return { ask: (file: ShownFile, channel: string) => ask(channel, (folder) => void intoFolder(t, called(file), channel, folder)), window };
}
