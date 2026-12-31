// Who is in some of the reader's workspaces, as those a channel is in or an
// administrator's page is of: the names known here are of everyone in any of
// theirs, and someone of another can't be picked there.
import { useCallback, useEffect, useState } from "react";

import { readEvery } from "./every";
import type { UserObject } from "./usersWire.generated";

/** Whether someone is in one of these workspaces now (teams, IDs of the reader's own; none for anyone). Until they are
 * read, and where they can't be, everyone is taken to be: the server says no to who isn't. */
export function useIsIn(teams?: string[]): (id: string) => boolean {
  const [read, setRead] = useState<{ of: string; ids: Set<string> } | null>(null);
  const of = teams?.join(",") ?? "";
  useEffect(() => {
    if (!of) return;
    let current = true;
    void Promise.all(of.split(",").map((team) => readEvery<UserObject>("users.list", "members", { team_id: team }))).then((answers) => {
      // One who left it is listed as gone.
      if (current && answers.every((answer) => answer.ok)) setRead({ of, ids: new Set(answers.flatMap((answer) => (answer.ok ? answer.items : [])).filter((one) => !one.deleted).map((one) => one.id)) });
    });
    return () => {
      current = false;
    };
  }, [of]);
  const ids = of && read?.of === of ? read.ids : null;
  return useCallback((id: string) => !ids || ids.has(id), [ids]);
}
