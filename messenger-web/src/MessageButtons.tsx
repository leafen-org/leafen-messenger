// What a bot's message has besides its words: buttons ("actions") — one
// pressed tells the workflow that sent it, or opens an address; not taken, a
// sign beside it says so — and a small line under it ("context"), such as who
// pressed which.
import { Fragment, useState, type ReactNode } from "react";

import { seen, type AskedLine } from "@leafen/shared-web/askedWords";
import { AskedWordsOf } from "./askedCard";
import * as I from "./icons";
import { MrkdwnText } from "./MessageText";
import { linkTarget } from "./mrkdwn";
import { linkTyped } from "./typedLinks";

type Element = { type?: string; text?: { text?: string } | string; value?: string; url?: string; style?: string; verbatim?: boolean; asked?: AskedLine };
type Block = { type?: string; elements?: Element[] };

const words = (element: Element) => (typeof element.text === "string" ? element.text : (element.text?.text ?? ""));
// A line's words in mrkdwn, its addresses written as words links unless kept verbatim.
const said = (element: Element) => (element.type === "mrkdwn" && !element.verbatim ? linkTyped(words(element)) : words(element));
// What a workflow's message says of a button that was off as it was pressed: its words, whoever's message it is.
const OFF = "messenger.buttonOff";
const LOOKS: Record<string, string> = { primary: " m-block-primary", danger: " m-block-danger" };

export function MessageButtons(props: { blocks: unknown; names: Record<string, string>; me: string; card?: boolean; onPress?: (value: string, label: string) => Promise<string | void> }) {
  const [going, setGoing] = useState(false);
  // The one pressed last, where it wasn't taken.
  const [refused, setRefused] = useState("");
  const blocks = Array.isArray(props.blocks) ? (props.blocks as Block[]) : [];
  const press = async (value: string, label: string) => {
    setGoing(true);
    setRefused("");
    const why = await props.onPress?.(value, label);
    if (why) setRefused(value);
    setGoing(false);
  };
  // What a line of the server's own card asks, in the screen's language where it says what it means (askedCard.tsx).
  const asked = (element: Element, sentence: ReactNode) =>
    element.asked && (props.card || element.asked.means === OFF)
      ? <AskedWordsOf line={element.asked} sentence={sentence} bold={element.asked.means === OFF ? new Set([seen(element.asked.of?.button?.name ?? "")]) : undefined} names={props.names} me={props.me} />
      : sentence;
  const button = (element: Element, at: number) => {
    const look = `m-block-button${LOOKS[element.style ?? ""] ?? ""}`;
    const target = element.url ? linkTarget(element.url) : undefined;
    if (target) return <a key={at} className={look} href={target} target="_blank" rel="noreferrer noopener">{asked(element, words(element))}</a>;
    const rests = going || !element.value || !props.onPress;
    return (
      <Fragment key={at}>
        <button type="button" className={look} disabled={rests} onClick={() => void press(element.value!, words(element))}>{asked(element, words(element))}</button>
        {element.value && refused === element.value && <I.Warning size={16} className="m-block-refused" />}
      </Fragment>
    );
  };
  return blocks.map((block, at) => {
    if (block?.type === "actions") return <div key={at} className="m-block-actions">{(block.elements ?? []).filter((one) => one.type === "button").map(button)}</div>;
    if (block?.type !== "context") return null;
    return <div key={at} className="m-block-context">{(block.elements ?? []).map((element, index) =>
      <Fragment key={index}>{asked(element, <MrkdwnText text={said(element)} names={props.names} me={props.me} />)}</Fragment>)}</div>;
  });
}
