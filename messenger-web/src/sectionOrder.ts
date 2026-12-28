// The order the sidebar's sections stand in: as the reader puts them (kept with
// the sections themselves, useSections.ts), those that come and go at its top.
import { SECTIONS } from "./menuOrder";
import type { Section } from "./useSections";

const PART: { readonly [type in Section["type"]]?: (typeof SECTIONS)[number] } = { stars: "stars", channels: "channels", direct_messages: "direct", recent_apps: "apps" };

/** A section as the sidebar's parts name it: a built-in one as SECTIONS does, one of the reader's own by its ID. */
export const partOf = (section: Section): string => PART[section.type] ?? section.id;

/** Every part of the sidebar's list in its order: the VIPs' unread over them all; the external and the temporary channels at
 * the top, under Starred where that is first. */
export function sectionsStand(sections: Section[]): string[] {
  if (sections.length === 0) return [...SECTIONS];
  const kept = sections.map(partOf);
  const first = kept[0] === "stars" ? 1 : 0;
  return ["vip", ...kept.slice(0, first), "external", "temporary", ...kept.slice(first), "setup"];
}

/** What moves a section up or down past the one before or after it, of those shown (their IDs, in their order). */
export function stepsOf(shown: string[], id: string, place: (id: string, beside: string, after: boolean) => void) {
  const at = shown.indexOf(id);
  const by = (step: 1 | -1) => (at >= 0 && shown[at + step] !== undefined ? () => place(id, shown[at + step]!, step > 0) : undefined);
  return { onUp: by(-1), onDown: by(1) };
}
