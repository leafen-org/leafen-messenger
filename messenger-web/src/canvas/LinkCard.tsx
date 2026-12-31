// A link in a canvas. Its words are written in as any others are, a press
// putting the caret in them: where it leads is on a card under it, there a
// moment after the pointer is and as long as the caret a press put is in the
// link. Its address opens as a message's link does (useOwnLinks.ts: one to a
// message here goes to it), ✎ has its words and its address changed, 🗑 leaves
// the words with no link. Where nothing is written the link itself opens, and
// the card says where to. ⌘ or Ctrl with a press opens it at once; with Enter,
// the keys go from the words into the card (canvasKeys.ts), and Esc brings them back.
import { getMarkRange, type Editor } from "@tiptap/core";
import { TextSelection, type Transaction } from "@tiptap/pm/state";
import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type RefObject } from "react";
import { createPortal } from "react-dom";

import { Apart } from "@leafen/shared-web/boxFault";
import { imeComposing } from "@leafen/shared-web/fieldKeyBoundary";
import { sidesOf } from "@leafen/shared-web/readingSides";
import * as I from "../icons";
import { writtenAddress } from "../LinkDialog";
import { linkTarget } from "../mrkdwn";
import { Catch } from "../Under";
import type { Words } from "../words";
import { caretNow } from "./caretNow";
import { inCode } from "./codeNames";
import { isRemote } from "./remote";
import { toolsOver } from "./TextTools";
import "./linkCard.css";

// The words of the link the caret was put in by a press (linkCard.css).
const HELD = "m-link-held";
const GAP = 10;

/** A link as it is drawn now: another's line put in before it draws it anew, known by its words and address where no other
 * has them. */
function drawnNow({ view }: Editor, link: HTMLAnchorElement) {
  if (view.dom.contains(link)) return link;
  const same = [...view.dom.querySelectorAll<HTMLAnchorElement>("a[href]")].filter((one) => one.getAttribute("href") === link.getAttribute("href") && one.textContent === link.textContent);
  return same.length === 1 ? same[0]! : null;
}

/** Where a link drawn in a canvas is in it now, whatever was written since it was drawn; null of what is no link of its
 * own words, and of one gone. */
function linkAt(editor: Editor, drawn: HTMLAnchorElement) {
  const { view, state } = editor, link = drawnNow(editor, drawn);
  if (!link) return null;
  const at = view.posAtDOM(link, 0);
  const mark = state.doc.nodeAt(at)?.marks.find((one) => one.type.name === "link" && one.attrs.href === link.getAttribute("href"));
  const range = mark && getMarkRange(state.doc.resolve(at), mark.type, mark.attrs);
  if (!range) return null;
  let whole = true;
  state.doc.nodesBetween(range.from, range.to, (node) => void (node.isInline && !node.isText && (whole = false)));
  // Its words alone; "" where it holds a name or an emoji too, which no field has.
  return { ...range, link, words: whole ? state.doc.textBetween(range.from, range.to) : "" };
}

/** The link the caret is in, at either end of its words too. In code only within them: ⌘Enter goes on after it (codeNames.ts). */
export function linkHere(editor: Editor): HTMLAnchorElement | null {
  const { empty, from } = editor.state.selection, off = inCode(editor.state) ? 1 : 0;
  if (!empty) return null;
  return [...editor.view.dom.querySelectorAll<HTMLAnchorElement>("a[href]")].find((one) => {
    const at = linkAt(editor, one);
    return at && from >= at.from + off && from <= at.to - off;
  }) ?? null;
}

// keys: they go into the card as it comes.
type Shown = { link: HTMLAnchorElement; y: number; held: boolean; keys?: boolean };

