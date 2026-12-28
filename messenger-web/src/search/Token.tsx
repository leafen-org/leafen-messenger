// A modifier in the search box and where it is said again: its mark, its name
// and what it names ("from:@Mo Member", "in:새-채널" beside a "#", "-from:@Mo
// Member" left out), in one blue piece; the words around them as typed.
import { Fragment } from "react";

import { AT, ChannelWordsOf, ConversationMark } from "../channelMark";
import { channelLockedNow, channelNameNow } from "../channelNames";
import * as I from "../icons";
import type { Word, Words } from "../words";
import { sectionSearched } from "../sectionNames";
import { namedBy, pieces, sectionIn, shownLine, shownValue, type Modifier, type Piece, type Saying } from "./query";
import { EmojiFace } from "../EmojiFace";
import { unseenName } from "../UserMention";

export type Named = Saying;

// The values said in the screen's words ("is:스레드"); the rest as typed.
const SAID: Record<string, Word> = {
  "is:thread": "searchSaidThread", "is:saved": "searchSaidSaved", "has:file": "searchSaidFile", "in:activity": "searchSaidActivity",
};

/** How a search's line is said to its reader: people and conversations by name — one
 * they may not see as a private channel, never by its ID —, the values worded in the
 * screen's language. */
export function sayingOf(t: Words, names: Record<string, string>, channel: (id: string) => string, me?: string): Saying {
  return {
    me,
    person: (id) => names[id] ?? unseenName(),
    channel: (id) => {
      const name = channel(id);
      return (name === id ? "" : name) || channelNameNow(id) || t("privateChannel");
    },
    locked: channelLockedNow,
    section: sectionSearched,
    said: (modifier, value) => {
      const word = SAID[`${modifier}:${value.toLowerCase()}`];
      return word ? t(word) : undefined;
    },
  };
}

/** What stands before a place a line names (in:): a channel's "#" or its lock; a person, people or a section for the rest. */
export function PlaceMark({ value, size = 14 }: { value: string; size?: number }) {
  const named = namedBy(value);
  if (named?.kind === "person") return <I.Person size={size} />;
  if (named) return <ConversationMark id={named.id} known={!channelNameNow(named.id)} size={size} />;
  return sectionIn(value) ? <I.BulletList size={size} /> : value === "activity" ? <I.Bell size={size} /> : <I.Hash size={size} />;
}

export function ModifierMark({ modifier, value = "", size = 14 }: { modifier: Modifier; value?: string; size?: number }) {
  if (modifier === "from" || modifier === "to" || modifier === "with") return <I.Person size={size} />;
  if (modifier === "in") return <PlaceMark value={value} size={size} />;
  if (modifier === "type") return <I.Files size={size} />;
  if (modifier === "hasmy") return <I.Smile size={size} />;
  if (modifier === "has" || modifier === "is") return <I.Bubbles size={size} />;
  return <I.Calendar size={size} />;
}

/** One piece: a modifier blue with its mark (a channel's "#" or its lock the mark
 * alone), a word bold — or, as typed in the box (plain), as it is. */
export function Token({ piece, named, plain }: { piece: Piece; named: Named; plain?: boolean }) {
  if (!piece.modifier) return plain ? <span className="m-quick-word">{piece.raw}</span> : <strong>{piece.raw}</strong>;
  const emoji = /^:[^:]+:/.test(piece.value);
  return (
    <span className="m-search-token">
      <ModifierMark modifier={piece.modifier} value={piece.value} />
      <span>
        {piece.out && "-"}{piece.modifier}:<strong>{emoji ? <EmojiFace name={piece.value} /> : shownValue(piece.modifier, piece.value, { ...named, hash: false })}</strong>
      </span>
    </span>
  );
}

/** A whole line, its modifiers each a piece. */
export function Line({ line, named }: { line: string; named: Named }) {
  return (
    <span className="m-search-line">
      {pieces(line).map((piece, at) => (
        <Token key={at} piece={piece} named={named} />
      ))}
    </span>
  );
}

/** A line as it reads, no pieces of it apart (the results' head): a channel by its "#name", a private one by its
 * lock, a direct message by its people alone. */
export function SaidLine({ line, named }: { line: string; named: Named }) {
  return pieces(line).map((piece, at) => {
    const place = piece.modifier === "in" ? namedBy(piece.value) : undefined;
    return (
      <Fragment key={at}>
        {at > 0 && " "}
        {place?.kind === "channel" ? <ChannelWordsOf id={place.id} known={!channelNameNow(place.id)} said={`${piece.out ? "-" : ""}in:#${AT}`} name={named.channel(place.id)} size={16} />
          : shownLine(piece.raw, named)}
      </Fragment>
    );
  });
}
