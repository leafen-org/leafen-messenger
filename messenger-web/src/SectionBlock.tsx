// A sidebar section whole — its head and every row under it —, one place to let
// a dragged row go (sidebarDrag.ts): over any of it, as over its head; and where
// a section dragged by its head goes before or after it, what belongs over it
// (above: agents' code channels, over the channels) with it. And what
// letting one go there does: into Starred or one of the reader's own, or, over
// the built-in section it belongs to, out of those and back there. Either is said
// in the sidebar's notice, with its undo.
import type { ReactNode } from "react";

import { isDirect } from "./channelNames";
import type { Person } from "./Frame";
import { conversationWordsOf, fillWords, movedWords, sectionWordsOf } from "./SectionNotice";
import type { Pickable } from "./Sections";
import { type Takes, useDropTarget } from "./sidebarDrag";
import type { Section, Sections } from "./useSections";
import type { Words } from "./words";

export function SectionBlock({ id, takes, above, children }: { id: string; takes?: Takes; above?: ReactNode; children: ReactNode }) {
  const ref = useDropTarget(takes);
  return (
    <div className="m-section-place" data-section={id}>
      {above}
      <div className="m-section-block" ref={ref}>{children}</div>
    </div>
  );
}

/** What a section does with a conversation let go over it; none where it is there already, or has no place for it. */
export function takesInto(o: { t: Words; sections?: Sections; pickables: Pickable[]; people: Person[]; section: Section }): Takes | undefined {
  const { t, sections: sx, pickables, section } = o;
  if (!sx) return undefined;
  // Starred as the notice names it.
  const named = (one: Section) => (one.type === "stars" ? { ...one, name: t("starredSection") } : one);
  if (section.type === "standard" || section.type === "stars")
    return (id) => (section.ids.includes(id) ? undefined : () => void sx.move(section.id, [id], isDirect, movedWords(t, pickables, [id], named(section))));
  return (id) => {
    const from = sx.sections.find((one) => (one.type === "standard" || one.type === "stars") && one.ids.includes(id));
    // An app's conversation is let go over the direct messages too: the apps' section is there only while it holds some.
    const belongs = section.type === "channels" ? !isDirect(id) : section.type === "direct_messages" ? isDirect(id) : o.people.some((one) => one.bot && one.conversation === id);
    if (!from || !belongs) return undefined;
    return () => void sx.move(section.id, [id], isDirect, fillWords(t, "sectionRemovedOne", { name: conversationWordsOf(pickables, id), section: sectionWordsOf(named(from)) }));
  };
}
