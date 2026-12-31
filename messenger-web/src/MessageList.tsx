// A conversation's messages: days apart, one person's run of messages under one
// name, the lines the messenger writes, older and newer pages read as the list
// reaches its ends, and what came while the reader is further up, counted over
// it.
import { useEffect, useRef, useState, type MouseEvent, type ReactNode } from "react";

import { dayOf, type Day } from "./dayJump";
import { DayLine, DayRows, type DayWays } from "./DayLine";
import { useDaysRest, useDaysUnder } from "./daysUnder";
import { underClearOfCard } from "./earlyCard";
import { ReadFailed } from "./FailedLine";
import { FindPill, useGoneUp } from "./FindPill";
import { focusBox, pastLast } from "./focusPlaces";
import type { Jump } from "./listPlaces";
import { broadcast } from "./liveBus";
import * as I from "./icons";
import { Message, followsLast, when, type ShownMessage, type MessageActions } from "./Message";
import { useLinkAsks } from "./LinkAccessAsk";
import { newestCome, rowKey } from "./outgoing";
import { systemLines, worded } from "./SystemLine";
import { isNews } from "./quietLines";
import { useListPlace } from "./useListPlace";
import type { Words } from "./words";
import { clockShape } from "./myPrefs";
import { useCompact } from "./looksPrefs";
import { useNamed } from "./hidePeople";
import { aloudWords, SaidAloud } from "./SaidAloud";
import { useChannelLocked } from "./channelMark";
import "./messageKeys.css";

/** A read of a conversation that failed: why, where, and reading it again. */
export type ReadFailure = { why: string; at: "top" | "bottom"; again: () => void };

/** Where a conversation's new messages start: after which one, whether the
 * reader marked it so, and reading them all after all. */
export type NewFrom = { after: string; marked?: boolean; onRead: () => void };

