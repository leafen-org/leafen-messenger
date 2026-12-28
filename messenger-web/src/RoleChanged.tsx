// Said to someone whose kind of account changed while the messenger is open —
// made a guest, or a member again —: what they are now, as channels of theirs
// go from the sidebar with it, and loading the page anew to go on as that.
import { useContext, useEffect, useRef, useState } from "react";

import { Confirm } from "./Confirm";
import { useGuest, type Guest } from "./guest";
import { useSignedInID } from "./kept";
import { PeopleContext } from "./usePeople";
import type { Word, Words } from "./words";

const NOW: Record<Guest, Word> = { "": "roleMember", many: "roleMultiGuest", one: "roleSingleGuest" };

export function RoleChanged({ t, workspace }: { t: Words; workspace: string }) {
  const guest = useGuest(), me = useSignedInID();
  const known = Boolean(useContext(PeopleContext).users[me]);
  const was = useRef<Guest | null>(null);
  const [now, setNow] = useState<Guest | null>(null);
  useEffect(() => {
    if (!known) return;
    if (was.current !== null && was.current !== guest) setNow(guest);
    was.current = guest;
  }, [known, guest]);
  if (now === null) return null;
  return (
    <Confirm t={t} title={t("roleChangedTitle")} help={t(now ? "roleChangedGuest" : "roleChangedMember", { workspace, role: t(NOW[now]) })} yes={t("roleChangedReload")} no={t("close")}
      onClose={() => setNow(null)} onYes={() => window.location.reload()} />
  );
}
