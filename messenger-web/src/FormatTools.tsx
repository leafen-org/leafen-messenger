// The box's formatting row (menuOrder.ts): what is put on words — bold, a
// link, code —, then on whole lines — lists, a quote, a code block —, then
// what parts a longer text, the paragraph menu (headings) and the divider; in a
// narrow box those it has no room for stand over it under a ⋯. A tool keeps the
// box's selection: pressing it doesn't take the focus.
import { useEffect, useRef, useState, type ReactNode } from "react";

import { BOX_KEYS } from "./composerLines";
import type { LineKind } from "./editing";
import * as I from "./icons";
import { InParts } from "./MenuParts";
import { FORMATS } from "./menuOrder";
import { Catch } from "./Under";
import { useRowFit } from "./useRowFit";
import type { Words } from "./words";
import "./formatTools.css";

type Format = (typeof FORMATS)[number]["items"][number];

// The box's own word for each format of words, by the tool that puts it on.
const PUTS = { bold: "bold", italic: "italic", underline: "underline", strike: "strikeThrough" } as const;

/** The formats what is typed next in the box beside the row would have, of the words' own and the line's: said on
 * their tools, as one stays on where the words that had it were taken out. */
function useFormatsOn(row: { current: HTMLElement | null }, kind: () => LineKind, away: boolean): string[] {
  const [on, setOn] = useState("");
  const now = useRef(kind);
  now.current = kind;
  useEffect(() => {
    if (away) return setOn("");
    let due = 0;
    const read = () => {
      due = 0;
      const at = document.activeElement, box = row.current?.parentElement;
      if (!(at instanceof HTMLElement) || !at.isContentEditable || !box?.contains(at)) return setOn("");
      const line = now.current(), code = window.getSelection()?.anchorNode?.parentElement?.closest("code");
      // A heading is bold by itself.
      const words = Object.entries(PUTS).filter(([tool, command]) => !(tool === "bold" && /^h\d$/.test(line)) && document.queryCommandState(command)).map(([tool]) => tool);
      setOn([...words, ...(code && at.contains(code) ? ["code"] : []), line].join(" "));
    };
    const soon = () => (due ||= requestAnimationFrame(read));
    // A format put on or off where nothing is selected is told of by neither of the first two: only by the press or key that did it.
    const heard = ["selectionchange", "input", "focusin", "focusout", "click", "keyup"];
    // On their way down: a window keeps the presses in it to itself.
    heard.forEach((one) => document.addEventListener(one, soon, true));
    return () => (cancelAnimationFrame(due), heard.forEach((one) => document.removeEventListener(one, soon, true)));
  }, [away]);
  return on.split(" ");
}

// The ⋯'s own width, and what is before it.
const MORE = 32;

