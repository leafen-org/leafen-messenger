// What of a found message is lit: the words searched where they stand, and the
// whole of each name it calls on someone, a user group or a channel by when a
// word searched is of that name — the one shown or another of theirs, as a
// person's full name and a group's own.
import { useEffect, useRef, type ReactNode } from "react";

import { channelNameNow, channelWords } from "../channelNames";
import { EmojiWords } from "../EmojiFace";
import { allNames } from "../peopleNames";
import { groupNames, handleOf } from "../usergroups";

// A searched word where search finds it, lit: one that begins or ends in a Latin
// letter or a digit does so with the word it stands in — "s290" is lit in "s290"
// and "a-s290", not in "zebras290" — or, at its end, before the letters of a
// script joined to it ("PR" in "PR을", not in "PRO"); a number wherever no digit
// goes on ("290" in "zebras290"); one of Latin letters with the ending its
// English forms take ("check" in "checks"); one with a "*" by its start; and a
// word of another script wherever it stands in a word ("정원" in
// "해바라기정원에서", "3층" in "3층에서"). What stands before or after its letters
// is no part of it ("s290-", as one is typed on toward "s290-beds", is "s290").
const LATIN = /^[\p{Script=Latin}\p{N}]+$/u, NUMBER = /^\p{N}+$/u;
// The scripts written joined, as the server's search has them (PairedScript).
const JOINED = `${["Hangul", "Han", "Hiragana", "Katakana", "Thai", "Lao", "Khmer", "Myanmar", "Tibetan"].map((script) => `\\p{Script=${script}}`).join("")}ーｰ`;
const escaped = (word: string) => word.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
// As it may be written: Hangul in syllables, or in its letters apart, as some computers name files.
const spelled = (word: string) => {
  const whole = word.normalize("NFC"), apart = word.normalize("NFD");
  return whole === apart ? escaped(word) : `(?:${escaped(whole)}|${escaped(apart)}(?![\\u11A8-\\u11FF]))`;
};
function wordAt(word: string): string {
  const started = word.endsWith("*") && word.length > 1;
  const bare = (started ? word.slice(0, -1) : word).replace(/^[^\p{L}\p{N}]+(?=[\p{L}\p{N}])|(?<=[\p{L}\p{N}\p{M}])[^\p{L}\p{N}\p{M}]+$/gu, "");
  const letters = [...bare];
  const begins = !LATIN.test(letters[0] ?? "") ? "" : NUMBER.test(bare) ? "(?<!\\p{N})" : "(?<![\\p{L}\\p{N}])";
  const ends = started ? "[\\p{L}\\p{N}]*"
    : !LATIN.test(letters.at(-1) ?? "") ? ""
    : NUMBER.test(bare) ? "(?!\\p{N})"
    : `${LATIN.test(bare) ? "(?:e?s|e?d|ing|'s)?" : ""}(?![^\\P{L}${JOINED}]|\\p{N})`;
  return begins + spelled(bare) + ends;
}
const anyOf = (words: string[]) => new RegExp(`(${words.map(wordAt).join("|")})`, "giu");

/** A name a message calls on someone, a group or a channel by: whose, and as plain words say it ("@name", "#name"). */
type Called = { id: string; said: string };

/** The names a found message calls on, found by the words searched. */
export function calledIn(words: string[], text = "", names: Record<string, string>): Called[] {
  if (words.length === 0) return [];
  const asked = anyOf(words);
  // A name is searched by its words, "design-team" as "design team", and one of another script joined too.
  const says = (name: string) => [name, name.replace(/[-_.]+/g, " "), ...(/^[\p{Script=Latin}\p{N}\p{P}\s]*$/u.test(name) ? [] : [name.replace(/[-_.\s]+/g, "")])].some((one) => one.search(asked) >= 0);
  const called = [...text.matchAll(/<(@|#|!subteam\^)([A-Z0-9]+)(?:\|([^>]*))?>/g)].flatMap(([, sigil, id, label]) => {
    if (sigil === "@") return names[id!] ? [{ id: id!, said: `@${names[id!]}`, known: allNames({ id: id!, name: names[id!]! }) }] : [];
    if (sigil === "#") return [{ id: id!, said: channelWords(id!, label || undefined), known: [channelNameNow(id!) ?? ""] }];
    return [{ id: id!, said: `@${handleOf(id!, label)}`, known: groupNames(id!) }];
  });
  return called.filter((one) => one.known.some((name) => name && says(name))).map(({ id, said }) => ({ id, said }));
}

/** Text with the searched words lit, and the names it calls on whole. */
export function lit(text: string, words: string[], called: Called[] = []): ReactNode {
  if (words.length === 0) return text;
  const all = [...called.map((one) => escaped(one.said)).sort((a, b) => b.length - a.length), ...words.map(wordAt)];
  return text.split(new RegExp(`(${all.join("|")})`, "giu")).map((part, i) => (i % 2 === 1 ? <mark key={i} className="m-search-lit">{part}</mark> : part));
}

/** What is typed over a list of files as lit takes it: files are found by the start of a word, by a number whole. */
export const startsOf = (typed: string): string[] => typed.split(/\s+/).filter(Boolean).map((word) => (/^\p{N}+$/u.test(word) ? word : `${word}*`));

/** A file's name, its emoji drawn and the words it is found by lit. */
export const FoundName = ({ text, words }: { text: string; words: string[] }) => <EmojiWords text={text} said={(part) => lit(part, words)} />;

// The same in what is drawn already — bold, in a link, in a name —, without
// changing it, where the browser can (the CSS highlight of this name, search.css); lit anew as what is
// drawn changes (drawn).
const FOUND = "m-found";
export function useLit(words: string[], called: Called[], drawn = "") {
  const own = useRef<HTMLSpanElement>(null);
  const key = JSON.stringify([words, called, drawn]);
  useEffect(() => {
    if (!own.current || words.length === 0 || typeof Highlight === "undefined" || !("highlights" in CSS)) return;
    const all = CSS.highlights.get(FOUND) ?? new Highlight();
    CSS.highlights.set(FOUND, all);
    const ranges: Range[] = [];
    const light = (put: (range: Range) => void) => {
      const range = new Range();
      put(range);
      all.add(range);
      ranges.push(range);
    };
    const whole = new Set(called.map((one) => one.id));
    const named = [...own.current.querySelectorAll<HTMLElement>("[data-person], [data-mention]")].filter((one) => whole.has(one.dataset.person ?? one.dataset.mention ?? ""));
    for (const one of named) light((range) => range.selectNodeContents(one));
    const walk = document.createTreeWalker(own.current, NodeFilter.SHOW_TEXT);
    for (let node = walk.nextNode(); node; node = walk.nextNode()) {
      const at = node;
      if (named.some((one) => one.contains(at))) continue;
      for (const match of (at.nodeValue ?? "").matchAll(anyOf(words))) light((range) => (range.setStart(at, match.index), range.setEnd(at, match.index + match[0].length)));
    }
    return () => ranges.forEach((range) => all.delete(range));
  }, [key]);
  return own;
}
