// What a link being kept is called, for whoever keeps it to have its name
// offered as its address is typed: the messenger's own canvas or list by its
// title, a thing of the server's other services by its card, and a page on the
// web by what it calls itself, which the server reads (links.preview).
// A thing of this server's has its name for those alone who can open it: kept
// with the link, it would be told to everyone in the conversation. Such a link
// is kept by its address, and called by each reader what they may know it by.
import { useEffect, useState } from "react";

import { ownAddress } from "./address";
import { callMethod } from "./api";
import { cardOf, isHere, useServiceCards } from "./serviceLinks";

// here: named by this server, for the reader alone. site, text: its site's name and what it says of itself, of a page a
// message shows a card of (PagesInBox.tsx).
export type LinkNamed = { title: string; icon: string; site?: string; text?: string; here?: boolean };

const NONE: LinkNamed = { title: "", icon: "" };
// Typing stopped this long, the address is read; and the longest one kept before it was read is waited for.
const TYPED_MS = 400;
const WAIT_MS = 3000;
// Each page on the web asked about once while this one is open.
const reads = new Map<string, Promise<LinkNamed | null>>();

async function read(link: string): Promise<LinkNamed | null> {
  const own = ownAddress(link);
  if ((own.kind === "canvas" || own.kind === "list") && !own.origin) {
    // quiet: one they can't open, or gone, has no name to offer.
    const answer = await callMethod("files.info", { file: own.id });
    return { title: answer.ok ? (answer.file.title ?? "") : "", icon: "", here: true };
  }
  if (own.kind !== "none" || !/^https?:/.test(link)) return NONE;
  const card = await cardOf(link);
  if (card) return { title: (card.can_open && card.title) || "", icon: "", here: true };
  const page = await callMethod("links.preview", { link });
  if (page.ok) return { title: page.title ?? "", icon: page.icon ?? "", site: page.site, text: page.text };
  return null;
}

/** What a link is called, as asked once while this page is open. */
export async function linkNamed(link: string): Promise<LinkNamed> {
  const asked = reads.get(link) ?? read(link);
  reads.set(link, asked);
  const known = await asked;
  // One that wasn't read is asked about again, and one the reader may be let into, or no longer.
  if (!known || known.here) reads.delete(link);
  return known ?? NONE;
}

/** The name to keep with a link its keeper gave none: its page's own, "" where that isn't soon or is each reader's to be told. */
export const nameToKeep = (link: string) => Promise.race([linkNamed(link).then((one) => (one.here ? "" : one.title)), new Promise<string>((done) => void window.setTimeout(done, WAIT_MS, ""))]);

/** What the link typed is called, once it is ("" while none is); wait: how long it is to stand still first. */
export function useLinkNamed(link: string, wait = TYPED_MS): LinkNamed {
  const [known, setKnown] = useState({ link: "", named: NONE });
  useEffect(() => {
    if (!link) return;
    let live = true;
    const typed = window.setTimeout(() => void linkNamed(link).then((one) => live && setKnown({ link, named: one })), wait);
    return () => {
      live = false;
      window.clearTimeout(typed);
    };
  }, [link, wait]);
  return known.link === link ? known.named : NONE;
}

/** What a kept link is called to the reader: as whoever kept it named it; one kept by its address alone, what it leads to
 * here is called, where they can open that. */
export function useLinkCalled({ title, link }: { title: string; link: string }): string {
  const asked = title === link && isHere(link);
  const card = useServiceCards(asked ? [link] : [])[link];
  const own = useLinkNamed(asked && ownAddress(link).kind !== "none" ? link : "", 0);
  return (card?.can_open && card.title) || own.title || title;
}
