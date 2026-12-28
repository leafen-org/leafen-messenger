// What is pasted into the message box with its formatting, from a page or a
// message: bold, italic, struck, underlined and code words, links, quotes,
// bulleted and numbered lists (their levels) and code blocks stay what they
// are; a heading is a plain line, a table's cells run on in a line a row, and
// colors, sizes and fonts are left behind. Each paragraph, item and line break
// is a line of the box (editing.ts). Spaces are as many as were shown where
// they were copied; whom and what a message calls on is called on in the box
// too, where its writer may (copiedMentions.ts), and an emoji stays one.
import { mentionOf } from "./copiedMentions";
import { escapeHTML, lineAt, setIndent, setKindOf, type LineKind } from "./editing";
import { emojiNamed } from "./emoji";
import { ownLine, ownLines } from "./lineBreaks";
import { putOver } from "./lineMarks";
import { emojiSpan } from "./richtext";

type Style = { bold?: boolean; italic?: boolean; strike?: boolean; underline?: boolean; code?: boolean; link?: string };
export type PastedLine = { kind: LineKind; indent: number; quoted: boolean; html: string };

const LINE_TAGS = new Set(["P", "DIV", "H1", "H2", "H3", "H4", "H5", "H6", "LI", "TR", "SECTION", "ARTICLE", "HEADER", "FOOTER", "ADDRESS", "FIGURE", "DT", "DD"]);
const SKIPPED = new Set(["SCRIPT", "STYLE", "TEMPLATE", "HEAD", "TITLE", "META", "LINK", "IMG", "SVG", "VIDEO", "AUDIO", "IFRAME", "OBJECT", "BUTTON", "INPUT", "SELECT", "TEXTAREA", "NOSCRIPT"]);
const OWN_KINDS = new Set<LineKind>(["p", "quote", "pre", "bullet", "ordered"]);
// Where the caret stands after code at a line's end, outside it (inlineCode.ts).
const REST = "\u200b";

// What an element adds to the words in it: its tag's, else its style's (a
// page's <b style="font-weight:normal"> around all it holds bolds none of it).
function styled(element: HTMLElement, style: Style): Style {
  const next = { ...style };
  const tag = element.tagName;
  if (tag === "B" || tag === "STRONG") next.bold = true;
  if (tag === "I" || tag === "EM") next.italic = true;
  if (tag === "S" || tag === "STRIKE" || tag === "DEL") next.strike = true;
  if (tag === "U" || tag === "INS") next.underline = true;
  if (tag === "CODE" || tag === "KBD" || tag === "SAMP") next.code = true;
  const href = tag === "A" ? (element.getAttribute("href") ?? "") : "";
  if (/^(https?:|mailto:)/i.test(href)) next.link = href;
  const weight = element.style.fontWeight;
  if (weight) next.bold = weight === "bold" || Number(weight) >= 600;
  if (element.style.fontStyle) next.italic = element.style.fontStyle === "italic";
  const lines = element.style.textDecorationLine || element.style.textDecoration;
  if (lines.includes("line-through")) next.strike = true;
  if (lines.includes("underline") && tag !== "A") next.underline = true;
  return next;
}

// Words of one style as the box holds them.
function run(text: string, style: Style): string {
  let html = escapeHTML(text);
  if (style.code) html = `<code>${html}</code>${REST}`;
  if (style.underline) html = `<u>${html}</u>`;
  if (style.strike) html = `<s>${html}</s>`;
  if (style.italic) html = `<i>${html}</i>`;
  if (style.bold) html = `<b>${html}</b>`;
  return style.link ? `<a href="${escapeHTML(style.link).replace(/"/g, "&quot;")}">${html}</a>` : html;
}