export function MessageList(props: {
  t: Words;
  language: string;
  channelName: string;
  // An agent's code channel (its lines name it with no "#").
  codeChannel?: boolean;
  welcome: ReactNode;
  // What stands after the newest message, not one itself.
  after?: ReactNode;
  messages: ShownMessage[];
  // Whether the conversation's first message is shown (its welcome above
  // it), and reading the page before the oldest shown.
  start?: boolean;
  // A read that failed: said where its messages would be, with trying again.
  failure?: ReadFailure | null;
  onOlder?: () => Promise<void>;
  actions: MessageActions;
  names: Record<string, string>;
  scrollKey: string;
  highlight?: string;
  // A message to bring to the middle of the list once it is drawn (gone to
  // from elsewhere), whether newer messages are left to read below, and
  // reading them.
  jump?: Jump;
  behind?: boolean;
  onNewer?: () => Promise<void>;
  // Another day of it asked for, where it isn't the App that brings it (useOpeners.ts).
  onDay?: (day: Day) => void;
  // A search of it begun, where it is a channel's own list: offered to who goes far up in it (FindPill.tsx).
  onFind?: () => void;
  // The newest message seen: the list in front of the reader, at its end.
  onSeen?: (ts: string) => void;
  // The list coming before the reader, and leaving the screen for something else (seen.ts).
  onShown?: (on: boolean) => void;
  // The read message the "새 항목" line comes after, and the line seen.
  newLine?: NewFrom;
  onLineSeen?: () => void;
  // The conversation shown, read as its messages come before the reader, and
  // whose links the reader puts in it are asked about (LinkAccessAsk), each
  // question after its message.
  channel?: string;
}) {
  const { t, language, channelName, welcome, messages, actions, names, scrollKey, highlight, onOlder, jump, behind, onNewer } = props;
  // Its beginning is shown only when it is known to be reached.
  const start = props.start ?? false;
  const failed = props.failure;
  const failedLine = failed && <ReadFailed t={t} why={failed.why} words={t("readFailed")} onRetry={failed.again} />;
  const clock = new Intl.DateTimeFormat(language, clockShape());
  const place = useListPlace({ messages, key: scrollKey, me: actions.me, start, behind: Boolean(behind), jump, onOlder, onNewer, onSeen: props.onSeen, onShown: props.onShown,
    channel: props.channel, onMoved: (by) => goneUp.moved(by) });
  const goneUp = useGoneUp(place.box, scrollKey, jump?.n);
  // 환경설정 › 메시지 및 미디어 › 테마: 컴팩트 — no pictures, each line "time name words".
  const compact = useCompact();
  // 환경설정 › 비공개 및 가시성 › 숨긴 사람: their coming and going, as any
  // line naming them, says "name hidden"; what they write is covered
  // (Message.tsx).
  const named = useNamed(t, language, actions.me);
  const covered = named.covered;
  const asks = useLinkAsks({ t, channel: props.channel ?? "", names, clock });
  // A private channel's lines name it with a lock, those before it was made so too.
  const locked = useChannelLocked(props.channel ?? "");
  // The newest message, told a screen reader as it comes (SaidAloud.tsx) —
  // of a person the reader hid, not: heard of nowhere, as no notice is.
  const newest = behind ? undefined : newestCome(messages);
  const ways = waysOf(messages, start, Boolean(behind));
  const onDay = props.onDay ?? ((day: Day) => broadcast({ type: "open_day", channel: scrollKey, day }));
  const days: { key: string; at?: number; rows: ReactNode[] }[] = [{ key: "before", rows: [] }];
  let rows = days[0].rows;
  let lastDay = "";
  let last: ShownMessage | null = null;
  let lineDrawn = false;
  const drawLine = systemLines({ t, language, names: named.names(names), me: actions.me ?? "", channelName, channel: props.channel, code: props.codeChannel, locked, clock, actions,
    rootOf: (shown) => messages.find((one) => one.ts === shown.thread) });
  for (const message of messages) {
    // No line before what is nothing to read, nor what the reader wrote (quietLines.ts).
    if (props.newLine && !lineDrawn && Number(message.ts) > Number(props.newLine.after) && isNews(message, actions.me)) {
      rows.push(<NewLine key="new-line" t={t} here={place.here} onSeen={props.onLineSeen} />);
      lineDrawn = true;
    }
    const at = when(message.ts);
    const day = at.toDateString();
    if (day !== lastDay) {
      days.push({ key: day, at: dayOf(Number(message.ts)), rows: (rows = []) });
      rows.push(
        <DayLine key={`day-${day}`} t={t} language={language} at={at} ways={ways} onDay={onDay} />,
      );
      lastDay = day;
      last = null;
    }
    if (drawLine(message, rows)) {
      last = null;
      continue;
    }
    const shown = worded(t, names, message, actions.me);
    const follows = followsLast(last, shown);
    rows.push(
      <Message
        key={rowKey(message)}
        t={t}
        language={language}
        message={shown}
        follows={follows}
        actions={actions}
        names={names}
        highlighted={highlight === message.ts}
        root={shown.subtype === "thread_broadcast" ? (messages.find((one) => one.ts === shown.thread) ?? shown.root) : undefined}
      />,
    );
    last = shown;
    // Asked of its links, the question stands right after it.
    const asked = asks.get(message.ts);
    if (asked) {
      rows.push(...asked);
      last = null;
    }
  }
  const marked = place.below === 0 && props.newLine?.marked ? messages.filter((one) => !one.sending && !one.ephemeral && Number(one.ts) > Number(props.newLine?.after)).length : 0;
  // What came is told of before the search is offered.
  const finds = goneUp.on && marked === 0 && place.below === 0 && props.onFind;
  useDaysUnder(place.box, marked > 0 || place.below > 0 || Boolean(finds), messages);
  useDaysRest(place.box, messages);
  return (
    <div className="m-list" ref={underClearOfCard}>
      <div className={`m-messages${compact ? " m-compact-theme" : ""}`} role="list" ref={place.box} onScroll={place.onScroll} onKeyDown={pastLast}>
        <div className="m-messages-end" />
        {failed?.at === "top" ? failedLine : start ? welcome : <div className="m-older" data-more="above" aria-busy="true" />}
        {days.map((one) => one.rows.length > 0 && <DayRows key={one.key} day={one.at}>{one.rows}</DayRows>)}
        {!behind && props.after}
        {failed?.at === "bottom" ? failedLine : behind && <div className="m-older" data-more="below" aria-busy="true" />}
        <div ref={place.end} className="m-messages-foot" />
      </div>
      <SaidAloud
        key={scrollKey}
        newest={newest ? { ts: newest.ts, mine: newest.user === actions.me, words: covered(newest.user) ? "" : aloudWords(t, newest, names, { name: channelName, code: props.codeChannel }) } : null}
      />
      {finds && <FindPill t={t} onFind={finds} onClose={(event) => intoOwnBox(event, goneUp.close)} />}
      {marked > 0 && <MarkedPill t={t} count={marked} onClose={props.newLine?.onRead} />}
      {place.below > 0 && (
        <div className="m-new-below">
          <button type="button" onClick={place.toNew}>
            <I.ArrowDown size={14} />
            {t("newMessages", { count: place.below })}
          </button>
          <button type="button" aria-label={t("markAsRead")} onClick={(event) => intoOwnBox(event, place.dismiss)}>
            <I.Close size={12} />
          </button>
        </div>
      )}
    </div>
  );
}

