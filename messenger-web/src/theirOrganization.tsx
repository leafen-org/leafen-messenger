// Which organization someone of another is of: its name, on their profile and
// beside theirs in the lists people are called on from.
import { useContext, useEffect, useState } from "react";

import { callMethod } from "./api";
import { ExternalMark } from "./Presence";
import { PeopleContext, type User } from "./usePeople";
import type { Words } from "./words";

// Asked of once for all of an organization that a list shows at a time.
const asked = new Map<string, Promise<string>>();

function organizationNamed(team: string): Promise<string> {
  const waits = asked.get(team);
  if (waits) return waits;
  const asks = callMethod("team.info", { team })
    .then((answer) => (answer.ok ? (answer.team as { name?: string } | undefined)?.name : "") ?? "")
    .finally(() => asked.delete(team));
  asked.set(team, asks);
  return asks;
}

/** The name of the organization someone of another is of, as team.info
 * names it by their team; "" for one's own, or none known. */
export function useTheirOrganization(user: User | undefined): string {
  const [name, setName] = useState("");
  const team = user?.is_external ? user.team_id ?? "" : "";
  useEffect(() => {
    setName("");
    if (!team) return;
    let shown = true;
    void organizationNamed(team).then((found) => {
      if (shown) setName(found);
    });
    return () => {
      shown = false;
    };
  }, [team]);
  return name;
}

/** "External" and the organization's name, after the name of someone of
 * another; nothing for one's own. */
export function OfAnother({ t, id }: { t: Words; id: string }) {
  const name = useTheirOrganization(useContext(PeopleContext).users[id]);
  return (
    <>
      <ExternalMark t={t} id={id} />
      {name && <span className="m-suggest-about">{name}</span>}
    </>
  );
}
