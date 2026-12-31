// Where a link is put from its ⋮ — a thing of another service's by its card in
// a message, a link among the conversation's or in one of its folders —:
// "섹션에 추가 ›", one of the reader's own beside their files (FileSections.tsx);
// "폴더에 추가 ›", one of the conversation's folders; and "탭으로 추가", its top,
// as a tab of its own. Each says where it went. A thing of this server's (own)
// is kept by its address alone: it is called by each reader what they may know
// it by, and by nothing said to those who can't open it (linkNamed.ts).
import { useState, type ReactNode } from "react";
import { fileNameInLine } from "@leafen/shared-web/fileNames";

import { acted, sayDone } from "./act";
import { FolderLines, linkIntoFolder, useNewFolder } from "./FileFolders";
import { FileSectionLines } from "./FileSections";
import * as I from "./icons";
import { linkKept, type PutLink } from "./keptLinks";
import { linkToKeep } from "./linkNamed";
import { Submenu, SubmenuRow } from "./Submenu";
import type { Words } from "./words";

/** Puts a link at a conversation's top as a tab of its own, and says so. */
export async function addLinkTab(t: Words, link: PutLink, channel: string) {
  const { link: address, title } = await linkToKeep(link);
  const answer = await acted("conversations.tabs.add", { channel, link: address, label: title });
  if (answer.ok) sayDone(t("linkTabAdded", { name: fileNameInLine(link.title || title || address) }));
}

/** Those lines, each where it is offered: into the reader's sections, the conversation's folders, its tabs. done closes the menu
 * they are in; window is a new folder's, to be drawn beside it, and shut is for a menu closed otherwise. */
export function useLinkPuts(t: Words, channel: string) {
  const [under, setUnder] = useState<"" | "sections" | "folders">("");
  const newFolder = useNewFolder(t);
  const shut = () => setUnder("");
  const lines = (link: PutLink, at: { section: boolean; folder: boolean; tab: boolean }, done: () => void) => {
    const close = () => (shut(), done());
    const put = (folder: { id: string; title: string }) => void linkIntoFolder(t, link, channel, folder);
    const more = (which: "sections" | "folders", words: string, inside: ReactNode) => (
      <SubmenuRow open={under === which} onOpen={() => setUnder(which)} onClose={shut} row={<><span>{words}</span><I.CaretRight size={14} /></>}>
        <Submenu>{inside}</Submenu>
      </SubmenuRow>
    );
    return {
      "add-to-section": at.section && more("sections", t("addToSection"), <FileSectionLines t={t} file={linkKept(link)} name={link.title || link.url} onDone={close} />),
      "add-to-folder": at.folder && more("folders", t("addToFolder"), <FolderLines t={t} channel={channel} onPut={put} onDone={close} onNew={() => newFolder.ask(channel, put)} />),
      "add-as-tab": at.tab && <button type="button" role="menuitem" onClick={() => (close(), void addLinkTab(t, link, channel))}><span>{t("addAsTab")}</span></button>,
    };
  };
  return { lines, shut, window: newFolder.window };
}