// All of it read by a pill's ✕, one goes on to write in the conversation it is of.
function intoOwnBox(event: MouseEvent, read?: () => void) {
  const where = event.currentTarget.closest(".m-split-pane") ? "split" : "conversation";
  read?.();
  focusBox(where);
}

// Known only of what is read here: its newest day is what the menu's first line leads to already.
function waysOf(messages: ShownMessage[], start: boolean, behind: boolean): DayWays {
  const day = (one: ShownMessage | undefined) => (one ? when(one.ts).toDateString() : "");
  const now = new Date();
  const name = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1).toDateString();
  const first = messages[0], last = messages.at(-1);
  // Something was said before today: with nothing yesterday, it leads to the day nearest before.
  const before = !start || (first !== undefined && when(first.ts) < new Date(now.getFullYear(), now.getMonth(), now.getDate()));
  return {
    yesterday: (behind || day(last) !== name) && before,
    beginning: !start || behind || day(first) !== day(last),
  };
}

/** The pill over a conversation a message was marked unread in: to the first
 * of its new messages, whichever way that is, or all of it read. */
function MarkedPill({ t, count, onClose }: { t: Words; count: number; onClose?: () => void }) {
  const own = useRef<HTMLDivElement>(null);
  const [above, setAbove] = useState(false);
  const lineOf = () => own.current?.parentElement?.querySelector<HTMLElement>('[data-ts="new-line"]');
  useEffect(() => {
    const line = lineOf();
    if (!line) return;
    const watch = new IntersectionObserver(([seen]) => seen && setAbove(!seen.isIntersecting && seen.boundingClientRect.top < (seen.rootBounds?.top ?? 0) + 1), { root: line.closest(".m-messages") });
    watch.observe(line);
    return () => watch.disconnect();
  }, [count]);
  return (
    <div className="m-new-below" ref={own}>
      <button type="button" onClick={() => lineOf()?.scrollIntoView({ block: "start" })}>
        {above ? <I.ArrowUp size={14} /> : <I.ArrowDown size={14} />}
        {t("newMessages", { count })}
      </button>
      <button type="button" aria-label={t("markAsRead")} onClick={(event) => intoOwnBox(event, onClose)}>
        <I.Close size={12} />
      </button>
    </div>
  );
}

/** The "새 항목" line over what the reader hasn't read yet; seen, said, while its list is before them (here). */
function NewLine({ t, here: front, onSeen }: { t: Words; here: boolean; onSeen?: () => void }) {
  const line = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const here = line.current;
    if (!here || !front || !onSeen) return;
    const watch = new IntersectionObserver((seen) => seen.some((one) => one.isIntersecting) && (watch.disconnect(), onSeen()));
    watch.observe(here);
    return () => watch.disconnect();
  }, [front]);
  return (
    <div ref={line} className="m-new-line" data-ts="new-line" role="separator">
      <span>{t("newItems")}</span>
    </div>
  );
}
