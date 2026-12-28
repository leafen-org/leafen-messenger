// The pages on the web linked to in what is being written: under the words, a small card of each a message would show one
// of (LinkPreview.tsx) — its site, its name and how it describes itself —, which the writer may take away: the link then
// goes without one. A page is asked about once its address has stood still a while, not as it is typed, by the server
// and under its rules (links.preview); not by one who has the previews of websites off.
import { useEffect, useState } from "react";

import { ownAddress } from "./address";
import type { BoxLinks } from "./boxLinks";
import * as I from "./icons";
import { linkNamed, type LinkNamed } from "./linkNamed";
import { useMyPref } from "./myPrefs";
import { Picture } from "./OutsidePicture";
import type { Words } from "./words";
import "./pagesInBox.css";

const STILL_MS = 1000;
// As many as a message shows.
const MOST = 5;

const onTheWeb = (link: string) => /^https?:\/\//i.test(link) && ownAddress(link).kind === "none";

export function PagesInBox({ t, held }: { t: Words; held: BoxLinks }) {
  const [known, setKnown] = useState<Record<string, LinkNamed>>({});
  const on = useMyPref("link_previews") !== "false";
  const pages = on ? held.links.slice(0, MOST).filter((link) => onTheWeb(link) && !held.away.includes(link)) : [];
  const wanted = pages.filter((link) => !known[link]).join(" ");
  useEffect(() => {
    if (!wanted) return;
    let here = true;
    const still = window.setTimeout(() => {
      for (const link of wanted.split(" ")) void linkNamed(link).then((page) => here && setKnown((had) => ({ ...had, [link]: page })));
    }, STILL_MS);
    return () => {
      here = false;
      window.clearTimeout(still);
    };
  }, [wanted]);
  const shown = pages.flatMap((link) => (known[link]?.site && !known[link].here ? [{ link, page: known[link] }] : []));
  if (shown.length === 0) return null;
  return (
    <div className="m-forwards-waiting" role="list">
      {shown.map(({ link, page }) => (
        <div key={link} role="listitem" className="m-forward-wait m-page-wait">
          <div className="m-forward-wait-head">
            {page.icon && <Picture address={page.icon} alt="" width={16} height={16} onError={(event) => (event.currentTarget.style.display = "none")} />}
            <strong>{page.site}</strong>
          </div>
          <p dir="auto">
            <a href={link} target="_blank" rel="noreferrer noopener">{page.title || link}</a>
            {page.text && <span>{page.text}</span>}
          </p>
          <button type="button" className="m-attached-remove" aria-label={t("removePreview")} title={t("removePreview")} onClick={() => held.takeAway(link)}>
            <I.Close size={12} />
          </button>
        </div>
      ))}
    </div>
  );
}
