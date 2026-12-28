// The addresses a box holds, in their order: its links' and those written in its words — seen as they come and go —,
// and those of them that go without a card of what they lead to, taken away by the writer (simpleLink.ts). What it
// leads to: a message (MessageLinksInBox.tsx), a page on the web (PagesInBox.tsx).
import { useEffect, useState, type RefObject } from "react";

import { addressesIn } from "./boxAddresses";
import { cardlessIn, setCardless } from "./simpleLink";

export type BoxLinks = { links: string[]; away: string[]; takeAway: (link: string) => void };

// As a message has them (richtext.ts): an address without its kind opens over http.
const sentAs = (typed: string) => (/^www\./i.test(typed) ? `http://${typed}` : typed);

function linksOf(box: HTMLElement): string[] {
  const named = [...box.querySelectorAll("a[href]")].map((link) => {
    const at = document.createRange();
    at.selectNode(link);
    return { at, link: link.getAttribute("href")! };
  });
  const all = [...named, ...addressesIn(box).map((at) => ({ at, link: sentAs(String(at)) }))];
  return [...new Set(all.sort((one, other) => one.at.compareBoundaryPoints(Range.START_TO_START, other.at)).map((one) => one.link))];
}

export function useBoxLinks(box: RefObject<HTMLDivElement | null>, onChanged: () => void): BoxLinks {
  const [links, setLinks] = useState<string[]>([]);
  const [away, setAway] = useState<string[]>([]);
  useEffect(() => {
    const editor = box.current;
    if (!editor) return;
    let timer = 0;
    const same = (had: string[], now: string[]) => (had.join(" ") === now.join(" ") ? had : now);
    const look = () => {
      timer = 0;
      const now = linksOf(editor), without = cardlessIn(editor).filter((link) => now.includes(link));
      setCardless(editor, without);
      setLinks((had) => same(had, now));
      setAway((had) => same(had, without));
    };
    // Every so often as the words change, not once they stop: an address typed on without a halt is never left as it was.
    const soon = () => {
      timer ||= window.setTimeout(look, 40);
    };
    soon();
    const seen = new MutationObserver(soon);
    seen.observe(editor, { childList: true, characterData: true, subtree: true });
    return () => {
      window.clearTimeout(timer);
      seen.disconnect();
    };
  }, [box]);
  const takeAway = (link: string) => {
    if (!box.current) return;
    const without = [...away, link];
    setCardless(box.current, without);
    setAway(without);
    onChanged();
  };
  return { links, away, takeAway };
}
