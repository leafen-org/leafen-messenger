// The head of a message written away from its conversation — a new message, a
// scheduled one being edited —: when what is written was kept, beside the
// title, and at the end of the line that says whom it goes to what the
// conversation's own header has for it: its huddle, the search in it, its people.
import { useContext, useEffect, useState } from "react";

import { useChannelRules } from "./channelRules";
import { membersLabel, searchIn } from "./ConversationHeader";
import type { Conversation, Person } from "./Frame";
import { useFrontline } from "./guest";
import { HuddleHead } from "./huddle/HuddleBits";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { inOrder } from "./MenuParts";
import { HEADER } from "./menuOrder";
import { clockShape } from "./myPrefs";
import { useNarrow } from "./phone";
import { useArchived } from "./threadShut";
import { IconButton } from "./ui";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";

const MINUTE = 60_000;

/** When it was kept (in milliseconds; 0 for not): just now, its time today, "어제", else its day. */
export function SavedWhen({ t, language, at }: { t: Words; language: string; at: number }) {
  const [, again] = useState(0);
  useEffect(() => {
    const left = at + MINUTE - Date.now();
    if (left <= 0) return;
    const timer = window.setTimeout(() => again((times) => times + 1), left);
    return () => window.clearTimeout(timer);
  }, [at]);
  if (!at) return null;
  return <span className="m-saved-when">{Date.now() - at < MINUTE ? t("savedJustNow") : t("savedWhen", { when: whenOf(t, language, new Date(at)) })}</span>;
}

function whenOf(t: Words, language: string, at: Date): string {
  const now = new Date();
  const yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
  if (at.toDateString() === now.toDateString()) return new Intl.DateTimeFormat(language, clockShape()).format(at);
  if (at.toDateString() === yesterday.toDateString()) return t("yesterday");
  return new Intl.DateTimeFormat(language, { month: "long", day: "numeric" }).format(at);
}

/** What the conversation's header has for it. inside: who is in a channel. */
export function ToEnd(props: { t: Words; current: Conversation; me: Person | null; names: Record<string, string>; inside: string[]; onCopy?: (text: string, said: string) => void }) {
  const { t, current, inside } = props;
  const { users } = useContext(PeopleContext);
  const { mayPost } = useChannelRules(current.id);
  const archived = useArchived(current);
  const frontline = useFrontline();
  const phone = useNarrow();
  const outside = current.kind === "channel" && current.member === false;
  const alone = current.kind === "dm" && (Boolean(current.person.bot) || current.person.id === props.me?.id);
  const apps = inside.filter((id) => users[id]?.is_bot);
  return (
    <div className="m-header-end">
      {inOrder(HEADER, {
        huddle: !archived && !alone && <HuddleHead key={current.id} t={t} channel={current.id} begins={outside ? !frontline : mayPost} onCopy={props.onCopy} />,
        search: !phone && <IconButton label={t("searchInChannel")} onClick={() => broadcast({ type: "open_search", words: searchIn(current) })}><I.Search size={18} /></IconButton>,
        notify: null,
        members: current.kind !== "dm" && !archived && !phone && (
          <button type="button" className="m-members" aria-label={membersLabel(t, current, inside, props.me, props.names, apps)}
            onClick={() => broadcast({ type: "open_details", conversation: current, tab: "members" })}>
            <I.Person size={16} />
            {current.kind === "channel" ? current.members - apps.length : current.people.length + 1}
          </button>
        ),
        apps: null,
        more: null,
      })}
    </div>
  );
}
