// What is typed into a window's fields for a day and a clock (DayField,
// TimeField) is taken however its field is left — by Tab, by a press on another
// field or on the window's own button, which that same press then does. What
// can't be taken — it reads as no time, or as one gone by — is never let go of
// unsaid: it stays in its field, marked, the window says why, and its button
// keeps nothing until it is put right.
import { createContext, useEffect, useId, useRef, useState } from "react";

export type WrittenTimes = {
  // Why what one of the fields holds can't be taken; "" where none holds any.
  why: string;
  // Whether a field holds some: asked as the window's button is pressed, the press having just left the field.
  stops: () => boolean;
  hold: (field: string, why: string) => void;
};

/** Those of the window a field is in, where it is told of none. */
export const Times = createContext<WrittenTimes>({ why: "", stops: () => false, hold: () => {} });

/** A window's own, given to each of its fields. */
export function useWrittenTimes(): WrittenTimes {
  const held = useRef(new Map<string, string>());
  const [why, setWhy] = useState("");
  return {
    why,
    stops: () => held.current.size > 0,
    hold: (field, said) => {
      if (said) held.current.set(field, said);
      else held.current.delete(field);
      setWhy([...held.current.values()][0] ?? "");
    },
  };
}

/** The line that says it, over the window's buttons. */
export const WrittenWhy = ({ why }: { why: string }) => (why ? <p className="m-start-error" role="alert">{why}</p> : null);

/** A field's words: null while it shows its own time. read gives the time they
 * are, or why they can't be taken; onTake is told of one taken. */
export function useWritten(times: WrittenTimes, read: (words: string) => Date | string, onTake: (at: Date) => void) {
  const field = useId();
  const [words, setWords] = useState<string | null>(null);
  const why = useRef("");
  const put = (next: string | null, said: string) => {
    why.current = said;
    times.hold(field, said);
    setWords(next);
  };
  const take = (text: string) => {
    const at = read(text);
    if (typeof at === "string") return put(text, at);
    put(null, "");
    onTake(at);
  };
  useEffect(() => () => times.hold(field, ""), []);
  // Held words are read again as what they stand by changes: nine this morning is gone, and is taken once the day is tomorrow.
  useEffect(() => {
    if (why.current && words !== null && read(words) !== why.current) take(words);
  });
  return {
    words,
    wrong: why.current !== "",
    /** Typed, not yet judged. */
    write: (text: string) => put(text, ""),
    take,
    /** Back to the field's own time. */
    drop: () => put(null, ""),
  };
}

/** Whether a field that lost the focus was left, and not its whole window for another. */
export const wasLeft = (field: Element) => document.activeElement !== field;
