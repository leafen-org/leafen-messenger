// What an app's scopes let it view and do, each in its own words in its group
// (scopeGroups.ts), and the line a group of them opens from: on the page that
// asks for them (AllowPage.tsx) and in the app's own conversation (AppHome.tsx).
import { useState } from "react";

import * as I from "../icons";
import { listed } from "../namesSaid";
import { isWord, type Words } from "../words";
import type { AppAdministers } from "../appsWire.generated";
import { BOT_GROUPS, YOU_GROUPS, type ScopeGroup } from "./scopeGroups";

export type Scoped = {
  app: { name: string };
  bot_scopes: string[];
  user_scopes: string[];
  bot_name?: string;
  unfurl_domains?: string[] | null;
  // What it asks to administer, said apart (Administers.tsx) where someone's yes is asked.
  administers?: AppAdministers;
};

/** The sentences of what an app asks, by group: a person's first, then its bot's; one asking
 * anything of a person is told who they are too (identify). A scope with no words of its own shows
 * by its name. An administrator's are said apart where a yes is asked, but for what one tells it of
 * whatever the yes. */
export function grouped(t: Words, asked: Scoped): Map<ScopeGroup, string[]> {
  const fill = { app: asked.app.name, bot: asked.bot_name || asked.app.name, domains: listed(asked.unfurl_domains ?? []) };
  const groups = new Map<ScopeGroup, string[]>();
  const add = (group: ScopeGroup, words: string) => groups.set(group, [...(groups.get(group) ?? []), words.replace(/ {2,}/g, " ")]);
  const apart = new Set([...(asked.administers?.scopes ?? []), ...(asked.administers?.nothing ?? [])]);
  for (const scope of asked.administers?.heard ?? []) add("wc", t(scope === "admin.apps:read" ? "appHearsAppRequests" : "appHearsInviteRequests"));
  const you = asked.user_scopes.length > 0 && !asked.user_scopes.includes("identify") ? [...asked.user_scopes, "identify"] : asked.user_scopes;
  for (const [scopes, owned, prefix] of [[you, YOU_GROUPS, "scopeYou_"], [asked.bot_scopes, BOT_GROUPS, "scopeBot_"]] as const) {
    for (const scope of scopes) {
      if (scope === "incoming-webhook" || apart.has(scope)) continue;
      const word = `${prefix}${scope}`;
      add(owned[scope] ?? (prefix === "scopeYou_" ? "ua" : "ca"), isWord(word) ? t(word, fill) : scope);
    }
  }
  return groups;
}

/** A line that opens to the sentences under it. */
export function ScopeFold({ icon: Icon, words, rows }: { icon: typeof I.Person; words: string; rows: string[] }) {
  const [open, setOpen] = useState(false);
  return (
    <div className="m-allow-group">
      <button type="button" aria-expanded={open} onClick={() => setOpen(!open)}>
        <Icon size={16} /><span>{words}</span><I.CaretRight size={12} filled />
      </button>
      {open && (
        <ul>
          {rows.map((row) => <li key={row}><input type="checkbox" checked disabled aria-label={row} /><span>{row}</span></li>)}
        </ul>
      )}
    </div>
  );
}
