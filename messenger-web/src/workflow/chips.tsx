// A step's values in the words of the builder's cards: each a chip among them.
import type { ReactNode } from "react";

// What stands around a value's name in a line of words: characters no text has.
const FROM = "\ufdd0", TO = "\ufdd1";

/** A value's name, to stand in a line that Chips draws. */
export const chip = (label: string) => `${FROM}${label}${TO}`;

/** A line of words, the values in it as chips. */
export function Chips({ text }: { text: string }): ReactNode {
  return text.split(new RegExp(`${FROM}([^${TO}]*)${TO}`)).map((part, at) => (at % 2 ? <span key={at} className="m-var">{`{} ${part}`}</span> : part));
}
