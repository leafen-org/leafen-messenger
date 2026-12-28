// Whom words written in a conversation may call on with "@": the reader's own
// organization's people, and of another's those in that conversation alone.
// The sidebar's people have one of another organization only with a direct
// message of theirs (sidebar.ts), which says nothing of who is here.
import { createContext, useContext, useEffect, useMemo, useState } from "react";

import { callMethod, list } from "./api";
import { withOutsiders } from "./askShare";
import type { Conversation, Person } from "./Frame";
import { useLive } from "./liveBus";
import { shownName } from "./quick";
import { PeopleContext } from "./usePeople";

/** The conversation what stands within is of: its messages, their edits, a canvas or a list in it and their comments. */
export const CalledIn = createContext<Conversation | null>(null);

/** Where words go, as much as says who is there. */
type Where = { kind: "channel"; id: string } | { kind: "dm"; person: { id: string } } | { kind: "group"; people: { id: string }[] };

// A conversation's people as they are being read: every box in it asks once.
const reading = new Map<string, Promise<string[] | null>>();
const READ_AGAIN = 5000;

function readThere(channel: string): Promise<string[] | null> {
  const now = reading.get(channel);
  if (now) return now;
  const read = callMethod("conversations.members", { channel }).then((answer) => list<string>(answer, "members") ?? null);
  reading.set(channel, read);
  void read.finally(() => reading.delete(channel));
  return read;
}

/** Who is in a channel, read as it is shown and again as someone comes or goes; nobody for "". */
function useThere(channel: string): string[] {
  const [there, setThere] = useState<{ channel: string; ids: string[] }>({ channel: "", ids: [] });
  const [turn, setTurn] = useState(0);
  useEffect(() => {
    if (!channel) return;
    let again = 0, alive = true;
    void readThere(channel).then((ids) => {
      if (!alive) return;
      if (ids) setThere({ channel, ids });
      else again = window.setTimeout(() => setTurn((now) => now + 1), READ_AGAIN);
    });
    return () => {
      alive = false;
      window.clearTimeout(again);
    };
  }, [channel, turn]);
  useLive((event) => {
    if (channel && event.channel === channel && (event.type === "member_joined_channel" || event.type === "member_left_channel")) setTurn((now) => now + 1);
  });
  return there.channel === channel ? there.ids : [];
}

/** Of some people, those words may call on where they go: in the conversation they stand in (CalledIn) unless said, and
 * nobody of another organization in none yet (null). Where that isn't known — a canvas on a page of its own — as given. */
export function useCallable(people: Person[], said?: Where | null): Person[] {
  const { users } = useContext(PeopleContext);
  const within = useContext(CalledIn);
  const at = said === undefined ? within : said;
  const read = useThere(at?.kind === "channel" && withOutsiders(at.id) ? at.id : "");
  const there = (at?.kind === "dm" ? [at.person.id] : at?.kind === "group" ? at.people.map((one) => one.id) : read).filter((id) => users[id]?.is_external && !users[id].deleted).join(",");
  const known = at !== null || said === null;
  return useMemo(() => {
    if (!known) return people;
    const outside = new Set(there ? there.split(",") : []);
    const kept = people.filter((one) => !users[one.id]?.is_external || outside.has(one.id));
    for (const one of kept) outside.delete(one.id);
    return [...kept, ...[...outside].map((id) => ({ id, name: shownName(users[id]!) }))];
  }, [people, users, there, known]);
}
