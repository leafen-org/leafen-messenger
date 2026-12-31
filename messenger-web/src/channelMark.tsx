// What stands before a channel's name wherever it is named: a lock for a
// private channel, "#" for the rest — the header, the box's words, the
// messenger's own lines, the windows that name it —, and, where the mark is
// drawn, one shared with another organization its own. Which channels are
// private and which shared is kept by their IDs as the workspace is read
// (channelNames.ts), so one made private or public, shared or no more is
// marked anew everywhere at once, the lines already in it too.
import type { ReactNode } from "react";

import { channelFixedNow, channelLockedNow, isDirect, useAlikePlace, useChannelLocked, useChannelShared } from "./channelNames";
import * as I from "./icons";
import { followed } from "./particles";
import { words, type Words } from "./words";
import "./channelMark.css";

export { useChannelLocked };

/** Where a channel's name goes in the words that name it: t(word, { channel: AT }). */
export const AT = "\u0000";

/** How words mark a channel: "said" where the language puts "#" before its
 * name, "always" where the screen puts it (the words have none), "none"
 * where no mark is (an agent's code channel). */
export type Marking = "said" | "always" | "none";

// The "#" a language puts before the name, with the space after it a window keeps.
const HASH = /#+\s*$/;

/** The mark itself, as an icon: a shared channel's, a lock for a private one,
 * else "#"; among words, a lock a screen reader says ("private channel"). */
export function ChannelMark({ locked, shared, size, said }: { locked?: boolean; shared?: boolean; size: number; said?: boolean }) {
  if (shared) return <I.External size={size} />;
  return locked ? <I.Lock size={size} label={said ? words()("privateChannelMark") : undefined} /> : <I.Hash size={size} />;
}

/** The mark of a channel known by its ID, drawn again as it is made private
 * or public, or shared: as the workspace's reading has it, else as the caller
 * knows it (known: private). */
export function MarkOf({ id, size, known, shared, said }: { id: string; size: number; known?: boolean; shared?: boolean; said?: boolean }) {
  return <ChannelMark locked={useChannelLocked(id, known)} shared={useChannelShared(id, shared)} size={size} said={said} />;
}

/** After a channel's name in a list, the workspace it is of where another the reader is in has the same name. */
export function AlikePlace({ id }: { id: string }) {
  const place = useAlikePlace(id);
  return place ? <span className="m-alike-place">{place}</span> : null;
}

/** The mark of any conversation known by its ID: who it is with for a direct or group direct message, a channel's own (MarkOf) for the rest. */
export function ConversationMark(o: Parameters<typeof MarkOf>[0]) {
  if (!isDirect(o.id)) return <MarkOf {...o} />;
  return o.id.startsWith("G") ? <I.People size={o.size} /> : <I.Person size={o.size} />;
}

/**
 * Words that name a channel — said with AT where its name goes —, drawn: a public channel's "#name"
 * as the words have it, a private one's name with a lock in the "#"'s place. bold sets mark and
 * name apart, as a band does; hashIcon draws a public channel's "#" as an icon, as a window's first
 * line does; archived draws the archive's mark in either's place, a private one's filled. A "#" the
 * language puts there is taken for the mark, so a translation that has one never shows two.
 */
export function ChannelWords(o: { said: string; name: string; locked?: boolean; archived?: boolean; marking?: Marking; size?: number; bold?: boolean; hashIcon?: boolean }): ReactNode {
  const parts = o.said.split(AT);
  if (parts.length < 2) return o.said;
  const size = o.size ?? 13;
  const drawn: ReactNode[] = [];
  parts.forEach((part, at) => {
    if (at) part = followed(part, o.name);
    if (at === parts.length - 1) return void drawn.push(part);
    const hash = HASH.exec(part)?.[0];
    drawn.push(hash ? part.slice(0, -hash.length) : part);
    const marked = o.marking === "none" ? "" : hash || o.marking === "always" ? (hash ?? "#") : "";
    const mark = !marked ? null
      : o.archived ? <I.Archive size={size} filled={o.locked} label={words()("adminChArchived")} />
      : o.locked ? <ChannelMark locked size={size} said /> : o.hashIcon ? <ChannelMark size={size} /> : marked;
    const named = (
      <span key={at} dir="auto" className={mark && typeof mark !== "string" ? "m-channel-named" : undefined}>
        {mark}
        {o.name}
      </span>
    );
    drawn.push(o.bold ? <strong key={at}>{named}</strong> : named);
  });
  return <>{drawn}</>;
}

/** Words that name a channel known by its ID (ChannelWords), its mark as
 * the workspace's reading has it, else as the caller knows it. */
export function ChannelWordsOf(o: Omit<Parameters<typeof ChannelWords>[0], "locked"> & { id: string; known?: boolean }) {
  return ChannelWords({ ...o, locked: useChannelLocked(o.id, o.known) });
}

/** The same words as plain text, for a label or a box's words: a public
 * channel's "#name", a private one's name alone (as a label says it). */
export function channelText(said: string, name: string, locked?: boolean, marking: Marking = "said"): string {
  return said.split(AT).reduce((text, part, at, parts) => {
    if (at) part = followed(part, name);
    if (at === parts.length - 1) return text + part;
    const hash = HASH.exec(part)?.[0];
    const before = hash ? part.slice(0, -hash.length) : part;
    const mark = locked || marking === "none" ? "" : hash || marking === "always" ? (hash ?? "#") : "";
    return text + before + mark + name;
  }, "");
}

/** The same of a channel known by its ID, as the workspace's last reading has it. */
export const channelTextOf = (id: string, said: string, name: string, known?: boolean): string => channelText(said, name, known || channelLockedNow(id));

/** A channel in a list to choose one from: "#name", or a private one's name beside its lock (is_private: known by the caller). */
export const channelChoice = ({ id, name, is_private: known }: { id: string; name: string; is_private?: boolean }): { id: string; name: string; icon?: ReactNode } =>
  known || channelLockedNow(id) ? { id, name, icon: <ChannelMark locked size={14} said /> } : { id, name: `#${name}` };

/** The same of one picked for someone to come into: one another organization shares that lets nobody more in says so, and isn't picked. */
export const joinChoice = (t: Words, one: Parameters<typeof channelChoice>[0]): ReturnType<typeof channelChoice> & { shut?: string } =>
  channelFixedNow(one.id) ? { ...channelChoice(one), shut: t("nobodyMoreHere") } : channelChoice(one);

/** A private channel's box words, its lock among them where the language
 * puts it: over the empty box after it, where the box's own words would be,
 * gone with its first letter (channelMark.css). */
export function BoxWords({ said, name }: { said: string; name: string }) {
  return (
    <div className="m-box-words" aria-hidden="true">
      <ChannelWords said={said} name={name} locked />
    </div>
  );
}
