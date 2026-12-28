// A name typed whole after from:, to:, with: or in:, spaces and all: whose or
// which it is. The words after the colon are the name's as long as they spell
// one, the longest there is ("from:@Kim Jiho plan" is Kim Jiho's, though there
// be a Kim) — as the server reads a line someone else's program sends it.
import { emojiCalled, emojiNamed } from "../emoji";
import type { Group } from "../Frame";
import { allNames } from "../peopleNames";
import { sectionName } from "../sectionNames";
import type { Known } from "./named";
import { pieces, sectionSaid, type Modifier } from "./query";

const NAMING: readonly Modifier[] = ["from", "to", "with", "in"];
export const namesOne = (modifier: Modifier | undefined): boolean => modifier !== undefined && NAMING.includes(modifier);

/** What a modifier may name, and what it is called: by one of its names, or by its people's one after another. */
type Called = { value: string; names: string[]; people?: string[][] };

const plain = (name: string) => name.normalize("NFC").toLowerCase().trim().replace(/\s+/g, " ");

function calledIn(known: Known, modifier: Modifier, sign: string): Called[] {
  const people = known.people.map((one): Called => ({ value: one.me ? "me" : `<@${one.id}>`, names: [...allNames(one), ...(one.me ? ["me"] : [])].map(plain) }));
  if (modifier !== "in" || sign === "@") return people;
  const channels = [...known.channels, ...(known.archived ?? [])].map((one): Called => ({ value: `<#${one.id}>`, names: [plain(one.name)] }));
  const groups = (known.groups ?? []).map((one): Called => ({
    value: `<#${one.id}>`, names: one.name ? [plain(one.name)] : [], people: one.people.map((person) => allNames(person).map(plain)),
  }));
  if (sign === "#") return [...channels, ...groups];
  const own = [{ value: "activity", names: ["activity", plain(known.t("searchInActivity"))] }, ...(known.sections ?? []).map((one) => ({ value: sectionSaid(one.id), names: [plain(sectionName(one))] }))];
  return [...own, ...channels, ...groups, ...people];
}

// How far what is typed goes along a list of people's names, in any order, a
// comma after each but the last: the length of the whole of it, 0 for less;
// begins, whether it may yet become the whole.
function along(typed: string, people: string[][]): { whole: number; begins: boolean } {
  let whole = 0, begins = false;
  people.forEach((names, at) => {
    for (const name of names) {
      if (name.startsWith(typed)) begins = true;
      if (!typed.startsWith(name)) continue;
      const rest = typed.slice(name.length);
      if (people.length === 1) {
        if (!rest || rest.startsWith(" ")) whole = Math.max(whole, name.length);
        continue;
      }
      const comma = /^,\s*/.exec(rest);
      if (!comma) continue;
      const next = along(rest.slice(comma[0].length), people.filter((_, other) => other !== at));
      if (next.whole > 0) whole = Math.max(whole, name.length + comma[0].length + next.whole);
      begins ||= next.begins;
    }
  });
  return { whole, begins };
}

/** Whether what is typed (in lower case) begins a group's people's names, one after another in any order. */
export const groupCalled = (group: Group, typed: string): boolean => typed !== "" && along(typed, group.people.map((one) => allNames(one).map(plain))).begins;

/** What is typed after a naming modifier's colon: the thing it names whole, and how many letters of it are the name's;
 * begins, whether something's name begins with all of it. */
export function spelled(known: Known, modifier: Modifier, typed: string): { begins: boolean; value?: string; length: number } {
  const sign = /^[@#]/.exec(typed)?.[0] ?? "", said = typed.slice(sign.length).normalize("NFC").toLowerCase();
  const found: { begins: boolean; value?: string; length: number } = { begins: false, length: 0 };
  // Letters that change their number as they are lowered can't be told where they stand.
  if (!said.trim() || said.length !== typed.length - sign.length) return found;
  for (const one of calledIn(known, modifier, sign)) {
    for (const { whole, begins } of [...one.names.map((name) => along(said, [[name]])), ...(one.people && one.people.length > 0 ? [along(said, one.people)] : [])]) {
      found.begins ||= begins;
      if (whole > 0 && whole + sign.length > found.length) (found.value = one.value), (found.length = whole + sign.length);
    }
  }
  return found;
}

/** A line as it is once the emoji a modifier is for is closed by its second ":" ("has::tada:"), nothing more of it to
 * type; undefined while it isn't, or where there is no such emoji. */
export function emojiClosed(line: string): string | undefined {
  const name = /(?:^|\s)-?(?:has|hasmy)::([^\s:]+):$/i.exec(line)?.[1], emoji = name && emojiCalled(name);
  if (!emoji) return undefined;
  // One of its names stays as typed; the one the screen's language gives it is its own.
  return emojiNamed(name) ? line : `${line.slice(0, -name.length - 1)}${emoji.name}:`;
}

/** A line with the names typed whole in it as the things they name (from:<@U…>), and whether there were any. */
export function settled(line: string, known: Known): { line: string; named: boolean } {
  const all = pieces(line), said: string[] = [];
  let named = false;
  for (let at = 0; at < all.length; at++) {
    const one = all[at]!;
    said.push(one.raw);
    if (!namesOne(one.modifier) || one.value.startsWith("<")) continue;
    let end = at + 1;
    while (end < all.length && !all[end]!.modifier && !/^-?"|^-./.test(all[end]!.raw)) end++;
    const typed = [one.value, ...all.slice(at + 1, end).map((next) => next.raw)].join(" ");
    const found = spelled(known, one.modifier!, typed);
    if (!found.value) continue;
    named = true;
    said[said.length - 1] = `${one.out ? "-" : ""}${one.modifier}:${found.value}`;
    at += typed.slice(0, found.length).split(" ").length - 1;
  }
  return { line: said.join(" "), named };
}
