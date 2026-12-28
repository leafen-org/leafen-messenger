// The keys that go about an open list of choices (SelectField.tsx) besides the
// arrows: Page Up and Page Down ten at a time; and where the field has no box
// to type in, Home and End to the first and the last, and letters to the choice
// beginning with them — those typed within a second of one another together, one
// letter again and again through all beginning with it.
import { useRef, type KeyboardEvent } from "react";

const PAGE = 10;
const TOGETHER_MS = 1000;

// A Hangul syllable as the keys it is typed with, one by one: away from a box
// to write in, a keyboard sends them so.
const FIRST = [..."ㄱㄲㄴㄷㄸㄹㅁㅂㅃㅅㅆㅇㅈㅉㅊㅋㅌㅍㅎ"];
const MIDDLE = ["ㅏ", "ㅐ", "ㅑ", "ㅒ", "ㅓ", "ㅔ", "ㅕ", "ㅖ", "ㅗ", "ㅗㅏ", "ㅗㅐ", "ㅗㅣ", "ㅛ", "ㅜ", "ㅜㅓ", "ㅜㅔ", "ㅜㅣ", "ㅠ", "ㅡ", "ㅡㅣ", "ㅣ"];
const LAST = ["", "ㄱ", "ㄲ", "ㄱㅅ", "ㄴ", "ㄴㅈ", "ㄴㅎ", "ㄷ", "ㄹ", "ㄹㄱ", "ㄹㅁ", "ㄹㅂ", "ㄹㅅ", "ㄹㅌ", "ㄹㅍ", "ㄹㅎ", "ㅁ", "ㅂ", "ㅂㅅ", "ㅅ", "ㅆ", "ㅇ", "ㅈ", "ㅊ", "ㅋ", "ㅌ", "ㅍ", "ㅎ"];

/** Words as their keys: small letters without their accents, Hangul taken apart. */
function keysOf(words: string): string {
  return [...words.normalize("NFC")].map((one) => {
    const at = one.charCodeAt(0) - 0xac00;
    if (at >= 0 && at < 11172) return FIRST[Math.floor(at / 588)] + MIDDLE[Math.floor((at % 588) / 28)] + LAST[at % 28];
    return one.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase();
  }).join("");
}

/** The first of names, going round from the one at, beginning with what was typed; at where none does. */
function beginning(names: string[], typed: string, at: number): number {
  const keys = keysOf(typed), all = names.map(keysOf);
  const from = (start: number, with_: string) => {
    const found = all.findIndex((_, by) => all[(start + by) % all.length].startsWith(with_));
    return found < 0 ? -1 : (start + found) % all.length;
  };
  const [one] = keys;
  const again = [...keys].every((key) => key === one);
  const whole = keys.length > 1 ? from(Math.max(0, at), keys) : -1;
  if (whole >= 0) return whole;
  const next = one && again ? from(at + 1, one) : -1;
  return next < 0 ? at : next;
}

/** Where a key takes the one the list is at, null for a key that is not the list's.
 * boxed is a field typed into, whose letters, Home and End are its own. */
export function useSelectKeys() {
  const typed = useRef({ words: "", when: 0 });
  return (event: KeyboardEvent, names: string[], at: number, boxed: boolean): number | null => {
    if (event.altKey || event.ctrlKey || event.metaKey) return null;
    const last = names.length - 1;
    if (!event.shiftKey && event.key === "PageDown") return Math.min(last, Math.max(0, at) + PAGE);
    if (!event.shiftKey && event.key === "PageUp") return Math.max(0, at - PAGE);
    if (boxed) return null;
    if (event.key === "Home") return Math.min(0, last);
    if (event.key === "End") return last;
    const before = event.timeStamp - typed.current.when < TOGETHER_MS ? typed.current.words : "";
    // Space by itself is the field's press.
    if ([...event.key].length !== 1 || (event.key === " " && !before)) return null;
    const words = before + event.key;
    typed.current = { words, when: event.timeStamp };
    return beginning(names, words, at);
  };
}
