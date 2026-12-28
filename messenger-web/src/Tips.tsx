// What a button is, said as the pointer rests on it or the keys come to it, for
// every button of the page at once: its title — the lines after its first said
// more quietly — or, of one that is a picture alone, its name (aria-label), and
// the keys that do the same (data-keys: "⌘ Shift U"). The browser's own bubble
// for a title stays away while this one is here to say it. Said of none: a row
// of a menu, a person's name or face, whose card comes instead, a window's ✕,
// what has a tip of its own, and what stands in a part that says itself
// (data-tips="none").
import { KeyCap } from "@leafen/shared-web/keyCap";
import { useEffect, useRef, useState } from "react";

import { narrow } from "./phone";
import { RESTS, RESTS_TOOLS, TipBubble, useTipGone } from "./tip";
import { words as spoken } from "./words";

const PRESSED = 'button, a[href], [role="button"], [role="tab"], [role="switch"], [role="checkbox"], [role="radio"]';
const QUIET = '[data-own-tip], [data-person], [data-tips="none"], [role^="menuitem"], [role="option"], [data-overflow-title], [contenteditable]';
// Letters or digits of any language: a button that has none is a picture alone.
const SAID = /[\p{L}\p{N}]/u;

type Said = { at: HTMLElement; words: string; keys: string };

export function Tips() {
  const [said, setSaid] = useState<Said | null>(null);
  // Set by the listeners below, for what is gone from under the pointer.
  const away = useRef(() => {});
  useEffect(() => {
    let over: HTMLElement | null = null;
    let timer = 0;
    // The titles taken from what the pointer is on, given back as it leaves.
    let taken: { from: Element; title: string; named: boolean }[] = [];
    const take = (from: Element) => {
      const title = from.getAttribute("title");
      if (!title) return;
      // Its name for a screen reader, where its title is all it has.
      const named = !from.hasAttribute("aria-label") && !SAID.test(from.textContent ?? "");
      if (named) from.setAttribute("aria-label", title);
      from.removeAttribute("title");
      taken = [...taken.filter((one) => one.from !== from), { from, title, named }];
    };
    const giveBack = () => {
      for (const { from, title, named } of taken) {
        if (!from.hasAttribute("title")) from.setAttribute("title", title);
        if (named) from.removeAttribute("aria-label");
      }
      taken = [];
    };
    const retitled = new MutationObserver((changes) => {
      for (const { target } of changes) if (target instanceof Element && target.getAttribute("title")) take(target);
    });
    const hide = () => {
      window.clearTimeout(timer);
      setSaid(null);
    };
    const leave = () => {
      hide();
      retitled.disconnect();
      giveBack();
      over = null;
    };
    away.current = leave;
    const wordsOf = (at: HTMLElement): string => {
      const title = taken.find((one) => one.from === at)?.title ?? at.getAttribute("title") ?? "";
      const shown = (at.textContent ?? "").trim();
      // A title that says what the button does already is for one whose words are cut.
      if (title) return title === shown && at.scrollWidth <= at.clientWidth + 1 ? "" : title;
      const label = at.getAttribute("aria-label") ?? "";
      if (!at.matches(PRESSED) || SAID.test(shown)) return "";
      return label === spoken()("close") && at.closest('[role="dialog"], [role="alertdialog"]') ? "" : label;
    };
    const rest = (at: HTMLElement) => {
      window.clearTimeout(timer);
      timer = window.setTimeout(() => {
        const words = at.isConnected && at.getAttribute("aria-expanded") !== "true" ? wordsOf(at) : "";
        if (words) setSaid({ at, words, keys: at.dataset.keys ?? "" });
      }, at.closest(".m-tools") ? RESTS_TOOLS : RESTS);
    };
    // What is said of where the pointer is: of the button it is in, whatever in it has a title, or of what has one —
    // the same still where that title is taken already.
    const tipped = (from: Element) => {
      const titled = from.closest<HTMLElement>("[title]");
      const at = from.closest<HTMLElement>(PRESSED) ?? (over?.contains(from) && !(titled && over.contains(titled)) ? over : titled);
      return at && !at.closest(QUIET) ? at : null;
    };
    const enter = (event: PointerEvent) => {
      if (event.pointerType !== "mouse" || narrow() || !(event.target instanceof Element)) return;
      const at = tipped(event.target);
      if (at === over) {
        // Another part of the same button, with a title of its own.
        if (at) for (let each: Element | null = event.target; each && at.contains(each); each = each.parentElement) take(each);
        return;
      }
      leave();
      if (!at) return;
      over = at;
      for (let each: Element | null = event.target; each && at.contains(each); each = each.parentElement) take(each);
      retitled.observe(at, { attributes: true, attributeFilter: ["title"], subtree: true });
      if (event.buttons === 0) rest(at);
    };
    const out = (event: PointerEvent) => event.relatedTarget === null && leave();
    // Pressed, it has done what it says; said again once the pointer comes back to it.
    const focused = (event: FocusEvent) => {
      if (narrow() || !(event.target instanceof HTMLElement) || !event.target.matches(":focus-visible") || !event.target.matches(PRESSED)) return;
      const at = tipped(event.target);
      if (at) rest(at);
    };
    const on = { capture: true, passive: true };
    document.addEventListener("pointerover", enter, on);
    document.addEventListener("pointerout", out, on);
    document.addEventListener("pointerdown", hide, on);
    document.addEventListener("keydown", hide, on);
    document.addEventListener("focusin", focused, on);
    document.addEventListener("focusout", hide, on);
    return () => {
      leave();
      document.removeEventListener("pointerover", enter, on);
      document.removeEventListener("pointerout", out, on);
      document.removeEventListener("pointerdown", hide, on);
      document.removeEventListener("keydown", hide, on);
      document.removeEventListener("focusin", focused, on);
      document.removeEventListener("focusout", hide, on);
    };
  }, []);
  useTipGone(said?.at ?? null, () => (setSaid(null), said?.at.isConnected || away.current()));
  if (!said) return null;
  const [first, ...more] = said.words.split("\n");
  return (
    <TipBubble key={said.words} at={said.at}>
      <strong>{first}</strong>
      {more.map((line) => <span key={line} className="m-tip-more">{line}</span>)}
      {said.keys && <span className="m-tip-keys">{said.keys.split(" ").map((key) => <KeyCap key={key} className="" name={key} />)}</span>}
    </TipBubble>
  );
}
