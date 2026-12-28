// A message's words where it shows as a line rather than whole: read of its rich
// text where it is all rich text — in mrkdwn a word styled with letters right
// after it, as Korean's particles are, can't be told from marks somebody typed —,
// else of its text, as an app sent it; the messenger's own bot's lines, in the
// reader's language (botSaid.ts).
import { Fragment, type ReactNode } from "react";

import { botSaid, type BotLine } from "./botSaid";
import { sharedAlone } from "./GivenMention";
import { Inlines, MrkdwnText } from "./MessageText";
import { plainLines } from "./mrkdwn";
import { useMentionNames } from "./quick";
import { richBlocks, toText, type Inline, type RichElement } from "./richtext";

type Said = { text?: string; blocks?: unknown };

const richOf = ({ blocks }: Said): RichElement[] => {
  const rich = richBlocks(blocks);
  return Array.isArray(blocks) && rich.length === blocks.length ? rich.flatMap((one) => one.elements) : [];
};

const bare = (elements: Inline[]): Inline[] => elements.map((one) => ("style" in one && one.style ? { ...one, style: undefined } : one));

/** Its words, all of its lines, plain: people and channels by their names, no marks of the format's. */
export function wordsSaid(message: Said & BotLine, names: Record<string, string>): string {
  const own = botSaid(message, names);
  if (own !== undefined) return own;
  const rich = richOf(message);
  if (rich.length === 0) return plainLines(message.text ?? "", names);
  const plain = rich.map((one): RichElement => {
    if (one.type === "rich_text_list") return { ...one, elements: one.elements.map((item) => ({ ...item, elements: bare(item.elements) })) };
    if (one.type === "rich_text_divider") return one;
    return { ...(one.type === "rich_text_preformatted" ? { type: "rich_text_section" as const } : one), elements: bare(one.elements) } as RichElement;
  });
  return plainLines(toText(plain), names, false);
}

/** Its words drawn with their styles in a line that is cut at its end; first, its first line alone. */
export function LineSaid({ message, names: authors, me, first = false }: { message: Said; names: Record<string, string>; me: string; first?: boolean }): ReactNode {
  const names = useMentionNames(authors);
  const rich = richOf(message);
  if (rich.length === 0) {
    const text = message.text ?? "";
    return <MrkdwnText text={first ? text.trim().split("\n")[0]! : text} names={authors} me={me} cut />;
  }
  const shared = sharedAlone(rich);
  if (shared) return shared;
  // The square is asked for as text (U+FE0E): an iPhone draws it as an emoji by itself.
  const lines = rich.flatMap((one): { lead: string; elements: Inline[] }[] => {
    if (one.type === "rich_text_divider") return [];
    if (one.type !== "rich_text_list") return [{ lead: "", elements: one.elements }];
    return one.elements.map((item, at) => ({ lead: one.style === "ordered" ? `${(one.offset ?? 0) + at + 1}. ` : `${["•", "◦", "\u25AA\uFE0E"][one.indent % 3]} `, elements: item.elements }));
  });
  return (first ? lines.slice(0, 1) : lines).map((line, at) => (
    <Fragment key={at}>
      {at > 0 && <br />}
      {line.lead}
      <Inlines elements={first ? firstLine(line.elements) : line.elements} names={names} me={me} />
    </Fragment>
  ));
}

// The elements up to the first break in their words.
function firstLine(elements: Inline[]): Inline[] {
  const at = elements.findIndex((one) => one.type === "text" && one.text.trimStart().includes("\n"));
  const broken = elements[at];
  return broken?.type === "text" ? [...elements.slice(0, at), { ...broken, text: broken.text.trimStart().split("\n")[0]! }] : elements;
}