export function LinkCard({ t, editor, box, writing, into }: {
  // A turn each time the keys go into the card of the link the caret is in.
  t: Words; editor: Editor; box: RefObject<HTMLDivElement | null>; writing: boolean; into: number;
}) {
  const [shown, setShown] = useState<Shown | null>(null);
  const [asked, setAsked] = useState<{ link: HTMLAnchorElement; words: string; href: string; at: DOMRect } | null>(null);
  const card = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState<CSSProperties>({});
  const now = useRef(shown);
  now.current = shown;
  const timer = useRef(0);
  const soon = (then: () => void, wait: number) => {
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(then, wait);
  };
  // The keys go back to the words from it.
  const shut = () => (window.clearTimeout(timer.current), card.current?.contains(document.activeElement) && editor.view.focus(), setShown(null));
  const away = () => soon(() => !now.current?.held && setShown(null), 250);

  useEffect(() => {
    const page = box.current;
    if (!page) return;
    const linkOf = (event: Event) => {
      const link = event.target instanceof Element ? event.target.closest<HTMLAnchorElement>(".m-canvas-words a[href]") : null;
      return link && linkAt(editor, link) ? link : null;
    };
    const over = (event: PointerEvent) => {
      const link = event.pointerType === "mouse" && event.buttons === 0 ? linkOf(event) : null;
      if (!link || toolsOver(editor)) return;
      if (now.current?.link === link) window.clearTimeout(timer.current);
      else soon(() => link.isConnected && setShown({ link, y: event.clientY, held: false }), 300);
    };
    const out = (event: PointerEvent) => void (event.pointerType === "mouse" && linkOf(event) && away());
    // One that opens is no press on the words: the editor would choose the whole line by it.
    const opens = (event: MouseEvent) => editor.isEditable && event.button === 0 && (event.metaKey || event.ctrlKey) && linkOf(event) !== null;
    const down = (event: MouseEvent) => void (opens(event) && (event.preventDefault(), event.stopPropagation()));
    const press = (event: MouseEvent) => {
      const link = linkOf(event);
      if (!link) return;
      if (!editor.isEditable) return shut();
      if (opens(event)) {
        const to = linkTarget(link.href);
        return void (to && window.open(to, "_blank", "noopener,noreferrer"));
      }
      caretNow(editor.view);
      if (editor.state.selection.empty) (window.clearTimeout(timer.current), setShown({ link, y: event.clientY, held: true }));
    };
    // Writing goes on, or the caret elsewhere: the card goes. What others write only moves it.
    const moved = ({ transaction }: { transaction: Transaction }) => {
      const at = now.current;
      if (!at) return;
      const link = linkAt(editor, at.link), { empty, from } = editor.state.selection;
      if (!link || (transaction.docChanged && !isRemote(transaction)) || (at.held && !(empty && from >= link.from && from <= link.to))) shut();
      else if (transaction.docChanged) setShown({ ...at, link: link.link });
    };
    const elsewhere = (event: Event) => {
      const at = event.target as Node | null;
      if (now.current && !card.current?.contains(at) && !now.current.link.contains(at)) shut();
    };
    const key = (event: KeyboardEvent) => {
      if (!now.current || event.key !== "Escape" || imeComposing(event) || document.querySelector(".m-menu-catch, .m-modal-back")) return;
      event.stopPropagation();
      shut();
    };
    page.addEventListener("pointerover", over);
    page.addEventListener("pointerout", out);
    page.addEventListener("mousedown", down, true);
    page.addEventListener("click", press);
    editor.on("transaction", moved);
    document.addEventListener("pointerdown", elsewhere, true);
    document.addEventListener("keydown", key, true);
    return () => {
      window.clearTimeout(timer.current);
      page.removeEventListener("pointerover", over);
      page.removeEventListener("pointerout", out);
      page.removeEventListener("mousedown", down, true);
      page.removeEventListener("click", press);
      editor.off("transaction", moved);
      document.removeEventListener("pointerdown", elsewhere, true);
      document.removeEventListener("keydown", key, true);
    };
  }, [editor, box]);
  useEffect(() => shut(), [writing]);
  useEffect(() => {
    const link = into ? linkHere(editor) : null;
    if (link) (window.clearTimeout(timer.current), setShown({ link, y: editor.view.coordsAtPos(editor.state.selection.from).top + 1, held: true, keys: true }));
  }, [into]);

  // Under the line of it that was pointed at, over it where the page ends or the bar along its foot stands; whole within the page.
  useLayoutEffect(() => {
    const page = box.current, own = card.current;
    if (!shown || !page || !own) return;
    const lines = [...shown.link.getClientRects()];
    const line = lines.find((one) => shown.y >= one.top && shown.y <= one.bottom) ?? lines.at(-1);
    if (!line) return;
    const whole = page.getBoundingClientRect(), foot = Math.min(whole.bottom, page.parentElement?.querySelector(".m-canvas-bar")?.getBoundingClientRect().top ?? whole.bottom);
    const under = line.bottom + GAP + own.offsetHeight <= foot || line.top - GAP - own.offsetHeight < whole.top;
    setPlace({
      top: page.scrollTop + (under ? line.bottom + GAP : line.top - GAP - own.offsetHeight) - whole.top,
      insetInlineStart: Math.max(8, Math.min(sidesOf(line).start - sidesOf(whole).start, page.clientWidth - own.offsetWidth - 8)),
    });
    if (shown.keys && !own.contains(document.activeElement)) own.querySelector<HTMLElement>("a, button")?.focus({ preventScroll: true });
  }, [shown]);
  const held = shown?.held ? shown.link : asked?.link;
  useEffect(() => {
    if (!held) return;
    const words = new Range();
    words.selectNodeContents(held);
    CSS.highlights?.set(HELD, new Highlight(words));
    return () => void CSS.highlights?.delete(HELD);
  }, [held, shown]);

  // Its words and where they lead, both as they are in the canvas now: null for no link.
  const change = (link: HTMLAnchorElement, next: { words: string; href: string } | null) => {
    const at = linkAt(editor, link);
    if (!at) return void editor.commands.focus();
    editor.chain().focus().command(({ tr, state }) => {
      const type = state.schema.marks.link!;
      let end = at.to;
      if (next && at.words && next.words !== at.words) {
        tr.replaceWith(at.from, at.to, state.schema.text(next.words, tr.doc.nodeAt(at.from)!.marks));
        end = at.from + next.words.length;
      }
      tr.removeMark(at.from, end, type);
      if (next) tr.addMark(at.from, end, type.create({ href: next.href }));
      // What is typed next goes on after it, and isn't of the link.
      tr.setSelection(TextSelection.create(tr.doc, end)).removeStoredMark(type).setMeta("preventAutolink", true);
      return true;
    }).run();
  };
  const href = shown?.link.getAttribute("href") ?? "", to = shown && linkTarget(href);
  return (
    <>
      {shown && (
        <div ref={card} className="m-canvas-link-card" role="group" aria-label={t("link")} style={place}
          onPointerEnter={() => window.clearTimeout(timer.current)} onPointerLeave={(event) => event.pointerType === "mouse" && away()} onMouseDown={(event) => event.preventDefault()}>
          {to ? <a href={to} dir="ltr" title={href} target="_blank" rel="noreferrer noopener" onClick={shut}>{href}</a> : <span dir="ltr" title={href}>{href}</span>}
          {writing && (
            <>
              <button type="button" className="m-icon-button" aria-label={t("canvasLinkEdit")} title={t("canvasLinkEdit")}
                onClick={() => (setAsked({ link: shown.link, words: linkAt(editor, shown.link)?.words ?? "", href, at: shown.link.getBoundingClientRect() }), shut())}><I.Edit size={16} /></button>
              <button type="button" className="m-icon-button" aria-label={t("canvasLinkRemove")} title={t("canvasLinkRemove")} onClick={() => (shut(), change(shown.link, null))}><I.Trash size={16} /></button>
            </>
          )}
        </div>
      )}
      {asked && createPortal(
        <Apart onClose={() => (setAsked(null), void editor.commands.focus())}>
          <LinkAsk t={t} start={asked} onClose={() => (setAsked(null), void editor.commands.focus())} onDone={(next) => (setAsked(null), change(asked.link, next))} />
        </Apart>,
        document.body,
      )}
    </>
  );
}

