// A link's line among a conversation's files and links: its title over where
// it is, or, with no title known, where it is over its path; pointed at, it
// says a press opens it, and at its end its ⓘ shows where it was shared
// (LinkDetails.tsx) and its ⋮ copies it or puts it somewhere (LinkPuts.tsx).
import { copyText } from "@leafen/shared-web/copyText";
import { useState } from "react";

import { sayDone } from "./act";
import { useChannelRules } from "./channelRules";
import type { ConversationLink } from "./conversationsWire.generated";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { LinkMark } from "./LinkMark";
import { useLinkCalled } from "./linkNamed";
import { useLinkPuts } from "./LinkPuts";
import { MenuParts } from "./MenuParts";
import { linkTarget } from "./mrkdwn";
import { Under } from "./Under";
import { hostOf } from "./useFolders";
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
  const { mayTab } = useChannelRules(channel);
  const puts = useLinkPuts(t, channel);
  // A thing of this server's with no words of its own is called what the reader may know it by.
  const named = link.title && link.title !== link.url ? link.title : "";
  const called = useLinkCalled({ title: named, link: link.url });
  const [first, second] = linesOf({ ...link, title: called });
  const close = () => (setOpen(false), puts.shut());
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
            <Under label={t("moreActions")} className="m-file-under" onClose={close}>{() => <>
              <MenuParts t={t} menu="given" rows={{
                "copy-link": <button type="button" role="menuitem" onClick={() => (close(), void copyText(link.url).then(() => sayDone(t("linkCopied"))))}><span>{t("copyLink")}</span></button>,
                ...puts.lines({ url: link.url, title: called, icon: link.icon }, { section: Boolean(target), folder: changes, tab: changes && mayTab && Boolean(target) }, close),
              }} />
            </>}</Under>
          )}
        </span>
      </span>
      {puts.window}
    </div>
  );
}
