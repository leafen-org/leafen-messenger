// What the workspace calls the parts every profile has (admin › 프로필 › 편집): its
// sections, the title and how a name is said. One given no name goes by the screens'.
import { nameRulesNow, useNameRules } from "./quick";
import type { ProfileNamed } from "./teamWire.generated";
import type { Word, Words } from "./words";

export type ProfileNames = Record<string, ProfileNamed>;

let read = { from: "", names: {} as ProfileNames };
function namesIn(from: string): ProfileNames {
  if (read.from !== from) read = { from, names: from ? (JSON.parse(from) as ProfileNames) : {} };
  return read.names;
}

const WORDS: Record<string, Word> = {
  header: "profileHeader", contact: "contactInfo", people: "profilePeople", org: "profileOrg", about: "aboutMe", other: "profileOther",
  title: "jobTitle", name_pronunciation: "namePronunciation",
};

/** A part's name among those given. */
export const partName = (t: Words, names: ProfileNames, part: string) => names[part]?.label || t(WORDS[part]!);

/** Whether search finds people by a field everyone has: their title until it is said otherwise. */
export const partSearched = (names: ProfileNames, part: string) => names[part]?.is_searchable ?? part === "title";
export const searchedNow = (part: string) => partSearched(namesIn(nameRulesNow().profileNames), part);

/** The parts' names, and the words in an empty field ("" for the screens' own). */
export function useProfileNames(t: Words) {
  const names = namesIn(useNameRules().profileNames);
  return { name: (part: string) => partName(t, names, part), hint: (part: string) => names[part]?.hint ?? "" };
}