/** A link's words and its address, asked under it. */
function LinkAsk({ t, start, onClose, onDone }: {
  t: Words; start: { words: string; href: string; at: DOMRect }; onClose: () => void; onDone: (next: { words: string; href: string } | null) => void;
}) {
  const [words, setWords] = useState(start.words);
  const [url, setUrl] = useState(start.href);
  const [refused, setRefused] = useState(false);
  const own = useRef<HTMLFormElement>(null);
  const address = useRef<HTMLInputElement>(null);
  const [place, setPlace] = useState<CSSProperties>({ opacity: 0 });
  useLayoutEffect(() => {
    const box = own.current!;
    setPlace({
      top: Math.max(8, Math.min(start.at.bottom + GAP, window.innerHeight - box.offsetHeight - 8)),
      insetInlineStart: Math.max(8, Math.min(sidesOf(start.at).start, window.innerWidth - box.offsetWidth - 8)),
    });
    address.current?.select();
  }, []);
  return (
    <>
      <Catch onClose={onClose} />
      <form ref={own} className="m-canvas-link-ask" role="dialog" aria-label={t("canvasLinkEdit")} style={place}
        onSubmit={(event) => {
          event.preventDefault();
          if (!url.trim()) return;
          // One left as it was is the canvas's own, of whatever kind it is.
          const to = url.trim() === start.href ? start.href : writtenAddress(url);
          if (!to) return setRefused(true);
          onDone({ words: words.trim() ? words : to, href: to });
        }}>
        {start.words && (
          <label className="m-field-label">{t("linkText")}
            <span className="m-name-field"><input value={words} onChange={(event) => setWords(event.target.value)} /></span>
          </label>
        )}
        <label className="m-field-label">{t("linkUrl")}
          <span className="m-name-field"><input ref={address} dir="ltr" autoFocus value={url} aria-invalid={refused} onChange={(event) => (setUrl(event.target.value), setRefused(false))} /></span>
        </label>
        {refused && <p className="m-field-error" role="alert">{t("linkKindRefused")}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-link-button" onClick={() => onDone(null)}>{t("canvasLinkRemove")}</button>
          <button type="button" className="m-outline" onClick={onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={!url.trim()}>{t("save")}</button>
        </div>
      </form>
    </>
  );
}
