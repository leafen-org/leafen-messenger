// Someone of another organization as their own server says they are now: what
// it lets out — their title, status, local time and Do Not Disturb, or only
// their name and photo — is asked again as their card or profile opens, and
// told (user_change, dnd_updated_user) as it changes there.
import { useEffect } from "react";

import { callMethod } from "./api";
import { broadcast } from "./liveBus";
import type { User } from "./usePeople";

export function useOutsiderNow(user?: User) {
  const id = user?.is_external && !user.deleted ? user.id : "";
  useEffect(() => {
    if (!id) return;
    void callMethod("users.info", { user: id }).then((answer) => {
      // quiet: they are shown as last told.
      if (answer.ok) broadcast({ type: "user_change", user: answer.user });
    });
  }, [id]);
}

/** Whether where someone is is known: of another organization's, only as theirs lets it out. */
export const zoneKnown = (user?: Pick<User, "is_external" | "tz">) => !user?.is_external || Boolean(user.tz);
