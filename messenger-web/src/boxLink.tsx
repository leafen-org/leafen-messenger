// The box's link window, over the words chosen as it opens (its tool, ⌘⇧U): the address is what it asks for first where
// there are any. Let go, they are chosen still. Saved, they are a link where they stand, their formatting kept and the
// spaces at their ends left out of it; written anew there, the new ones take their place in the same formatting.
import { useRef, useState, type RefObject } from "react";

import { linkChosen } from "./boxPaste";
import { choose, escapeHTML } from "./editing";
import { LinkDialog } from "./LinkDialog";
import { chosenWords } from "./simpleLink";
import type { Words } from "./words";

const STYLES = { bold: "b", italic: "i", strikeThrough: "s", underline: "u" };

// A range without the spaces at its ends; one thing to the caret (an emoji, a chip) is no space.
function withoutEnds(range: Range): Range {
  const out = range.cloneRange(), all = range.commonAncestorContainer, texts: Text[] = [];
  const walker = document.createTreeWalker(all, NodeFilter.SHOW_TEXT);
  for (let node: Node | null = all instanceof Text ? all : walker.nextNode(); node; node = node === all ? null : walker.nextNode()) if (range.intersectsNode(node)) texts.push(node as Text);
  const from = (node: Text) => (node === range.startContainer ? range.startOffset : 0), to = (node: Text) => (node === range.endContainer ? range.endOffset : node.length);
  const said = (node: Text) => node.data.slice(from(node), to(node)).search(/[^\s\u200b]/) >= 0;
  const saying = texts.filter(said), first = saying[0], last = saying.at(-1);
  if (!first || !last) return out;
  const words = first.data.slice(from(first), to(first)), end = last.data.slice(from(last), to(last));
  const whole = (node: Text) => node.parentElement?.closest('[contenteditable="false"]');
  if (whole(first)) out.setStartBefore(whole(first)!);
  else out.setStart(first, from(first) + words.search(/[^\s\u200b]/));
  if (whole(last)) out.setEndAfter(whole(last)!);
  else out.setEnd(last, from(last) + end.replace(/[\s\u200b]+$/, "").length);
  return out;
}

export function useBoxLink(o: { t: Words; editor: RefObject<HTMLDivElement | null>; changed: () => void }) {
  const [words, setWords] = useState<string | null>(null);
  const range = useRef<Range | null>(null);

  function open() {
    const selection = window.getSelection(), at = selection?.rangeCount ? selection.getRangeAt(0) : null;
    range.current = at && o.editor.current?.contains(at.commonAncestorContainer) ? at.cloneRange() : null;
    setWords(range.current ? chosenWords() : "");
  }
  const back = () => {
    o.editor.current?.focus();
    if (range.current) choose(range.current);
  };
  function save(text: string, url: string) {
    back();
    setWords(null);
    if (words?.trim() && range.current) choose(withoutEnds(range.current));
    if (text && text === words?.trim() && o.editor.current) {
      linkChosen(o.editor.current, url);
      window.getSelection()?.collapseToEnd();
    } else {
      let html = `<a href="${escapeHTML(url).replace(/"/g, "&quot;")}">${escapeHTML(text || url)}</a>`;
      for (const [style, tag] of Object.entries(STYLES)) if (document.queryCommandState(style)) html = `<${tag}>${html}</${tag}>`;
      document.execCommand("insertHTML", false, `${html}\u200b`);
    }
    o.changed();
  }
  return { open, dialog: words !== null && <LinkDialog t={o.t} words={words.trim()} onClose={() => (back(), setWords(null))} onSave={save} /> };
}
