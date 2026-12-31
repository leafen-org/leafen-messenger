// How the screens call people — by the workspace before the reader, or as the
// reader chose —, and the reactions one press on a message gives.
import { useMemo } from "react";

import { frequentlyUsed } from "./emoji";
import { prefNow, useMyPref } from "./myPrefs";
import { keepNames } from "./peopleNames";
import { rulesOf, useRules, type Where } from "./workspaceRules";

type Named = { id: string; name?: string; real_name?: string; is_bot?: boolean };

/** A person's name as the workspace shows an author's, or a mention's; an
 * app's bot by its display name (its real name)— its name is the username its answers give. */
export function shownName(user: Named, mention = false): string {
  if (user.is_bot) return user.real_name || user.name || user.id;
  // The reader's own choice (환경설정 › 메시지 및 미디어 › 이름) over the workspace's.
  const own = prefNow(mention ? "names_mention" : "names_author");
  const real = own === "real" ? true : own === "display" ? false : mention ? rulesOf().realNamesInMentions : rulesOf().realNames;
  return (real ? user.real_name || user.name : user.name || user.real_name) || user.id;
}

// Mentions' names, kept as people are read, for when they show otherwise
// than authors' do.
let mentionNames: Record<string, string> = {};
export function keepMentionNames(people: Named[]) {
  keepNames(people);
  mentionNames = { ...mentionNames, ...Object.fromEntries(people.map((user) => [user.id, shownName(user, true)])) };
}

/** The names a mention shows: the authors' (names), or the mentions' own
 * where the workspace shows them otherwise. */
export function useMentionNames(names: Record<string, string>): Record<string, string> {
  const rules = useRules();
  const author = useMyPref("names_author"), mention = useMyPref("names_mention");
  const alike = rules.realNames === rules.realNamesInMentions && author === mention;
  return useMemo(() => (alike ? names : { ...names, ...mentionNames }), [names, alike, rules.realNamesInMentions, mention]);
}

/** The three a press on a message gives the reader: their most used, the
 * three they chose, else those of the workspace it stands in (환경설정 › 메시지 및 미디어). */
export function useQuick(where?: Where): string[] {
  const workspace = useRules(where).quick;
  const mode = useMyPref("quick_reactions_mode");
  const mine = useMyPref("quick_reactions_mine");
  return useMemo(() => {
    if (mode === "frequent") return frequentlyUsed().slice(0, 3).map((one) => one.name);
    const chosen = (mine ?? "").split(",").filter(Boolean);
    return chosen.length === 3 ? chosen : workspace.split(",");
  }, [mode, mine, workspace]);
}