// Whether spaces and line breaks stand as they are written ("all"), the breaks alone ("breaks"), or run into one
// space (""): what a browser copies says it in its style, a <pre> and what an editor of pages copies by itself.
type Spaces = "all" | "breaks" | "";
function spacesOf(element: HTMLElement, around: Spaces): Spaces {
  const said = element.style.whiteSpaceCollapse || element.style.whiteSpace;
  if (!said) return element.tagName === "PRE" || "pmSlice" in element.dataset || "leafenCopy" in element.dataset ? "all" : around;
  if (/^(pre-line|preserve-breaks)/.test(said)) return "breaks";
  return /^(pre|break-spaces)/.test(said) ? "all" : "";
}

/** What a mention copied stands as in the box, "@name", kept as picked; null where its writer may not call on it. */
export type Bring = (token: string) => string | null;
type Within = { kind: LineKind; indent: number; quoted: boolean; style: Style; list: "bullet" | "ordered" | ""; spaces: Spaces };
// A line being written: whether it says anything yet, and ends in a space that goes with the line's end or another after it.
type Open = PastedLine & { says: boolean; loose: boolean };

/** The box's lines for pasted HTML, its words in the style given; null for HTML with no words. */
export function pastedLines(html: string, bring: Bring, style: Style = {}): PastedLine[] | null {
  const body = new DOMParser().parseFromString(html, "text/html").body;
  const lines: PastedLine[] = [];
  let line: Open | null = null;
  const put = (piece: string, { kind, indent, quoted }: Within, more: { says: boolean; loose?: boolean }) => {
    const item = kind === "bullet" || kind === "ordered";
    line ??= { kind, indent: item ? indent : 0, quoted: item && quoted, html: "", says: false, loose: false };
    line.html += piece;
    line.says ||= more.says;
    line.loose = more.loose ?? false;
  };
  // A line goes on being written until a break ends it, empty too, or a block, which leaves no empty one.
  const close = ({ kind, indent, quoted, loose, html }: Open) => lines.push({ kind, indent, quoted, html: loose ? html.replace(/ ((?:<\/\w+>|\u200b)*)$/, "$1") : html });
  const end = () => {
    if (line?.says) close(line);
    line = null;
  };
  const broken = (at: Within) => {
    if (!line) put("", at, { says: false });
    close(line!);
    line = null;
  };
  const words = (text: string, at: Within) =>
    (at.spaces ? text.replace(/\r\n?/g, "\n").split("\n") : [text]).forEach((row, index) => {
      if (index > 0) broken(at);
      let said = at.spaces === "all" ? row : row.replace(/[ \t\n\r\f]+/g, " ");
      if (at.spaces !== "all" && (!line?.html || line.loose)) said = said.replace(/^ /, "");
      // A space no line breaks at is a space.
      const plain = said.replace(/\u00a0/g, " ");
      if (said) put(at.kind === "pre" ? escapeHTML(plain) : run(plain, at.style), at, { says: plain.trim() !== "", loose: at.spaces !== "all" && said.endsWith(" ") });
    });
  const walk = (node: Node, at: Within) => {
    if (node.nodeType === Node.TEXT_NODE) return words(node.textContent ?? "", at);
    if (!(node instanceof HTMLElement)) return;
    const mention = mentionOf(node), emoji = node.dataset.emoji ?? (node.classList.contains("m-own-emoji") ? node.getAttribute("alt")?.replace(/^:|:$/g, "") : undefined);
    if (mention) return words((at.kind !== "pre" && !at.style.code && bring(mention.token)) || mention.said, { ...at, spaces: "all" });
    if (emoji && at.kind !== "pre" && !at.style.code && emojiNamed(emoji)) return put(emojiSpan(emoji), at, { says: true });
    if (emoji && node.tagName === "IMG") return words(`:${emoji}:`, at);
    if (SKIPPED.has(node.tagName)) return;
    const tag = node.tagName;
    // The mark a browser leaves after a whole line copied is no line.
    if (tag === "BR") return node.classList.contains("Apple-interchange-newline") ? undefined : broken(at);
    let { kind, indent, list, quoted } = at;
    if (tag === "BLOCKQUOTE") [kind, quoted] = ["quote", true];
    else if (tag === "PRE") kind = "pre";
    else if (tag === "UL" || tag === "OL") {
      // A message's lists stand one after another, each saying its level.
      indent = Number(node.style.getPropertyValue("--indent")) || (list ? indent + 1 : 0);
      list = tag === "OL" ? "ordered" : "bullet";
    } else if (tag === "LI") kind = list || "bullet";
    // The box's own lines, copied from it, say their kind themselves.
    const own = node.dataset.kind as LineKind | undefined;
    if (own && OWN_KINDS.has(own)) [kind, indent, quoted] = [own, Number(node.dataset.indent ?? 0), Boolean(node.dataset.quoted)];
    const block = LINE_TAGS.has(tag) || tag === "BLOCKQUOTE" || tag === "PRE" || tag === "UL" || tag === "OL" || tag === "TABLE";
    if (block) end();
    // One cell's words stand off the last one's.
    if ((tag === "TD" || tag === "TH") && line) words(" ", { ...at, spaces: "" });
    const inside: Within = { kind, indent, quoted, style: kind === "pre" ? {} : styled(node, at.style), list, spaces: spacesOf(node, at.spaces) };
    for (const child of node.childNodes) walk(child, inside);
    if (block) end();
  };
  walk(body, { kind: "p", indent: 0, quoted: false, style, list: "", spaces: "" });
  end();
  return lines.length ? lines : null;
}

