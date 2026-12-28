// A link's line among a conversation's files and links: its title over where
// it is, or, with no title known, where it is over its path; pointed at, it
// says a press opens it, and at its end its ⓘ shows where it was shared
// (LinkDetails.tsx) and its ⋮ copies it or puts it in one of the conversation's
// folders.
import { copyText } from "@leafen/shared-web/copyText";
import { useState } from "react";

import { sayDone } from "./act";
import type { ConversationLink } from "./conversationsWire.generated";
import { FolderLines, linkIntoFolder, useNewFolder } from "./FileFolders";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { LinkMark } from "./LinkMark";
import { linkTarget } from "./mrkdwn";
import { Submenu, SubmenuRow } from "./Submenu";
import { Under } from "./Under";
import { hostOf, type Folder } from "./useFolders";
import type { Words } from "./words";

/** What stands on its two lines. */
export function linesOf(link: ConversationLink): [string, string] {
  const host = hostOf(link.url);
  if (link.title && link.title !== link.url) return [link.title, host];
  try {
    const { pathname, search, hash } = new URL(link.url);
    const rest = `${pathname}${search}${hash}`;
    return [host || link.url, rest === "/" ? "" : rest];
  } catch {
    return [link.url, ""];
  }
}

export function LinkLine({ t, channel, link, changes }: { t: Words; channel: string; link: ConversationLink; changes: boolean }) {
  const [open, setOpen] = useState(false);
  const [under, setUnder] = useState(false);
  const newFolder = useNewFolder(t);
  const [first, second] = linesOf(link);
  const close = () => (setOpen(false), setUnder(false));
  const into = (folder: Pick<Folder, "id" | "title">) => void linkIntoFolder(t, { url: link.url, title: first }, channel, folder);
  const inside = (
    <>
      <span className="m-file-mark m-link-mark"><LinkMark link={link.url} icon={link.icon} size={20} /></span>
      <span className="m-attached-words">
        <strong>{first}</strong>
        {second && <small className="m-file-kind">{second}</small>}
        {second && <small className="m-file-press">{t("fileOpenNewTab")}</small>}
      </span>
    </>
  );
  // It opens only where a message's would (linkTarget); another stands as its words.
  const target = linkTarget(link.url);
  return (
    <div className="m-files-line m-files-row">
      {target ? <a className="m-files-open" href={target} target="_blank" rel="noreferrer">{inside}</a> : <span className="m-files-open">{inside}</span>}
      <span className="m-file-tools">
        <button type="button" className="m-icon-button" aria-label={t("linkDetailsView")} title={t("linkDetailsView")} onClick={() => broadcast({ type: "open_link", link })}><I.Info size={16} /></button>
        <span className="m-menu-holder">
          <button type="button" className="m-icon-button" aria-label={t("moreActions")} title={t("moreActions")} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}><I.Kebab size={16} /></button>
          {open && (
            <Under label={t("moreActions")} className="m-file-under" onClose={close}>
              <button type="button" role="menuitem" onClick={() => (close(), void copyText(link.url).then(() => sayDone(t("linkCopied"))))}><span>{t("copyLink")}</span></button>
              {changes && (
                <SubmenuRow open={under} onOpen={() => setUnder(true)} onClose={() => setUnder(false)} row={<><span>{t("addToFolder")}</span><I.CaretRight size={14} /></>}>
                  <Submenu><FolderLines t={t} channel={channel} onPut={into} onDone={close} onNew={() => newFolder.ask(channel, into)} /></Submenu>
                </SubmenuRow>
              )}
            </Under>
          )}
        </span>
      </span>
      {newFolder.window}
    </div>
  );
}
