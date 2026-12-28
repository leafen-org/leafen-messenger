// A user group's name in a message: its handle as a chip — highlighted for
// those in it — that opens the group beside.
import { useEffect } from "react";

import { broadcast } from "./liveBus";
import { handleOf, inGroup, seekUsergroup, useUsergroups } from "./usergroups";

export function GroupMention({ id, kept, me }: { id: string; kept?: string; me: string }) {
  const known = Boolean(useUsergroups()[id]);
  useEffect(() => {
    if (!known) seekUsergroup(id);
  }, [id, known]);
  return (
    <button
      type="button" dir="auto"
      data-mention={id}
      className={`m-mention m-mention-button${inGroup(id, me) ? " m-mention-me" : ""}`}
      onClick={(event) => {
        event.stopPropagation();
        broadcast({ type: "open_usergroup", usergroup: id });
      }}
    >
      @{handleOf(id, kept)}
    </button>
  );
}
