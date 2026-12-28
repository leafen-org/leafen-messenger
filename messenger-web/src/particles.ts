// A Korean particle goes by the sound the word before it ends in, so a line
// with a {name} writes the pair of them — "{name}을(를)" — and the one that fits
// is chosen as the name is known: "밤회사를", "봄마을을". A word whose sound isn't
// written in it, as one in Latin letters, keeps the pair.
import { isValidElement, type ReactNode } from "react";

import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

// Each pair: what follows a word closed by a consonant, and what an open one.
const PAIRS: Record<string, readonly [string, string]> = {
  "을(를)": ["을", "를"], "이(가)": ["이", "가"], "은(는)": ["은", "는"], "과(와)": ["과", "와"], "와(과)": ["과", "와"], "(으)로": ["으로", "로"],
};
const PAIR = /(?:을\(를\)|이\(가\)|은\(는\)|과\(와\)|와\(과\)|\(으\)로)/;
// What may stand between a word and its particle: what closes a quotation.
const CLOSING = /["”’'`*\])}]*/;

/** A pair after a place in a line of words, for words(): what closes the place's quotation, then the pair. */
export const PAIR_AFTER = `(?:${CLOSING.source}${PAIR.source})`;

// How a digit's name ends: closed, in ㄹ, or open.
const DIGITS = ["closed", "l", "open", "closed", "open", "open", "closed", "l", "l", "open"] as const;

/** How a word's sound ends, "" where the word doesn't say. */
function soundOf(word: string): "closed" | "l" | "open" | "" {
  // A place marked to be drawn (AT, sentencePlaces) has its words later.
  if (word.endsWith("\u0000")) return "";
  const said = word.replace(/[^\p{L}\p{N}]+$/u, "");
  const last = said.at(-1) ?? "";
  if (/[0-9]/.test(last)) return /[\p{L}]/u.test(said.replace(/[0-9.,]+$/, "").at(-1) ?? "") && !/[가-힣][0-9.,]+$/.test(said) ? "" : DIGITS[Number(last)]!;
  const at = last.charCodeAt(0) - 0xac00;
  if (!(at >= 0 && at < 11172)) return "";
  return at % 28 === 0 ? "open" : at % 28 === 8 ? "l" : "closed";
}

/** Whether a word ends in a syllable closed by a consonant, after which Korean says 이 for 가. */
export const closed = (word: string): boolean => /[가-힣]$/.test(word) && soundOf(word) !== "open";

/** The words that follow a word, the pair they begin with (after what closes its quotation) as the one of it that fits. */
export function followed(after: string, word: string): string {
  const pair = new RegExp(`^(${CLOSING.source})(${PAIR.source})`).exec(after);
  const sound = pair && soundOf(word);
  if (!pair || !sound) return after;
  const [shut, open] = PAIRS[pair[2]!]!;
  return pair[1] + (sound === "open" || (sound === "l" && pair[2] === "(으)로") ? open : shut) + after.slice(pair[0].length);
}

/** The last words something drawn ends in, "" where it has none of its own. */
function wordsIn(node: ReactNode): string {
  if (typeof node === "string" || typeof node === "number") return String(node);
  if (Array.isArray(node)) return wordsIn(node.at(-1));
  if (!isValidElement<{ children?: ReactNode; name?: unknown }>(node)) return "";
  return node.props.children === undefined && typeof node.props.name === "string" ? node.props.name : wordsIn(node.props.children);
}

/** A sentence with things drawn in it (sentencePlaces), the particle after each by the words it is drawn with. */
export function namedPlaces<Place extends string>(places: Record<Place, ReactNode>, say: (values: Record<Place, string>) => string): ReactNode[] {
  const drawn = Object.values<ReactNode>(places);
  return sentencePlaces(places, (values) => {
    const parts = say(values).split(/(\u0000\d+\u0000)/);
    return parts.map((part, at) => (at % 2 ? part : followed(part, wordsIn(drawn[Number(parts[at - 1]?.slice(1, -1))])))).join("");
  });
}
