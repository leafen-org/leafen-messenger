// Whose an email address is. Where the workspace doesn't show its people's, the
// screens don't have them: someone is found by the whole of theirs, which the
// server is asked, and by no part of it.
import { useEffect, useState } from "react";

import { callMethod } from "./api";

const PAUSE_MS = 150;

/** The ID of whoever has an address, once typing it pauses; "" for no one, undefined while it is asked. */
export function useWhoHas(email: string): string | undefined {
  const [found, setFound] = useState({ email: "", id: "" });
  useEffect(() => {
    if (!email) return;
    let current = true;
    const soon = window.setTimeout(() => {
      // quiet: one not found is invited by the address, as anyone new is.
      void callMethod("users.lookupByEmail", { email }).then((answer) => current && setFound({ email, id: answer.ok ? answer.user.id : "" }));
    }, PAUSE_MS);
    return () => {
      current = false;
      window.clearTimeout(soon);
    };
  }, [email]);
  return found.email === email ? found.id : undefined;
}
