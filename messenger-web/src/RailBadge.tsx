// What waits in a tab of the rail, over its icon: how many, or a dot where
// something only does (Home's, or icons shown alone). What calls on the reader
// is in the theme's badge color; people who wrote and to-dos that are due are
// quiet, in the rail's own gray, for they are on the activity too, or can wait.
import { useEffect, useRef, useState } from "react";

import { useLive } from "./liveBus";
import type { RailTab } from "./railTabs";
import type { Words } from "./words";

const QUIET: readonly RailTab[] = ["dms", "todos"];

/** What a tab is called with what waits in it said after its name — how many, or that something does —, for a screen
 * reader: its badge, drawn before the name, is for the eyes alone. */
export const tabSaid = (t: Words, name: string, count?: number, tab?: RailTab) =>
  !count ? name : count < 0 ? t("railWaits", { tab: name }) : t(tab === "todos" ? "railDue" : "railUnread", { tab: name, count });

export function RailBadge({ tab, count, dot = false }: { tab?: RailTab; count?: number; dot?: boolean }) {
  if (!count) return null;
  const only = dot || count < 0;
  return <span aria-hidden="true" className={`m-rail-badge${only ? " m-rail-dot" : ""}${tab && QUIET.includes(tab) ? " m-rail-quiet" : ""}`}>{only ? "" : count > 99 ? "99+" : count}</span>;
}

/** What tabs hold together: someone who wrote is on the activity too, and counted there. */
export const waitingIn = (tabs: { tab: RailTab; count?: number }[]) => tabs.reduce((sum, one) => sum + (one.tab === "dms" ? 0 : Math.max(0, one.count ?? 0)), 0);

const CHEERS = 3000;

/** The emoji somebody just put on a message of the reader's, for a moment: the activity's bell turns to it. */
export function useCheer(me: string | undefined): { name: string; at: number } | undefined {
  const [cheer, setCheer] = useState<{ name: string; at: number }>();
  const over = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => () => clearTimeout(over.current), []);
  useLive((event) => {
    if (event.type !== "reaction_added" || !me || event.item_user !== me || event.user === me || typeof event.reaction !== "string") return;
    clearTimeout(over.current);
    setCheer({ name: event.reaction, at: Date.now() });
    over.current = setTimeout(() => setCheer(undefined), CHEERS);
  });
  return cheer;
}
