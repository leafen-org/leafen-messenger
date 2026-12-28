// A cell's rich text as plain words — on a line, in the box that changes it, to
// search and sort by —, and the words typed there as rich text again.
import { mergeUnits } from "@leafen/shared-web/writtenTogether";

import { channelWords } from "../channelNames";
import { emojiOf } from "../Presence";
import type { RichBlock, RichElement } from "../richtext";
import { handleOf } from "../usergroups";
import { unseenName } from "../UserMention";

type Part = Record<string, unknown>;

// What a part of a line reads as: people, groups and channels by name.
function saidOf(one: Part, names: Record<string, string>): string {
  switch (one.type) {
    case "text":
    case "link":
      return String(one.text ?? one.url ?? "");
    case "user":
      return `@${names[String(one.user_id)] ?? unseenName()}`;
    case "channel":
      return channelWords(String(one.channel_id));
    case "usergroup":
      return `@${handleOf(String(one.usergroup_id))}`;
    case "broadcast":
      return `@${String(one.range)}`;
    case "emoji":
      return emojiOf(`:${String(one.name)}:`);
  }
  return "";
}

function eachPart(value: unknown, tell: (one: Part) => void) {
  if (Array.isArray(value)) return value.forEach((one) => eachPart(one, tell));
  if (!value || typeof value !== "object") return;
  tell(value as Part);
  eachPart((value as Part).elements, tell);
}

// The lines of rich text: a paragraph's, a list's items under their marks.
function linesOf(node: Part, names: Record<string, string>): string[] {
  const inner = (Array.isArray(node.elements) ? node.elements : []) as Part[];
  if (node.type === "rich_text") return inner.flatMap((one) => linesOf(one, names));
  if (node.type === "rich_text_list") {
    const indent = Number(node.indent) || 0;
    return inner.map((one, at) => {
      const mark = node.style === "ordered" ? `${(Number(node.offset) || 0) + at + 1}.` : ["•", "◦", "▪"][indent % 3];
      return `${"    ".repeat(indent)}${mark} ${linesOf(one, names).join("\n")}`;
    });
  }
  return [inner.map((one) => saidOf(one, names)).join("")];
}

/** Rich text as plain words: its people, groups and channels by name. */
export const plain = (value: unknown, names: Record<string, string>): string =>
  (Array.isArray(value) ? (value as Part[]) : []).flatMap((block) => linesOf(block, names)).join("\n").trim();

/** Words typed over a cell's (before) as rich text: whom and what it called on,
 * and its links, stay where their words still stand. */
export function richOf(typed: string, before?: unknown, names: Record<string, string> = {}): RichBlock[] {
  if (!typed) return [];
  const line: Part[] = [];
  let rest = typed;
  eachPart(before, (one) => {
    if (one.type === "text") return;
    const said = saidOf(one, names);
    const at = said ? rest.indexOf(said) : -1;
    if (at < 0) return;
    if (at > 0) line.push({ type: "text", text: rest.slice(0, at) });
    line.push(one);
    rest = rest.slice(at + said.length);
  });
  if (rest) line.push({ type: "text", text: rest });
  return [{ type: "rich_text", elements: [{ type: "rich_text_section", elements: line } as unknown as RichElement] }];
}

// A line's units: each character of its words, and whom or what it calls on whole.
const unitsOf = (blocks: unknown): string[] => {
  const units: string[] = [];
  eachPart(blocks, (one) => {
    if (one.type === "text") units.push(...Array.from(String(one.text ?? "")));
    else if (!("elements" in one)) units.push(JSON.stringify(one));
  });
  return units;
};

/** A cell's words as they are saved, typed over what it held as its box opened, with what someone else put in it since: both stay. */
export function richTogether(typed: RichBlock[], opened: { value: unknown; names: Record<string, string> }, now: { value: unknown; names: Record<string, string> }): RichBlock[] {
  const lineOf = (one: { value: unknown; names: Record<string, string> }) => unitsOf(richOf(plain(one.value, one.names), one.value, one.names));
  const before = lineOf(opened), theirs = lineOf(now);
  if (before.join("\n") === theirs.join("\n")) return typed;
  const line: Part[] = [];
  for (const unit of mergeUnits(before, unitsOf(typed), theirs, true)) {
    const last = line.at(-1);
    if (unit.startsWith("{") && unit.length > 1) line.push(JSON.parse(unit) as Part);
    else if (last?.type === "text") last.text = String(last.text) + unit;
    else line.push({ type: "text", text: unit });
  }
  return line.length ? [{ type: "rich_text", elements: [{ type: "rich_text_section", elements: line } as unknown as RichElement] }] : [];
}
