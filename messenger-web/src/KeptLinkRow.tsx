// A link among the files the reader keeps — starred, or in a section of theirs —
// in the Files tab's list: its site's mark and what it is called, opened in a tab
// of the browser's own, and taken out at its end; while files are managed
// together, a box before it.
import type { SectionLink } from "./keptLinks";
import { FileTick } from "./FilesBulk";
import * as I from "./icons";
import { useLinkCalled, useLinkNamed } from "./linkNamed";
import { LinkMark } from "./LinkMark";
import { linkTarget } from "./mrkdwn";
import { isHere } from "./serviceLinks";
import type { Words } from "./words";

/** ticked: whether its box is, with tick to change it; none where they aren't managed together. out: what taking it out is called. */
export function KeptLinkRow(o: { t: Words; link: SectionLink; ticked?: boolean; onTick: () => void; out: string; onOut: () => void }) {
  const { link, title, icon } = o.link;
  // What wasn't known of a page as it was kept is read now.
  const page = useLinkNamed(!isHere(link) && (!title || icon === undefined) ? link : "", 0);
  const called = useLinkCalled({ link, title: title || page.title });
  const inside = <><LinkMark small link={link} icon={icon ?? page.icon} size={16} /><span>{called}</span></>;
  return (
    <div role="listitem" className="m-files-recent">
      {o.ticked !== undefined && <FileTick t={o.t} on={o.ticked} name={called} onChange={o.onTick} />}
      {o.ticked !== undefined ? <button type="button" data-leads onClick={o.onTick}>{inside}</button>
        : <a data-leads href={linkTarget(link) ?? undefined} target="_blank" rel="noreferrer noopener">{inside}</a>}
      {o.ticked === undefined && <button type="button" className="m-icon-button" aria-label={o.out} title={o.out} onClick={o.onOut}><I.Close size={14} /></button>}
    </div>
  );
}
