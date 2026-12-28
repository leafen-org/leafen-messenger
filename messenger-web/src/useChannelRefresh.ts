// A conversation (or person) read again alone for a change the live line
// told of — made, joined, left, a message in one not known yet — and put in
// place of what was known of it; a burst within a second reads each once.
// The whole workspace is read again only as the messenger opens and as the
// live line comes back after being down. Whatever is done to a conversation
// here is done again to an answer asked for before (channelChanges.ts).
import { useCallback, useRef, type Dispatch, type SetStateAction } from "react";

import { callMethod } from "./api";
import { keepBots } from "./botPeople";
import { channelChanges } from "./channelChanges";
import { keepOutsiders } from "./outsiders";
import { peopleChanges, withPeople } from "./peopleChanges";
import { keepMentionNames, shownName } from "./quick";
import { readPeopleByID } from "./readPeople";
import { readAt, readTo, type RawChannel } from "./raw";
import type { Gone } from "./workspace";

export function useChannelRefresh(o: {
  setChannels: Dispatch<SetStateAction<RawChannel[]>>;
  setNames: Dispatch<SetStateAction<Record<string, string>>>;
  setGone: Dispatch<SetStateAction<Gone>>;
  // Whether a person is known already (named).
  known: (user: string) => boolean;
}) {
  const channels = useRef(new Set<string>());
  const people = useRef(new Set<string>());
  const timer = useRef<number | undefined>(undefined);
  const later = useRef<(wait: number) => void>(() => undefined);

  // The one way the conversations change here; turn is the reading that told of it.
  const change = useCallback((how: (now: RawChannel[]) => RawChannel[], turn?: number) => {
    channelChanges.did(how, turn);
    o.setChannels(how);
  }, []);

  const run = useCallback(async () => {
    timer.current = undefined;
    const ids = [...channels.current];
    const users = [...people.current];
    channels.current.clear();
    people.current.clear();
    const reading = channelChanges.begin(), who = peopleChanges.begin();
    const [infos, persons] = await Promise.all([
      Promise.all(ids.map((channel) => callMethod("conversations.info", { channel, include_num_members: "true" }))),
      readPeopleByID(users),
    ]);
    // One no longer the reader's to see goes; one that couldn't be read
    // stays as it was and is read again in a while.
    const answered: RawChannel[] = [];
    const lost = new Set<string>();
    ids.forEach((id, index) => {
      const answer = infos[index];
      if (answer.ok) answered.push(answer.channel);
      else if (answer.error === "channel_not_found") lost.add(id);
      else channels.current.add(id);
    });
    const read = reading.end(answered).filter((channel) => answered.some((one) => one.id === channel.id));
    if (read.length > 0 || lost.size > 0) {
      change((now) => {
        const byID = new Map(read.map((channel) => [channel.id, channel]));
        const kept = now.filter((channel) => !lost.has(channel.id)).map((channel) => byID.get(channel.id) ?? channel);
        return [...kept, ...read.filter((channel) => !now.some((old) => old.id === channel.id))];
      }, reading.turn);
    }
    // Those met together read in one call; one the reader may not see (a
    // guest's — not in their conversations) is no one to read again.
    const asked = new Set(persons.read.map((user) => user.id));
    const named = who.end(persons.read).filter((user) => asked.has(user.id));
    persons.failed.forEach((id) => people.current.add(id));
    if (named.length > 0) {
      peopleChanges.did(withPeople(named), who.turn);
      keepMentionNames(named);
      keepOutsiders(named);
      keepBots(named);
      o.setNames((now) => ({ ...now, ...Object.fromEntries(named.map((user) => [user.id, shownName(user)])) }));
      o.setGone((now) => {
        const next = new Map(now);
        for (const user of named) {
          if (user.deleted || user.is_bot) next.set(user.id, user.is_bot ? "bot" : "left");
          else next.delete(user.id);
        }
        return next;
      });
    }
    if (channels.current.size > 0 || people.current.size > 0) later.current(3000);
  }, []);
  later.current = (wait: number) => {
    if (timer.current === undefined) timer.current = window.setTimeout(() => void run(), wait);
  };

  /** A conversation, a person, or both to read again soon. */
  const touch = useCallback((channel?: string, user?: string) => {
    if (channel) channels.current.add(channel);
    if (user && !o.known(user)) people.current.add(user);
    if (channels.current.size > 0 || people.current.size > 0) later.current(1000);
  }, []);

  /** A change the live line said in full (a new name, archived), made here without reading. */
  const patch = useCallback((id: string, how: (channel: RawChannel) => RawChannel) => {
    change((now) => now.map((channel) => (channel.id === id ? how(channel) : channel)));
  }, []);

  /** One drawn before it is read, the reader in it by now; what puts it back as it was. */
  const draw = useCallback((channel: RawChannel) => {
    const within = (now: RawChannel[], is_member: boolean) => now.map((one) => (one.id === channel.id ? { ...one, is_member } : one));
    const drawn = (now: RawChannel[]) => (now.some((one) => one.id === channel.id) ? within(now, true) : [...now, channel]);
    let before: RawChannel | undefined;
    channelChanges.did(drawn);
    o.setChannels((now) => {
      before = now.find((one) => one.id === channel.id);
      return drawn(now);
    });
    return () => change((now) => (before ? within(now, before.is_member) : now.filter((one) => one.id !== channel.id)));
  }, []);

  /** Where the reader read one to, or that they read every one (""): each to the newest it had then, not to one that
   * came to it after, which an answer asked for before may tell of. */
  const read = useCallback((id: string, ts?: string) => {
    if (id) return change((now) => readAt(now, id, ts));
    let ends: Map<string, string | undefined> | undefined;
    channelChanges.did((now) => readTo(now, ends));
    o.setChannels((now) => {
      ends = new Map(now.map((one) => [one.id, one.latest_ts]));
      return readAt(now, "");
    });
  }, []);

  return { touch, patch, draw, read, change };
}
