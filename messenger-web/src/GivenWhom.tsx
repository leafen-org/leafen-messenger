// Whom a canvas or a list is given to, in the window sharing it
// (GivenShare.tsx): each person and each channel with what they may do with it,
// changed or taken back there.
import type { Conversation } from "./Frame";
import { MarkOf } from "./channelMark";
import * as I from "./icons";
import { Namesake } from "./Namesake";
import { SelectField } from "./SelectField";
import { Avatar } from "./ui";
import { useWhoIsIn } from "./useMembers";
import { useContext, useMemo } from "react";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";

export type Level = "read" | "comment" | "write" | "owner";

type Kind = "canvas" | "list";

/** What someone may do with it, a select, ✓ by what is chosen: made its owner too (owner), or taken from them (away). */
export function LevelField(props: { t: Words; kind: Kind; value: string; onChange: (next: string) => void; owner?: boolean; away?: boolean }) {
  const { t } = props;
  return (
    <SelectField small label={t("accessLevel")} value={props.value} onChange={props.onChange} options={[
      { value: "write", label: t("mayEdit") },
      ...(props.kind === "canvas" ? [{ value: "comment", label: t("mayComment") }] : []),
      { value: "read", label: t("mayView") },
      ...(props.owner ? [{ value: "owner", label: t("ownerWord") }] : []),
      ...(props.away ? [{ value: "", label: t("takeAway") }] : []),
    ]} />
  );
}

export function GivenPersonRow(props: { t: Words; kind: Kind; id: string; name: string; me: string; access: string; mine: boolean; onChange: (next: string) => void }) {
  const { t, id, name } = props;
  return (
    <li>
      <Avatar name={name} size={36} id={id} />
      <strong>{id === props.me ? t("meMark", { name }) : name} <Namesake id={id} /></strong>
      {props.access === "owner" ? <small>{t("ownerWord")}</small> : <LevelField t={t} kind={props.kind} value={props.access} onChange={props.onChange} owner={props.mine} away />}
    </li>
  );
}

/** A channel it is given to: its name after its mark, over how many people are in it — its apps aside, as its head
 * counts them. One the reader may not see (no id) is a private channel. */
export function GivenChannelRow(props: { t: Words; kind: Kind; id?: string; name: string; members?: number; access: string; onChange: (next: string) => void }) {
  const { t, id, name, members } = props;
  const { users } = useContext(PeopleContext);
  const within = useWhoIsIn(useMemo(() => (id && members !== undefined ? ({ kind: "channel", id, name, members } as Conversation) : null), [id, name, members]));
  if (!id) return <li><span className="m-canvas-share-channel"><strong><I.Lock size={15} />{t("privateChannelMark")}</strong></span></li>;
  return (
    <li>
      <span className="m-canvas-share-channel">
        <strong><MarkOf id={id} size={15} />{name}</strong>
        {members !== undefined && <small>{t("memberCount", { count: members - within.filter((one) => users[one]?.is_bot).length })}</small>}
      </span>
      <LevelField t={t} kind={props.kind} value={props.access} onChange={props.onChange} away />
    </li>
  );
}
