// People of other organizations connected with this one, for a window that
// invites them into a channel by name: those met in what is shared, while
// their organization is connected still — one known only through a third, or
// of an organization cut off since, can be sent nothing.
import { useContext, useEffect, useMemo, useState } from "react";

import { callMethod } from "./api";
import { shownName } from "./quick";
import { PeopleContext, type User } from "./usePeople";

export type ConnectedPerson = { id: string; name: string; team: string; org: string };

const met = (user: User): user is User & { team_id: string } => Boolean(user.is_external && !user.deleted && !user.is_bot && user.team_id);

/** Them, by name, each with their organization's; nobody while `on` is false. */
export function useConnectedPeople(on: boolean): ConnectedPerson[] {
  const { users } = useContext(PeopleContext);
  const teams = on ? [...new Set(Object.values(users).filter(met).map((user) => user.team_id))].sort().join(",") : "";
  // The organizations connected now, by ID: team.info names no other.
  const [orgs, setOrgs] = useState<Record<string, string>>({});
  useEffect(() => {
    if (!teams) return;
    let alive = true;
    void Promise.all(teams.split(",").map(async (team) => {
      const answer = await callMethod("team.info", { team });
      const found = answer.ok ? (answer.team as { name?: string; is_external?: boolean } | undefined) : undefined;
      return found?.is_external ? [[team, found.name ?? ""]] : [];
    })).then((named) => {
      if (alive) setOrgs(Object.fromEntries(named.flat()));
    });
    return () => {
      alive = false;
    };
  }, [teams]);
  return useMemo(
    () => (on ? Object.values(users).filter(met).filter((user) => user.team_id in orgs).map((user) => ({ id: user.id, name: shownName(user), team: user.team_id, org: orgs[user.team_id]! }))
      .sort((one, other) => one.name.localeCompare(other.name)) : []),
    [on, users, orgs],
  );
}
