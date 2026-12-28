// The sentences the sidebar's notices say (Notice.tsx): what moved where
// ("# plans moved to ☆ Starred."), what was deleted or muted, the places in
// them bold with their marks.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import type { ReactNode } from "react";

import { EmojiFace } from "./EmojiFace";
import { MarkOf } from "./channelMark";
import * as I from "./icons";
import type { Pickable } from "./Sections";
import type { Section } from "./useSections";
import type { Word, Words } from "./words";

/** One of the reader's words with its places filled by what is drawn there
 * (a section's name and mark, a channel's), wherever the language puts them. */
export function fillWords(t: Words, word: Word, parts: Record<string, ReactNode>, count?: number): ReactNode {
  return sentencePlaces(parts, (at) => t(word, { ...(count !== undefined && { count }), ...at }));
}

/** A section as a notice names it: bold, after its mark (its emoji, the
 * Starred star, else a list's). */
export function sectionInWords(name: string, emoji = "", starred = false): ReactNode {
  return (
    <strong className="m-notice-place">
      {emoji ? <EmojiFace name={emoji} /> : starred ? <I.Star size={15} /> : <I.BulletList size={15} />}
      {name}
    </strong>
  );
}

/** A conversation as a notice names it: a channel after its mark. */
export function conversationInWords(name: string, kind?: "channel" | "group" | "person", isPrivate = false, id = ""): ReactNode {
  if (kind !== "channel") return name;
  return (
    <span className="m-notice-place">
      <MarkOf id={id} known={isPrivate} size={15} />
      {name}
    </span>
  );
}

/** A section of the reader's as a notice names it. */
export function sectionWordsOf(section: Pick<Section, "type" | "name" | "emoji">): ReactNode {
  return sectionInWords(section.name, section.emoji, section.type === "stars");
}

/** A conversation of the sidebar's (its ID) as a notice names it. */
export function conversationWordsOf(pickables: Pickable[], id: string): ReactNode {
  const item = pickables.find((one) => one.id === id);
  return conversationInWords(item?.name ?? "", item?.kind, item?.isPrivate, item?.id);
}

/** "# plans moved to ≡ Projects." — or how many did. */
export function movedWords(t: Words, pickables: Pickable[], ids: string[], section: Pick<Section, "type" | "name" | "emoji">, first = ids[0]): ReactNode {
  const place = sectionWordsOf(section);
  return ids.length === 1 ? fillWords(t, "sectionMovedOne", { name: conversationWordsOf(pickables, first), section: place })
    : fillWords(t, "sectionMovedMany", { section: place }, ids.length);
}

/** "Renamed to ≡ Projects." */
export function renamedWords(t: Words, name: string, emoji: string): ReactNode {
  return fillWords(t, "sectionRenamed", { name: sectionInWords(name, emoji) });
}

/** "Deleted ≡ Projects." */
export function deletedWords(t: Words, section: Pick<Section, "type" | "name" | "emoji">): ReactNode {
  return fillWords(t, "sectionDeleted", { name: sectionWordsOf(section) });
}
