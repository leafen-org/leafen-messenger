// Every name a person goes by — their full one and the one they show —, so
// they are found by either wherever a name is typed, whichever of the two the
// screens show (quick.ts: shownName). What their profiles say in the fields
// their organization shows in search (users.list's profile.fields) finds them
// too ("검색에 표시") — though it is no name of theirs to show.
import { foldedWords, nameForm, soNamedFirst } from "@leafen/shared-web/soNamed";

import { searchedNow } from "./profileNames";
import { asName } from "./words";
import { rulesOf } from "./workspaceRules";

const known = new Map<string, string[]>();
const searched = new Map<string, string[]>();
// How their names are said, which finds them where the workspace shows it in search.
const sounded = new Map<string, string>();
// Apps' bots: their username finds them, but is never shown beside their name.
const bots = new Set<string>();

// Everyone by the name the screens show, for a line's words said where no screen gives them.
let shown: Record<string, string> = {};
export const keepNamesShown = (names: Record<string, string>) => {
  if (names !== shown) alikes = null;
  shown = names;
};
export const namesShown = () => shown;

type Read = {
  id: string; name?: string; real_name?: string; is_bot?: boolean; deleted?: boolean;
  profile?: { email?: string; title?: string; name_pronunciation?: string; fields?: Record<string, { value?: string; alt?: string }> | null };
};

/** Notes people's names as they are read, and what finds them besides where the list says. */
export function keepNames(people: Read[]) {
  alikes = null;
  for (const one of people) {
    if (one.deleted) left.add(one.id);
    else left.delete(one.id);
    if (one.profile) seen.set(one.id, { email: one.profile.email ?? "", title: one.profile.title ?? "" });
    known.set(one.id, [...new Set([one.name, one.real_name].filter((name): name is string => Boolean(name)))]);
    if (one.is_bot) bots.add(one.id);
    if (one.profile) sounded.set(one.id, one.profile.name_pronunciation ?? "");
    // A person read alone (a change of theirs) says nothing of their fields: what was read stays.
    if (one.profile && "fields" in one.profile) {
      searched.set(one.id, Object.values(one.profile.fields ?? {}).flatMap((field) => [field.value, field.alt]).filter((word): word is string => Boolean(word)));
    }
  }
}

/** What finds a person besides their names, folded as what is typed is compared. */
export const searchedWords = (id: string) => [...(searched.get(id) ?? []), ...saidWords(id)].map(foldedWords);
const saidWords = (id: string) =>
  sounded.get(id) && searchedNow("name_pronunciation") && !rulesOf().profileHidden.split(",").includes("name_pronunciation") ? [sounded.get(id)!] : [];

const namesOf = (one: { id: string; name: string }) => [asName(one.name), ...(known.get(one.id) ?? []).filter((name) => name !== one.name)];

/** Every name a person goes by, the one shown first. */
export const allNames = (one: { id: string; name: string }): string[] => [...new Set([one.name, ...(known.get(one.id) ?? [])])].filter(Boolean);

/** The name of theirs that isn't the one shown, "" when there is none. */
export const otherName = (one: { id: string; name: string }) => (bots.has(one.id) ? "" : (namesOf(one)[1] ?? ""));

// What a list may say of a person beside their names, their address where the
// workspace shows it and their title; those who left it; and who goes by one name.
const seen = new Map<string, { email: string; title: string }>();
const left = new Set<string>();
let alikes: Map<string, string[]> | null = null;

const sayable = (id: string) => {
  const { email = "", title = "" } = seen.get(id) ?? {}, rules = rulesOf(), off = rules.profileHidden.split(",");
  return [...(known.get(id) ?? []), off.includes("email") || rules.emails === "none" ? "" : email, title, id].filter(Boolean);
};

/** What tells a person from others called the same: the first that is theirs
 * alone of another name of theirs, their address, their title and their ID. */
export function apartFrom(one: { id: string; name: string }, others: string[]): string {
  if (!known.has(one.id) || !others.length) return "";
  const theirs = new Set(others.flatMap(sayable));
  return sayable(one.id).find((word) => word !== one.name && !theirs.has(word)) ?? one.id;
}

/** What tells one of some choices from the others of its name: what is noted
 * of it where that is its alone, as the choices themselves say. */
