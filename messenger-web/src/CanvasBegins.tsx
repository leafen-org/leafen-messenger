// How a canvas begins, on the cards of it: drawn from the server's HTML of it
// (parsed, never put on the page), so its words are the ones written — no sign
// Markdown keeps them by — and its pictures are seen. What the reader can't
// open of it leaves no room. Its first lines alone are kept (canvasBeginning.ts).
import { Children, Fragment, useMemo, type ReactNode } from "react";

import { messageLink } from "./address";
import { useCardFile } from "./cardFile";
import { chipDay, dayOf } from "./canvas/dayWords";
import * as I from "./icons";
import { CodeBlock } from "./MessageText";
import { MessageMention } from "./MessageMention";
import { linkTarget, SlackText } from "./mrkdwn";
import { Picture } from "./OutsidePicture";
import { UserMention } from "./UserMention";
import type { Words } from "./words";
import "./canvasBegins.css";

type Who = { t: Words; language: string; names: Record<string, string>; me: string; channelName: (id: string) => string | undefined };
// id: the canvas, by which its files are read.
type Of = Who & { id: string };
type Line = (words: ReactNode) => ReactNode;

// Its people and channels stand in its words as a message's do.
const named = (words: string, channelName: Who["channelName"]) =>
  words.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/&lt;(@[UW][A-Z0-9]+|#C[A-Z0-9]+)&gt;/g, (_, one: string) => {
    const channel = one.startsWith("#") ? channelName(one.slice(1)) : undefined;
    return `<${one}${channel ? `|${channel}` : ""}>`;
  });

/** A file in it: a picture seen, any other by its name (line: as it stands in its line); one that is gone, or not the reader's to see, not at all. */
function FileIn({ file: id, alt, of, line }: { file: string; alt: string; of: Of; line: Line }) {
  const file = useCardFile(id, of.id);
  if (!file) return null;
  if (file.mimetype.startsWith("image/") && file.url) {
    const [wide, high] = file.pixels ?? [];
    return <Picture address={file.url} alt={alt || file.title} width={wide} height={high} draggable={false} />;
  }
  return line(<span className="m-mention m-given-mention">{file.list ? <I.ListTable size={14} /> : file.canvas ? <I.Canvas size={14} /> : <I.File size={14} />}{file.title || of.t(file.list ? "untitledList" : "untitled")}</span>);
}

// What stands in a canvas's HTML as a picture: a day, a person, a message, a
// value or a place to fill, a file, a page of the web — or a picture, which
// stands by itself: one alone in its line that isn't seen leaves no line.
function Shown({ at, alt, of, alone }: { at: string; alt: string; of: Of; alone?: boolean }): ReactNode {
  const line: Line = (words) => (alone ? <p dir="auto">{words}</p> : words);
  const [, kind, rest = ""] = /^(slack_date:|canvas_variable:|canvas_placeholder:|@|#)(.*)$/.exec(at) ?? [];
  if (kind === "slack_date:") {
    const day = dayOf(rest);
    return line(day ? chipDay(of.t, of.language, day) : rest);
  }
  if (kind === "canvas_variable:") return line(<span className="m-var">{"{} "}{alt}</span>);
  if (kind === "canvas_placeholder:") return line(<span className="m-dim">{alt}</span>);
  if (kind === "@") return line(<UserMention id={rest} name={of.names[rest] ?? rest} me={of.me} />);
  if (kind === "#") {
    const [channel = "", ts = ""] = rest.split("/");
    return line(<MessageMention url={messageLink(channel, ts)} names={of.names} me={of.me} />);
  }
  if (/^F[A-Z0-9]+$/.test(at)) return <FileIn file={at} alt={alt} of={of} line={line} />;
  // As the server tells them apart: a page of the web has no words of its own.
  if (alt || /\.(png|jpe?g|gif|webp|svg|avif|bmp)([?#]|$)/i.test(at)) return <Picture address={at} alt={alt} draggable={false} />;
  const target = linkTarget(at);
  return line(target ? <a href={target} dir="ltr" target="_blank" rel="noreferrer noopener">{at}</a> : at);
}

// The parts of a canvas whose own lines are parts too: the breaks between them are its HTML's.
const HOLDS = new Set(["BODY", "DIV", "UL", "OL", "BLOCKQUOTE", "TABLE", "THEAD", "TBODY", "TR"]);

function inside(whole: Element, of: Of): ReactNode {
  const parts = HOLDS.has(whole.tagName) ? [...whole.childNodes].filter((part) => !(part instanceof Text) || part.data.trim()) : [...whole.childNodes];
  return Children.toArray(parts.map((part, key) => <Fragment key={key}>{drawn(part, of)}</Fragment>));
}

const picture = (part: Element, of: Of, alone = false) => <Shown at={part.getAttribute("src") ?? ""} alt={part.getAttribute("alt") ?? ""} of={of} alone={alone} />;

function drawn(part: Node, of: Of): ReactNode {
  if (part instanceof Text) return <SlackText text={named(part.data, of.channelName)} names={of.names} me={of.me} />;
  if (!(part instanceof Element)) return null;
  const words = () => inside(part, of);
  switch (part.tagName) {
    case "P": {
      const only = part.childNodes.length === 1 && part.firstElementChild;
      return only && only.tagName === "IMG" ? picture(only, of, true) : <p dir="auto">{words()}</p>;
    }
    case "H1":
    case "H2":
    case "H3":
      return <p dir="auto"><strong>{words()}</strong></p>;
    case "STRONG":
      return <strong>{words()}</strong>;
    case "EM":
      return <em>{words()}</em>;
    case "DEL":
      return <s>{words()}</s>;
    case "CODE":
      return <code className="m-rt-code">{part.textContent}</code>;
    case "PRE":
      return <CodeBlock code={(part.textContent ?? "").replace(/\n$/, "")} />;
    case "BR":
      return <br />;
    case "HR":
      return <div role="separator" className="m-rt-divider" />;
    case "BLOCKQUOTE":
      return <blockquote className="m-rt-quote">{words()}</blockquote>;
    case "UL":
      return <ul data-boxes={part.querySelector(":scope > li > input") ? "" : undefined}>{words()}</ul>;
    case "OL":
      return <ol start={Number(part.getAttribute("start") ?? 1)}>{words()}</ol>;
    case "LI":
      return <li dir="auto">{words()}</li>;
    case "INPUT":
      return part.hasAttribute("checked") ? "☑" : "☐";
    case "TABLE":
      return <table><tbody>{words()}</tbody></table>;
    case "TR":
      return <tr>{words()}</tr>;
    case "TH":
    case "TD": {
      const Cell = part.tagName === "TH" ? "th" : "td";
      return <Cell dir="auto" colSpan={Number(part.getAttribute("colspan") ?? 1)} rowSpan={Number(part.getAttribute("rowspan") ?? 1)}>{words()}</Cell>;
    }
    case "DIV":
      return <div className={part.hasAttribute("data-callout") ? "m-begins-callout" : part.hasAttribute("data-columns") ? "m-begins-columns" : undefined}>{words()}</div>;
    case "A": {
      const href = part.getAttribute("href") ?? "", target = linkTarget(href);
      return target ? <a href={target} dir={part.textContent === href ? "ltr" : undefined} target="_blank" rel="noreferrer noopener">{words()}</a> : words();
    }
    case "IMG":
      return picture(part, of);
  }
  return words();
}

export function CanvasBegins({ html, ...of }: { html: string } & Of) {
  const body = useMemo(() => new DOMParser().parseFromString(html, "text/html").body, [html]);
  return <div className="m-canvas-begins">{inside(body, of)}</div>;
}
