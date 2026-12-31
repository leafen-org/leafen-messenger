// Whom the admin pages offer to pick for a workspace: its own people. The names
// known here are of everyone in any of the reader's workspaces, and of those of
// other organizations met in shared channels.
import { useMemo } from "react";

import { isOutsider } from "../outsiders";
import { useIsIn } from "../peopleIn";
import type { Choice } from "../PeoplePicker";
import type { AdminShared } from "./AdminPage";

/** Those of the people known who are in the workspace the pages are of. */
export function usePeopleHere({ people, place, theirs }: Pick<AdminShared, "people" | "place" | "theirs">): Choice[] {
  return usePeopleOf(people, theirs.length > 1 ? [place] : undefined);
}

/** Those of the people known who are in some workspaces of the reader's (none for any of theirs). */
export function usePeopleOf(people: Choice[], teams?: string[]): Choice[] {
  const isIn = useIsIn(teams);
  return useMemo(() => people.filter((one) => !isOutsider(one.id) && isIn(one.id)), [people, isIn]);
}
