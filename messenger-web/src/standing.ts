// What the reader is in one of their workspaces: a role given in one is the one
// they have there, and may be another in the next.
import { useCallback, useEffect, useRef, useState } from "react";

import { callMethod } from "./api";
import { useLive } from "./liveBus";
import { HOME, useRules } from "./workspaceRules";

export type Standing = { is_admin?: boolean; is_owner?: boolean };

/** The reader (me) as a workspace has them: theirs in their own (home), which
 * is read already (self), else asked of the one named — undefined until it is
 * known. */
export function useStanding(me: string, place: string, home: string, self?: Standing): Standing | undefined {
  const [there, setThere] = useState<{ place: string; standing: Standing } | null>(null);
  const theirs = useRef(self);
  theirs.current = self;
  const away = Boolean(me && place && place !== home);
  const read = useCallback(async (still: () => boolean) => {
    const answer = await callMethod("users.info", { user: me, team_id: place });
    if (!still()) return;
    if (answer.ok) return setThere({ place, standing: answer.user });
    // quiet: they stay as they were known, else as in their own; the server answers each call by what they are.
    setThere((now) => (now?.place === place ? now : { place, standing: theirs.current ?? {} }));
  }, [me, place]);
  useEffect(() => {
    if (!away) return;
    let current = true;
    void read(() => current);
    return () => {
      current = false;
    };
  }, [away, read]);
  useLive((event) => {
    if (away && event.type === "user_change" && (event.user as { id?: string } | undefined)?.id === me) void read(() => true);
  });
  return away ? (there?.place === place ? there.standing : undefined) : self;
}

/** Whether the reader looks after a workspace's apps: said among the rules of
 * their own (home), asked of another — undefined until it is known. */
export function useApprovesApps(place: string, home: string): boolean | undefined {
  const { approvesApps } = useRules(HOME);
  const [there, setThere] = useState<{ place: string; approves: boolean } | null>(null);
  const away = place !== home;
  useEffect(() => {
    if (!away) return;
    let current = true;
    // quiet: one that can't say is taken to have others for it; the server answers each call by what they are.
    void callMethod("team.prefs.get", { team_id: place }).then((answer) => current && setThere({ place, approves: answer.ok && answer.prefs.approves_apps }));
    return () => {
      current = false;
    };
  }, [away, place]);
  return away ? (there?.place === place ? there.approves : undefined) : approvesApps;
}
