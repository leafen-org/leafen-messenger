// Who reacted, as the pointer rests on a reaction: the emoji large, and their
// names in the order they did, the reader among them — wherever a reaction is
// drawn (a message, a line of the messenger's own, a canvas, the search).
import { useContext, useEffect, useId } from "react";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import { emojiTitle } from "./emoji";
import { EmojiFace } from "./EmojiFace";
import { useCovered } from "./hidePeople";
import { useSignedInID } from "./kept";
import { broadcast } from "./liveBus";
import { listed, namesTogether } from "./namesSaid";
import { shownName } from "./quick";
import { RESTS_SHORT, TipBubble, useTip } from "./tip";
import { unseenName } from "./UserMention";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";

export type Reacted = { name: string; users: readonly string[] };

// The most named, the rest told by their number.
const NAMED = 50;

/** Who reacted, by name, and the sentence that says so of them; the reader alone has no name in it. */
export function useReactedBy(t: Words, me: string) {
  const { users } = useContext(PeopleContext);
  const covered = useCovered(me);
  const nameOf = (id: string) => (id === me ? t("you") : covered(id) ? t("hiddenPerson") : users[id] ? shownName(users[id]) : unseenName());
  return ({ name, users: by }: Reacted): { names: string; emoji: string; say: (at: { names: string; emoji: string }) => string } => {
    const emoji = `:${emojiTitle(name)}:`, more = by.length - NAMED;
    if (by.length === 1) return by[0] === me ? { names: "", emoji, say: (at) => t("reactedYou", { emoji: at.emoji }) } : { names: nameOf(by[0]!), emoji, say: (at) => t("reactedOne", at) };
    if (more > 0) return { names: listed(by.slice(0, NAMED).map(nameOf)), emoji, say: (at) => t("reactedMore", { ...at, count: more }) };
    return { names: namesTogether(by.map(nameOf)), emoji, say: (at) => t("reactedBy", { ...at, count: by.length }) };
  };
}

/** The tip over a reaction (tip.tsx useTip); more is what pressing it does besides. */
export function ReactedTip({ t, at, id, me, reaction, more }: { t: Words; at: HTMLElement; id: string; me: string; reaction: Reacted; more?: string }) {
  const { users } = useContext(PeopleContext);
  const { names, emoji, say } = useReactedBy(t, me)(reaction);
  const written = <span className="m-tip-name">{emoji}</span>;
  // Those not met on this screen yet are read, their names coming in as they are.
  const unmet = reaction.users.filter((one) => users[one] === undefined).join();
  useEffect(() => {
    if (unmet) broadcast({ type: "meet_people", users: unmet.split(",") });
  }, [unmet]);
  return (
    <TipBubble at={at} id={id}>
      <span className="m-tip-face"><EmojiFace name={reaction.name} /></span>
      {names ? sentencePlaces({ names: <strong dir="auto">{names}</strong>, emoji: written }, say) : <strong>{sentencePlaces({ names: "", emoji: written }, say)}</strong>}
      {more && <span className="m-tip-more">{more}</span>}
    </TipBubble>
  );
}

/** A reaction where it is only told of, on a card of the search: its emoji and how many it has, and who over it. */
export function ReactedMark({ t, reaction }: { t: Words; reaction: Reacted & { count: number } }) {
  const me = useSignedInID();
  const tip = useTip(RESTS_SHORT);
  const id = useId();
  return (
    <span className="m-search-mark" data-own-tip="" {...tip.on}>
      <EmojiFace name={reaction.name} />{reaction.count > 1 && ` ${reaction.count}`}
      {tip.at && <ReactedTip t={t} at={tip.at} id={id} me={me} reaction={reaction} />}
    </span>
  );
}