/** A pasted line as the box writes it (editing.ts): its kind, a list item's level and whether it stands in a quote. */
export function lineHTML(line: PastedLine): string {
  const level = line.indent ? ` data-indent="${line.indent}" style="--indent: ${line.indent}"` : "";
  return `<div data-kind="${line.kind}"${line.quoted ? ' data-quoted="1"' : ""}${level}>${line.html || "<br>"}</div>`;
}

/** Pasted HTML put where the caret is, its formatting kept; false for HTML
 * with no words, which the box pastes as words. One plain line goes in
 * among the caret's line's words; more go in as lines, the first joining the
 * caret's line (an empty one takes its kind), the last the words after the
 * caret. The browser's own commands put them in, so ⌘Z takes them back. */
export function pasteFormatted(box: HTMLElement, html: string, bring: Bring, style?: Style): boolean {
  const lines = pastedLines(html, bring, style);
  if (!lines) return false;
  const [first] = lines as [PastedLine, ...PastedLine[]];
  // An emoji is one thing to the caret only once it is in: a browser puts what can't be edited on a line of its own.
  const put = (whole: string) => {
    document.execCommand("insertHTML", false, whole.replaceAll(' contenteditable="false"', ""));
    for (const one of box.querySelectorAll<HTMLElement>("[data-emoji]:not([contenteditable])")) one.contentEditable = "false";
  };
  if (lines.length === 1 && first.kind === "p") return put(first.html), true;
  const selection = window.getSelection(), chosen = Boolean(selection?.rangeCount) && !selection!.isCollapsed;
  // Those the browser broke itself stand on their own first (lineBreaks.ts): lines put in one would stand inside it.
  if (chosen) ownLines(box);
  else ownLine(box);
  // Into an empty line too, not in its place: given a word, it joins them.
  const putLines = () => {
    const line = lineAt(box);
    if (line && !(line.textContent ?? "").replaceAll(REST, "") && !line.querySelector("img, a, [data-emoji], [contenteditable=false]")) {
      setKindOf(line, first.kind, first.quoted);
      setIndent(line, first.indent);
      document.execCommand("insertText", false, REST);
    }
    put(lines.map(lineHTML).join(""));
  };
  // And over all the words of one: they go first.
  const over = chosen ? [...box.children].find((line) => selection!.getRangeAt(0).intersectsNode(line)) : null;
  if (over instanceof HTMLElement) putOver(box, over, 2, () => (document.execCommand("delete"), putLines()));
  else putLines();
  return true;
}
