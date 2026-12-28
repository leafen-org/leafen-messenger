// "게스트" after a guest's name, in the sidebar's direct messages.
import { useContext } from "react";

import { PeopleContext } from "./usePeople";
import type { Words } from "./words";

export function GuestTag({ t, id }: { t: Words; id: string }) {
  const person = useContext(PeopleContext).users[id];
  if (!person || person.deleted || (!person.is_restricted && !person.is_ultra_restricted)) return null;
  return <span style={{ opacity: 0.6 }}> {t("roleGuest")}</span>;
}
