// What the reader is in the organization itself, not in one workspace of it
// alone: an administrator of it reads the whole organization's analytics and who
// looks after it, an owner of it gathers, holds and reads its conversations and
// says who looks after it, and its primary owner hands it on. Asked once, as
// something of theirs is first drawn, and again as they are made something else.
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import { useLive } from "./liveBus";
import type { OrgStandingAnswer as OrgStanding } from "./adminMembersWire.generated";

const NOTHING: OrgStanding = { enterprise_id: "", is_admin: false, is_owner: false, role: "", several: false, can_transfer: false };

let known: OrgStanding | null = null;
let turn = 0;
let reading = false;
const shown = new Set<(now: OrgStanding) => void>();

async function ask() {
  const mine = ++turn;
  reading = true;
  const answer = await callMethod("admin.organization.standing");
  // Changed again meanwhile: a later answer says it.
  if (mine !== turn) return;
  reading = false;
  // quiet: the organization's pages aren't offered meanwhile, and the server says no to who may not.
  if (answer.ok) known = answer;
  shown.forEach((show) => show(known ?? NOTHING));
}

/** null until it is known; asked of one who looks after a workspace alone (asks). */
export function useOrgStanding(asks: boolean): OrgStanding | null {
  const [now, setNow] = useState(known);
  useEffect(() => {
    if (!asks) return;
    shown.add(setNow);
    if (known) setNow(known);
    else if (!reading) void ask();
    return () => void shown.delete(setNow);
  }, [asks]);
  return asks ? now : NOTHING;
}

/** Asks again as the reader, or the organization's workspaces, change: mounted
 * once, in the client itself. */
export function useOrgStandingKept() {
  useLive((event) => {
    if (event.type === "workspace_changed" && (known || reading)) void ask();
  });
}

export const useOrgAdmin = (asks: boolean): boolean | null => useOrgStanding(asks)?.is_admin ?? null;

/** Whether what an organization's owners alone look after is indeed theirs, and not a workspace's owners', as of an
 * organization that never had another: as the server refuses it to one who owns neither (asks); null until it has. */
export function useOrgOwnersOwn(place: string, asks: boolean): boolean | null {
  const [is, setIs] = useState<boolean | null>(null);
  useEffect(() => {
    if (!asks) return;
    let current = true;
    void callMethod("admin.barriers.list", { team_id: place }).then((answer) => current && setIs(!answer.ok && answer.error === "not_an_org_owner"));
    return () => {
      current = false;
    };
  }, [place, asks]);
  return asks ? is : false;
}
