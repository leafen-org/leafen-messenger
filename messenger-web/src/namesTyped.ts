// A name typed whole after "@" or "#" in a box: one that is a single person's, group's, call's or channel's calls on it
// as if it had been picked from the list, once what is typed after it says the name is done; one that is several's is
// asked about there (UnsureNames.tsx). Only a name typed there by
// hand does: what is pasted, or was written before, calls on nobody until it is picked.

/** Someone or something that may be called on: every name that calls on it, the one it is shown by, and what is sent. */
export type Called = { said: string[]; name: string; token: string };

// What a name begins after, and what says that it is done.
const OPENS = /(?:^|[\s([{"'“‘「『（])$/u;
const DONE = /[\s,.!?:;)\]}"'”’…、。，．！？：；）」』]/u;
// What typing puts in as it begins a name: its mark, with the letters an input method has with it. Words of several,
// however they came, are not it.
const BEGUN = /^[^@#]?[@#][^\s@#]*$/u;
// How long a name with what ends it may be.
const LONGEST = 100;

/** Where a name's mark stands in what was just put in, -1 where none is begun by it. */
export const markBegun = (put: string) => (BEGUN.test(put) ? put.search(/[@#]/) : -1);

/** The name typed from a mark on, in the words from their beginning to the caret, and where it ends: one, the only
 * person, group, call or channel it is the whole name of; or none, where it is several's, their name or the words their
 * names begin with. then: what follows the words, said only as they are sent, which ends the name too. Null where it
 * calls on nobody, and while it may still be the beginning of a longer name. */
export function nameTyped(words: string, at: number, called: (mark: "@" | "#") => Called[], then?: string): { end: number; one?: { name: string; token: string } } | null {
  const mark = words[at], ended = then !== undefined;
  // A space at a line's end may be written as one that breaks no line.
  const rest = words.slice(at + 1).toLowerCase().replaceAll("\u00a0", " ");
  if ((mark !== "@" && mark !== "#") || rest.length > LONGEST || !OPENS.test(words.slice(0, at)) || (then && !DONE.test(then[0]!))) return null;
  const done = (length: number) => (rest.length === length ? ended : DONE.test(rest[length]!));
  // Whom each run of words from the mark calls on, by its length: by a whole name, and by the words one begins with.
  const whole = new Map<number, Map<string, string>>(), begins = new Map<number, Set<string>>();
  for (const one of called(mark)) {
    for (const said of one.said.map((name) => name.toLowerCase())) {
      if (!said) continue;
      if (!ended && said.startsWith(rest)) return null;
      if (rest.startsWith(said) && done(said.length)) {
        if (!whole.has(said.length)) whole.set(said.length, new Map());
        whole.get(said.length)!.set(one.token, one.name);
      }
      for (let to = said.indexOf(" "); to > 0; to = said.indexOf(" ", to + 1)) {
        if (!rest.startsWith(said.slice(0, to)) || !done(to)) continue;
        if (!begins.has(to)) begins.set(to, new Set());
        begins.get(to)!.add(one.token);
      }
    }
  }
  const longest = Math.max(0, ...whole.keys());
  if (longest) {
    const [first, ...others] = whole.get(longest)!;
    return { end: at + 1 + longest, ...(others.length === 0 && { one: { token: first![0], name: first![1] } }) };
  }
  const several = [...begins].filter(([, tokens]) => tokens.size > 1).map(([length]) => length);
  return several.length > 0 ? { end: at + 1 + Math.max(...several) } : null;
}
