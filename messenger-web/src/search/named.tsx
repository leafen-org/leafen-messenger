// What a modifier being typed may name, offered under the search box: people
// after from:, to: and with:; after in:, the reader's activity, their sections, people, group
// direct messages and channels — after in:#, the group direct messages, the
// channels and then the archived ones, said to be; after in:@, people —; what a
// message holds after has:, how it is kept after is:, kinds of files after
// type:, the reader's own reactions after hasmy: — those whose names hold what
// is typed after the colon. The days (before: …) are picked on a month
// (Offers.tsx).
import { nameForm, nameHolds, soNamedFirst } from "@leafen/shared-web/soNamed";
import type { ReactNode } from "react";

import { findEmoji, frequentlyUsed } from "../emoji";
import { EmojiFace } from "../EmojiFace";
import type { Channel, Group, Person } from "../Frame";
import { MarkOf } from "../channelMark";
import * as I from "../icons";
import { Avatar } from "../ui";
import type { Word, Words } from "../words";
import { sectionSaid, type Modifier } from "./query";
import { groupCalled } from "./spelled";
import { sectionName } from "../sectionNames";
import type { Section } from "../useSections";
import { allNames, calledBy } from "../peopleNames";
import { listed } from "../namesSaid";

export type Offer = { value: string; label: string; mark: ReactNode; me?: boolean; also?: string };
export type Known = { t: Words; people: Person[]; channels: Channel[]; groups?: Group[]; archived?: Channel[]; sections?: Section[] };

/** The kinds of files, as a search names them, and their words. */
export const FILE_KINDS: readonly [value: string, word: Word][] = [
  ["lists", "searchKindLists"], ["canvases", "searchKindCanvases"], ["documents", "searchKindDocuments"], ["emails", "searchKindEmails"],
  ["images", "searchKindImages"], ["pdfs", "searchKindPdfs"], ["presentations", "searchKindPresentations"], ["snippets", "searchKindSnippets"],
  ["spreadsheets", "searchKindSpreadsheets"], ["audio", "searchKindAudio"], ["videos", "searchKindVideos"],
];
const HAS: readonly [string, Word, ReactNode][] = [
  ["link", "searchHasLink", <I.LinkIcon size={16} />], ["pin", "searchHasPin", <I.Pin size={16} />],
  ["reaction", "searchHasReaction", <I.Smile size={16} />], ["file", "searchHasFile", <I.Files size={16} />],
];
const IS: readonly [string, Word, ReactNode][] = [
  ["saved", "searchIsSaved", <I.Bookmark size={16} />], ["todo", "todos", <I.CheckCircle size={16} />],
  ["thread", "thread", <I.Thread size={16} />], ["dm", "dms", <I.Bubbles size={16} />],
];

const person = (one: Person, t: Words): Offer => ({
  value: one.me ? "me" : `<@${one.id}>`, label: one.name, me: one.me, also: one.left ? t("adminGone") : undefined,
  mark: <Avatar name={one.name} size={20} id={one.id} />,
});
// A channel, and the workspace it is of where another shown goes by its name (as the sidebar tells them apart).
const channel = (one: Channel): Offer => ({ value: `<#${one.id}>`, label: one.name, also: one.placeName, mark: <MarkOf id={one.id} known={one.isPrivate} size={16} /> });
const group = (one: Group): Offer => ({ value: `<#${one.id}>`, label: one.name || listed(one.people.map((person) => person.name)), mark: <span className="m-quick-count">{one.people.length}</span> });
/** A section of the reader's sidebar. */
export const section = (one: Section): Offer => ({
  value: sectionSaid(one.id), label: sectionName(one),
  mark: one.emoji ? <EmojiFace name={one.emoji} /> : one.type === "stars" ? <I.Star size={16} /> : <I.BulletList size={16} />,
});
const emojis = (typed: string): Offer[] =>
  (typed ? findEmoji(typed, 40) : frequentlyUsed()).map((one) => ({ value: `:${one.name}:`, label: `:${one.name}:`, mark: <EmojiFace name={one.name} /> }));

/** What a modifier may name, undefined for one that names a day. */
export function offersOf(known: Known, modifier: Modifier, typed: string): Offer[] | undefined {
  const { t } = known;
  const written = typed.replace(/^[@#:<]+/, ""), part = nameForm(written);
  const holds = (offer: Offer) => nameHolds(offer.label, part) || offer.value.includes(part);
  // One called just what is typed first: a name typed whole is taken before a longer one.
  const first = (offers: Offer[]) => soNamedFirst(offers, written, (offer) => [offer.label, offer.value]).slice(0, 50);
  // The reader is "me" too, as a line names them.
  const isMe = (one: Person) => Boolean(one.me) && part === "me";
  const called = (one: Person) => calledBy(one, part) || isMe(one);
  const listed = (all: readonly [string, Word, ReactNode][]) => first(all.map(([value, word, mark]) => ({ value, label: t(word), mark })).filter(holds));
  // By any name of theirs, the reader by "me".
  const people = () => soNamedFirst(known.people.filter(called), written, (one) => (isMe(one) ? part : allNames(one))).map((one) => person(one, t));
  if (modifier === "from" || modifier === "to" || modifier === "with") return people().slice(0, 50);
  if (modifier === "in") {
    const groups = (known.groups ?? []).filter((one) => holds(group(one)) || groupCalled(one, part)).map(group);
    const archived = (known.archived ?? []).map((one) => ({ ...channel(one), label: t("archivedName", { channel: one.name }), mark: <I.Archive size={16} /> })).filter(holds);
    if (typed.startsWith("#")) return first([...groups, ...known.channels.map(channel).filter(holds), ...archived]);
    if (typed.startsWith("@")) return people().slice(0, 50);
    return first(([{ value: "activity", label: t("searchInActivity"), mark: <I.Bell size={16} /> }] as Offer[]).filter(holds)
      .concat((known.sections ?? []).map(section).filter(holds), people(), groups, known.channels.map(channel).filter(holds)));
  }
  if (modifier === "has") return [...listed(HAS), ...emojis(part)];
  if (modifier === "hasmy") return emojis(part);
  if (modifier === "is") return listed(IS);
  if (modifier === "type") return listed(FILE_KINDS.map(([value, word]) => [value, word, <I.Files size={16} />]));
  return undefined;
}
