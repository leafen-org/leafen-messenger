// When a message was sent, wherever its time shows — beside its writer, in the
// gutter of one under another, on a found or a forwarded one's card: its day
// and its time to the second are said over it, and it is the message's own
// link: pressed, the message is gone to, and the browser opens it in another
// tab or copies its address as any link's. Of what no link leads to — a
// comment, one still on its way — it is words.
import type { MouseEvent, ReactNode } from "react";

import { messageLink } from "./address";
import { dayAndClock } from "./threadTime";
import type { Words } from "./words";
import "./sentTime.css";

/** The message a time leads to: a reply's thread with it, where it is gone to in it. */
export type SentIn = { channel: string; ts: string; thread?: string };

export function SentTime(props: { t: Words; language: string; at: Date; to?: SentIn; className?: string; onGo?: () => void; children: ReactNode }) {
  const { at, to, className = "m-time", onGo } = props;
  const whole = dayAndClock(props.t, props.language, at, true);
  if (!to?.channel) return <span className={className} title={whole}>{props.children}</span>;
  // Where the screen has its own way to it (a search's results stay beside it), a plain press takes that.
  const go = onGo && ((event: MouseEvent) => {
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    onGo();
  });
  return <a className={`${className} m-sent-link`} href={messageLink(to.channel, to.ts, to.thread)} title={whole} onClick={go}>{props.children}</a>;
}
