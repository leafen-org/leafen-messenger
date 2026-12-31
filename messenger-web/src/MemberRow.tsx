// A person among those of a conversation, in its details: their photo, the name
// they are shown by and whether they are here, then their full name; at the
// line's end what it says of them there and may be done. Pressed anywhere but
// on that, it opens their profile, where it is asked to.
import { useContext, type ReactNode } from "react";

import { noted } from "./namesSaid";
import { toldApart } from "./peopleNames";
import { ExternalMark, PresenceMark } from "./Presence";
import { Avatar } from "./ui";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";

/** The full name of someone shown by another of theirs, and what tells them from another shown by
 * the same; the reader knows their own. */
export function FullName({ id, me }: { id: string; me: string }) {
  const profile = useContext(PeopleContext).users[id]?.profile;
  if (id === me) return null;
  const words = new Set([profile?.display_name && profile.real_name, toldApart(id)]);
  return <>{[...words].map((one) => one && <span key={one} className="m-full-name" dir="auto">{one}</span>)}</>;
}

export function MemberRow({ t, id, name, me, onOpen, children }: { t: Words; id: string; name: string; me: string; onOpen?: () => void; children?: ReactNode }) {
  const said = id === me ? noted(name, t("you")) : name;
  return (
    <div className={`m-member-row${onOpen ? " m-member-press" : ""}`}>
      <Avatar name={name} size={36} id={id} />
      <span className="m-member-name">
        <strong>{onOpen ? <button type="button" className="m-member-open" onClick={onOpen}>{said}</button> : said}</strong>
        <PresenceMark t={t} id={id} size={15} />
        <FullName id={id} me={me} />
      </span>
      <ExternalMark t={t} id={id} />
      {children}
    </div>
  );
}