export function apartIn(one: { id: string; name: string; note?: string }, choices: { id: string; name: string; note?: string }[]): string {
  const others = choices.filter((other) => other.id !== one.id && other.name === one.name);
  if (one.note && others.length && others.every((other) => other.note !== one.note)) return one.note;
  return apartFrom(one, others.map((other) => other.id));
}

/** What tells a person from whoever else in the workspace the screens call by
 * their name, "" for one alone in it. */
export function toldApart(id: string): string {
  if (!alikes) {
    alikes = new Map();
    for (const [other, name] of Object.entries(shown)) {
      if (!left.has(other) && !bots.has(other)) alikes.set(name, [...(alikes.get(name) ?? []), other]);
    }
  }
  const name = shown[id] ?? "";
  return apartFrom({ id, name }, (alikes.get(name) ?? []).filter((other) => other !== id));
}

/** What stands beside a person's name where one is picked: the name of theirs
 * that isn't shown, and what tells them from another of the shown one. */
export const besideName = (one: { id: string; name: string }) => [...new Set([otherName(one), toldApart(one.id)])].filter(Boolean).join(" · ");

/** Whether any name of theirs holds what is typed. */
export function calledBy(one: { id: string; name: string }, typed: string): boolean {
  const words = nameForm(typed);
  return !words || namesOf(one).some((name) => foldedWords(name).includes(words)) || searchedWords(one.id).some((word) => word.includes(words));
}

/** A name as a list shows it and as it is typed: a channel shown with its "#" is typed without it too. */
export const asTyped = (name: string): string[] => (/^#./u.test(name) ? [name, name.slice(1)] : [name]);

/** What a person or a channel in a list is typed for by, the name shown first. */
export const typedNames = (one: { id: string; name: string }): string[] => [...asTyped(one.name), ...allNames(one)];

/** Of those what is typed finds — people, channels —, whoever goes by just that first: by the name shown, then by another of theirs. */
export const soCalledFirst = <One extends { id: string; name: string }>(found: readonly One[], typed: string): One[] => soNamedFirst(found, typed, typedNames);

/** Whether any name of theirs, or a word in it, begins with what is typed. */
export const begunBy = (one: { id: string; name: string }, typed: string) =>
  [...namesOf(one).map(foldedWords), ...searchedWords(one.id)].some((name) => name.startsWith(typed) || name.split(/\s+/).some((word) => word.startsWith(typed)));

// Whether a name begins with what is typed, but for one letter: another in its place, one too many, or one left out.
function nearly(name: string, typed: string): boolean {
  let at = 0;
  while (at < typed.length && name[at] === typed[at]) at++;
  const rest = typed.slice(at + 1);
  return name.slice(at + 1).startsWith(rest) || name.slice(at).startsWith(rest) || name.slice(at + 1).startsWith(typed.slice(at));
}

// What is typed finds a name from its middle once it says enough of one: a letter alone is in nearly every name, but a
// syllable of Korean, or a character, is a part of its own.
const saysEnough = (typed: string) => typed.length > 1 || /[^\x00-\x7f]/.test(typed);

/** How well what is typed after "@" (folded) calls on a name: 0 where each of its words begins a word of one of
 * the names, in any order; 1 where one of them holds it further on — 민재 calls on 오민재 —; 2 where it is several words
 * that are such a name but for one letter; null where it calls on nobody — the list closes once that is everyone. */
export function callsOn(names: string[], typed: string): 0 | 1 | 2 | null {
  const asked = typed.split(/\s+/).filter(Boolean), all = names.map(foldedWords);
  if (all.some((name) => name.startsWith(typed) || asked.every((word) => name.split(/\s+/).some((one) => one.startsWith(word))))) return 0;
  if (saysEnough(typed) && all.some((name) => name.includes(typed))) return 1;
  return /\s/.test(typed) && all.some((name) => nearly(name, typed)) ? 2 : null;
}

/** The same of a person, by any name of theirs, or by what their profile is found by as it begins. */
export function personCalled(one: { id: string; name: string }, typed: string): 0 | 1 | 2 | null {
  const named = callsOn(namesOf(one), typed);
  return named === 0 || callsOn(searchedWords(one.id), typed) !== 0 ? named : 0;
}
