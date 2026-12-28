// Whether the reader is an administrator of the organization itself, or its
// owner, not of one workspace of it alone: who reads the whole organization's
// analytics, and who gathers, holds and reads its conversations. Each asked once,
// as something of theirs is first drawn.
import { useEffect, useState } from "react";

import { callMethod } from "./api";

// What answers whether they are (can_set), and what it said.
const admins = { method: "admin.frontline.get", known: null as boolean | null };
const owners = { method: "admin.logs.downloads.get", known: null as boolean | null };

function useStanding(as: typeof admins, asks: boolean): boolean | null {
  const [is, setIs] = useState(as.known);
  useEffect(() => {
    if (!asks || as.known !== null) return;
    void callMethod(as.method).then((answer) => {
      // quiet: the organization's pages aren't offered meanwhile, and the server says no to who may not.
      if (answer.ok) as.known = Boolean(answer.can_set);
      setIs(as.known ?? false);
    });
  }, [as, asks]);
  return asks ? is : false;
}

/** null until it is known; asked of one who looks after a workspace alone (asks). */
export const useOrgAdmin = (asks: boolean): boolean | null => useStanding(admins, asks);

/** The same of its owners — of an organization that never had another
 * workspace, that one's —, asked of who owns a workspace alone. */
export const useOrgOwner = (asks: boolean): boolean | null => useStanding(owners, asks);
