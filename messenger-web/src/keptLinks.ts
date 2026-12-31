// The links the reader keeps among their files, beside them: in Starred (their
// preference starred_links) or in a section of theirs (file_sections), each by
// its address as a file is by its ID, with its page's own name and where its
// site's icon is, where they were known; a thing of this server's with neither,
// as it is called what they may know it by each time it is read (linkNamed.ts).
import { cutName } from "./linkNamed";
import { linkTarget } from "./mrkdwn";
import { prefNow, setListed, setMyPref, useMyPref } from "./myPrefs";
import { isHere } from "./serviceLinks";

export type SectionLink = { link: string; title: string; icon?: string };
/** What is kept in Starred or a section: a file by its ID, or a link. */
export type KeptThing = string | SectionLink;
/** What a thing is told from others by: a file's ID, a link's address. */
export const idOf = (thing: KeptThing) => (typeof thing === "string" ? thing : thing.link);

/** A link by its address and what is known of it where it stands: what it is called, "" for no name, and its site's icon. */
export type PutLink = { url: string; title: string; icon?: string; own?: boolean };

/** That link as it is kept here. */
export const linkKept = ({ url, title, icon, own }: PutLink): SectionLink =>
  own || isHere(url) ? { link: url, title: "" } : { link: url, title: title === url ? "" : cutName(title), ...(icon ? { icon } : {}) };

/** Links as a preference keeps them; one no link may open is none. */
export function linksOf(kept: unknown): SectionLink[] {
  if (!Array.isArray(kept)) return [];
  const words = (one: unknown) => (typeof one === "string" ? one : "");
  return kept
    .map((one: Partial<SectionLink> | null) => ({ link: words(one?.link), title: words(one?.title), ...(typeof one?.icon === "string" ? { icon: one.icon } : {}) }))
    .filter(({ link }) => linkTarget(link));
}

function starredOf(pref: string): SectionLink[] {
  try {
    return pref ? linksOf(JSON.parse(pref)) : [];
  } catch {
    return [];
  }
}

export const useStarredLinks = () => starredOf(useMyPref("starred_links"));

/** Puts a file or a link in Starred, or takes it out; whether it went. */
export function setStarred(thing: KeptThing, on: boolean): Promise<boolean> {
  if (typeof thing === "string") return setListed("starred_files", thing, on);
  const others = starredOf(prefNow("starred_links")).filter((one) => one.link !== thing.link);
  const now = on ? [...others, thing] : others;
  return setMyPref("starred_links", now.length > 0 ? JSON.stringify(now) : "");
}
