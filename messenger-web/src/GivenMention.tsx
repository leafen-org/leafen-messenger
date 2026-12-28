// A canvas or a list linked to in a message, by its name and its sign as a
// person or a channel is named; one deleted says so, and one the reader can't
// open stays the address that was written, its name not said. A message that is
// such a link alone says that its writer shared it.
import type { ReactNode } from "react";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import { givenIn, useGivenCard, wasDeleted, type GivenLink } from "./givenLinks";
import * as I from "./icons";
import { linkTarget } from "./mrkdwn";
import type { RichElement } from "./richtext";
import { words } from "./words";

export function GivenMention({ one, href, said }: { one: GivenLink; href: string; said: string }) {
  const card = useGivenCard(one);
  if (card === null && wasDeleted(one)) return <span className="m-mention m-given-mention m-given-gone"><I.Trash size={14} />{words()(one.kind === "list" ? "deletedList" : "deletedCanvas")}</span>;
  if (!card || "workflow" in card) return <a href={href} dir="ltr" target="_blank" rel="noreferrer noopener">{said}</a>;
  const list = "items" in card;
  return <a dir="auto" className="m-mention m-given-mention" href={href}>{list ? <I.ListTable size={14} /> : <I.Canvas size={14} />}{card.title || words()(list ? "untitledList" : "untitled")}</a>;
}

/** A canvas's or a list's link that is all a message says: as what its writer did. */
export function sharedAlone(lines: RichElement[]): ReactNode {
  const line = lines.length === 1 && lines[0]!.type === "rich_text_section" ? lines[0]!.elements.filter((one) => one.type !== "text" || one.text.trim()) : [];
  const link = line.length === 1 && line[0]!.type === "link" && !line[0]!.text ? linkTarget(line[0]!.url) : null;
  const one = link ? givenIn([link])[0] : undefined;
  if (!link || !one || (one.kind !== "canvas" && one.kind !== "list")) return null;
  return sentencePlaces({ name: <GivenMention one={one} href={link} said={link} /> }, (at) => words()(one.kind === "list" ? "sharedList" : "sharedCanvas", at));
}