export function FormatTools(props: {
  t: Words;
  hidden: boolean;
  // Without the paragraph menu and the divider (a to-do's box).
  plain?: boolean;
  // Without the underline (a workflow's message).
  lean?: boolean;
  kind: () => LineKind;
  format: (command: string) => void;
  setKind: (kind: LineKind) => void;
  inlineCode: () => void;
  divider: () => void;
  link: () => void;
}) {
  const { t, format, setKind } = props;
  const [menu, setMenu] = useState(false);
  const [past, setPast] = useState(false);
  const row = useRef<HTMLDivElement>(null);
  const done = () => (setMenu(false), setPast(false));
  const on = useFormatsOn(row, props.kind, props.hidden);
  // is: how useFormatsOn says it is on; one that puts a thing in is never on.
  const tool = (label: string, icon: ReactNode, run: () => void, keys?: string, is?: string) => (
    <button type="button" className="m-icon-button" data-fit="" aria-label={label} aria-pressed={is ? on.includes(is) : undefined} title={label} data-keys={keys}
      onMouseDown={(event) => event.preventDefault()} onClick={() => (setPast(false), run())}>
      {icon}
    </button>
  );
  const headings: [LineKind, string, ReactNode][] = [
    ["p", t("paragraph"), <I.Paragraph size={16} />],
    ["h1", t("heading1"), <b>H1</b>],
    ["h2", t("heading2"), <b>H2</b>],
    ["h3", t("heading3"), <b>H3</b>],
  ];
  const now = menu ? props.kind() : "p";
  const tools: { readonly [item in Format]: ReactNode } = {
    bold: tool(t("bold"), <I.Bold size={18} />, () => format("bold"), BOX_KEYS.bold, "bold"),
    italic: tool(t("italic"), <I.Italic size={18} />, () => format("italic"), BOX_KEYS.italic, "italic"),
    underline: !props.lean && tool(t("underline"), <I.Underline size={18} />, () => format("underline"), BOX_KEYS.underline, "underline"),
    strike: tool(t("strike"), <I.Strike size={18} />, () => format("strikeThrough"), BOX_KEYS.strike, "strike"),
    link: tool(t("link"), <I.LinkIcon size={18} />, props.link, BOX_KEYS.link),
    code: tool(t("code"), <I.Code size={18} />, props.inlineCode, BOX_KEYS.code, "code"),
    bulletedList: tool(t("bulletedList"), <I.BulletList size={18} />, () => setKind("bullet"), BOX_KEYS.bulleted, "bullet"),
    orderedList: tool(t("orderedList"), <I.OrderedList size={18} />, () => setKind("ordered"), BOX_KEYS.ordered, "ordered"),
    quote: tool(t("quote"), <I.Quote size={18} />, () => setKind("quote"), BOX_KEYS.quote, "quote"),
    codeBlock: tool(t("codeBlock"), <I.CodeBlock size={18} />, () => setKind("pre"), BOX_KEYS.codeBlock, "pre"),
    paragraph: !props.plain && (
      <span className="m-pick" data-fit="">
        <button
          type="button"
          className="m-icon-button m-para-button"
          aria-label={t("paragraph")}
          aria-expanded={menu}
          onMouseDown={(event) => event.preventDefault()}
          onClick={() => setMenu(!menu)}
        >
          <I.Paragraph size={18} />
          <I.Caret size={12} />
        </button>
        {menu && <Catch onClose={done} />}
        {menu && (
          <div className="m-menu m-para-menu" role="menu">
            {headings.map(([kind, label, mark]) => (
              <button
                key={kind}
                type="button"
                role="menuitemradio"
                aria-checked={now === kind}
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => {
                  done();
                  if (kind === "p" || now !== kind) setKind(kind);
                }}
              >
                <span className="m-pick-check">{now === kind && <I.Check size={14} />}</span>
                <span className="m-para-mark">{mark}</span>
                <span>{label}</span>
              </button>
            ))}
          </div>
        )}
      </span>
    ),
    divider: !props.plain && tool(t("divider"), <I.Divider size={18} />, props.divider),
  };
  const all = FORMATS.flatMap((part) => part.items).filter((item) => tools[item]);
  const fit = useRowFit(row, all.length, !props.hidden, MORE);
  const only = (some: Format[]) => Object.fromEntries(all.map((item) => [item, some.includes(item) && tools[item]])) as typeof tools;
  return (
    <div className={`m-composer-tools${props.hidden ? " m-tools-hidden" : ""}`} role="toolbar" aria-label={t("toolsFormat")} ref={row}>
      <InParts list={FORMATS} between={<span className="m-composer-sep" />} shown={only(all.slice(0, fit))} />
      {fit < all.length && (
        <>
          <button type="button" className="m-icon-button" aria-label={t("moreActions")} title={t("moreActions")} aria-haspopup="menu" aria-expanded={past}
            onMouseDown={(event) => event.preventDefault()} onClick={() => setPast(!past)}>
            <I.Dots size={18} />
          </button>
          {past && <Catch onClose={done} keepFocus />}
          {past && <div className="m-menu m-format-past" role="menu" aria-label={t("moreActions")}><InParts list={FORMATS} between={null} shown={only(all.slice(fit))} /></div>}
        </>
      )}
    </div>
  );
}
