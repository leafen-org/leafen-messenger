// One message: its sender and time, its words, files, link previews, reactions
// and replies under it, the tools that come over it, and editing it in place.
import { copyText } from "@leafen/shared-web/copyText";
import { aheadKey } from "@leafen/shared-web/readingSides";
import { memo, useContext, useState, type KeyboardEvent, type MouseEvent } from "react";

import { BotWord } from "./BotWord";
import { useReacts, useStays } from "./channelRules";
import { emojiChar, useEmojiNames } from "./emoji";
import { useOwnEmoji } from "./EmojiFace";
import type { Card } from "./kit/MessageKit";
import { KitPlaceContext } from "./kit/screen";
import type { Preview } from "./LinkPreview";
import type { MessageActions } from "./messageActionsType";
import type { ShownFile } from "./MessageFiles";
import { serversCard } from "./askedCard";
import { ARRIVED, drawnAs, MessageParts, NoMoreArrivals } from "./MessageParts";
import { useMessageName } from "./messageReading";
import * as I from "./icons";
import { letterKey } from "./keyboardLayout";
import { markerOf } from "./MessageMarker";
import { useRights } from "./messageRights";
import { menuAsked, stepRow } from "./messageRows";
import { ThreadLink } from "./ThreadLink";
import { wordsSaid } from "./wordsSaid";
import { useMessageEdit } from "./useMessageEdit";
import { focusThread, PINNED, Tools, type Asked } from "./MessageTools";
import { Reactions } from "./Reactions";
import { richBlocks } from "./richtext";
import type { Room } from "./huddle/picks";
import { HuddleInThreadLine, HuddleLine, HuddleReply } from "./huddle/HuddleBits";
import { LeftLine } from "./LeftLine";
import type { Assisted } from "./kit/Talk";
import { RepliedTo, type AlsoIn } from "./Broadcast";
import { jumboText } from "./jumboText";
import { MrkdwnText, RichBlocks } from "./MessageText";
import { useHold } from "./phone";
import { ExternalMark, StatusEmoji } from "./Presence";
import { MESSENGER } from "./ui";
import { WriterFace } from "./WriterFace";
import { SenderName } from "./SenderName";
import { SentTime } from "./SentTime";
import type { ReminderNote } from "./remind";
import type { CodeChannel } from "./codeChannels";
import { ScreenBoundary } from "./ScreenBoundary";
import type { MessageAgentView } from "./messagesWire.generated";
import type { Words } from "./words";
import { clockShape, useDrawnBy, useMyPref } from "./myPrefs";
import { CoveredWords, mentionsMe, useCovered } from "./hidePeople";
import type { BridgeSaid } from "./BridgeLine";
import { MovedLine, type Moved } from "./MovedLine";
import { ViaMark } from "./ViaMark";
import { reminderWords, type ReminderSaid } from "./ReminderLine";

export type ShownReaction = { name: string; users: string[]; count: number };
export type ShownMessage = {
  ts: string;
  // The ID its sender's screen gave it, and whether it is still on its way
  // to the server (outgoing.ts): nothing can be done to it yet.
  client?: string;
  sending?: boolean;
  // One an earlier page left on its way (leftSends.ts): it waits to go, or
  // wasn't sent, and why the server didn't take it.
  left?: "waits" | "not";
  refused?: string;
  user: string;
  name: string;
  text: string;
  subtype?: string;
  edited?: boolean;
  // The bot it is from — a workflow's (Wf…) or an app's —, the name and
  // picture an app posted it under, and the app's attachments; shown to the
  // reader alone, kept nowhere.
  bot?: string;
  under?: { name?: string; emoji?: string; image?: string };
  // The app installed on the server that wrote it for its writer.
  via?: string;
  viaApp?: string;
  // An administrators' rule hid what it says.
  hidden?: boolean;
  // An archiving line that is for good (a copy cut off from its host).
  frozen?: boolean;
  cards?: Card[];
  ephemeral?: boolean;
  // What a reminder note of the bot's offers.
  note?: ReminderNote;
  reactions?: ShownReaction[];
  // The thread it begins or is a reply in.
  thread?: string;
  replyCount?: number;
  replyUsers?: string[];
  latestReply?: string;
  /** Of a thread's first message: whether the reader follows it, how far they read it, and whether replies wait. */
  followed?: boolean;
  threadRead?: string;
  threadUnread?: boolean;
  // The message that began its thread, of a reply also sent to the conversation.
  root?: ShownMessage;
  inviter?: string;
  /** Who took them out of the channel, on the line that says they left. */
  remover?: string;
  // A canvas tab's update line: the canvas, its title then, who updated it.
  canvas?: string;
  canvas_title?: string;
  // The tabs an agent added to its code channel, one's line.
  agentViews?: MessageAgentView[];
  editors?: string;
  retention_days?: string;
  pinnedBy?: string;
  saved?: boolean;
  // A system message's fields: a channel's new topic, description or name.
  fields?: Record<string, string>;
  // Its rich text blocks, as the Web API's message carries them.
  blocks?: unknown;
  // The conversation with an app it begins.
  talk?: Assisted;
  // The huddle it stands for.
  room?: Room;
  // The bot's line that history moved here or from here (MovedLine.tsx), or
  moved?: Moved;
  bridge?: BridgeSaid; // of a bridged channel (BridgeLine.ts), or that
  reminder?: ReminderSaid; // a channel's reminder was set or came (ReminderLine.tsx).
  // What it forwards, as it was when forwarded. The code channels made from it
  // (CodeChannelCard.tsx).
  codeChannels?: CodeChannel[];
  // Its links' previews (the Web API's unfurl attachments).
  previews?: Preview[];
  // Its files (the Web API's file objects).
  files?: ShownFile[];
  shared?: SharedOriginal[];
  // Someone's contact it shares (ContactCard.tsx).
  contact?: SharedContact;
  // A section of their sidebar it shares, by its ID (SharedSectionCard.tsx).
  section?: string;
};
export type SharedContact = { id?: string; name: string; org: string };
export type SharedOriginal = {
  channelID: string;
  channelName?: string;
  ts: string;
  author: string;
  authorName: string;
  text: string;
  blocks?: unknown;
  private: boolean;
  // Brought over with the message, from another service.
  brought?: boolean;
  // Posted in a thread there.
  reply?: boolean;
  files?: ShownFile[];
  // What an app put in it beside its blocks, the name and picture it wrote it under, and someone's contact it shares.
  cards?: Card[];
  under?: ShownMessage["under"];
  contact?: SharedContact;
  // What the message forwarded itself forwarded.
  carried?: SharedOriginal[];
};

export type { MessageActions };

/** An emoji by its name, as its character; one the messenger lacks as :name:. */
export function emojiOf(name: string): string {
  return emojiChar(name) ?? `:${name}:`;
}

// A message's time as a Date: its ts is seconds and microseconds.
export function when(ts: string): Date {
  return new Date(Math.floor(Number(ts) * 1000));
}

export function dayLabel(t: Words, language: string, day: Date): string {
  const today = new Date();
  const yesterday = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1);
  if (day.toDateString() === today.toDateString()) return t("today");
  if (day.toDateString() === yesterday.toDateString()) return t("yesterday");
  return new Intl.DateTimeFormat(language, { ...(day.getFullYear() === today.getFullYear() ? {} : { year: "numeric" }), month: "long", day: "numeric", weekday: "long" }).format(day);
}

// Messages from one person within five minutes of each other, with nothing
// else between, show under one name.
export const GROUP_GAP = 5 * 60 * 1000;

/** Whether a message shows under the one drawn before it (null after a day
 * line or any other row): the same person's under the same name and picture
 * (an app may post under others), within GROUP_GAP, neither one a deleted
 * message's mark nor the first of a thread, which stands by itself. */
export function followsLast(last: ShownMessage | null, message: ShownMessage): boolean {
  if (last?.replyCount || message.replyCount) return false;
  if (last === null || last.user !== message.user || last.subtype === "tombstone" || message.subtype === "tombstone" || message.subtype === "thread_broadcast") return false;
  if (postedAs(last) !== postedAs(message)) return false;
  return when(message.ts).getTime() - when(last.ts).getTime() < GROUP_GAP;
}

// The name and picture a message was posted under, where not its writer's,
// and the app that wrote it for them: what they wrote themselves has a head of
// its own beside what an app did, so neither is taken for the other.
const postedAs = (message: ShownMessage) => [message.under?.name ?? "", message.under?.emoji ?? "", message.under?.image ?? "", message.via ?? "", message.viaApp ?? ""].join("\n");

type MessageProps = {
  t: Words;
  language: string;
  message: ShownMessage;
  follows: boolean;
  actions: MessageActions;
  names: Record<string, string>;
  highlighted?: boolean;
  // One of a person the reader hid, shown all the same: not who they are.
  unnamed?: boolean;
  // A reply also sent: its thread's first message (in the conversation), or
  // the conversation it was also sent to (in the thread).
  root?: ShownMessage;
  alsoIn?: AlsoIn;
  // When it was sent, said in the words of where it stands: a thread, the pinned messages.
  sent?: string;
  // Among the pinned messages alone: no pin's mark, nor what a reply also sent answers.
  amongPins?: boolean;
};

// Whether nothing a message shows has changed.
const same = (was: MessageProps, is: MessageProps) =>
  (Object.keys({ ...was, ...is }) as (keyof MessageProps)[]).every((key) =>
    key === "alsoIn" ? was.alsoIn?.channel === is.alsoIn?.channel && was.alsoIn?.kind === is.alsoIn?.kind : Object.is(was[key], is[key]),
  );

/** A message, wherever it stands, drawn again only as it changes; one of a
 * person the reader hid is covered until they ask to see it, its writer
 * never named. */
export const Message = memo(function Message(props: MessageProps) {
  const { t, message, actions, names } = props;
  const covered = useCovered(actions.me);
  const [seen, setSeen] = useState(false);
  if (!covered(message.user)) return <WholeMessage {...props} />;
  if (seen) return <WholeMessage {...props} unnamed message={{ ...message, name: t("hiddenPerson"), under: undefined }} names={{ ...names, [message.user]: t("hiddenPerson") }} />;
  const when = new Intl.DateTimeFormat(props.language, clockShape()).format(new Date(Number(message.ts) * 1000));
  return (
    <div className="m-message m-covered" role="listitem" tabIndex={-1} data-ts={message.ts}>
      <CoveredWords t={t} when={when} mentions={mentionsMe(message.text, actions.me)} onShow={() => setSeen(true)} />
    </div>
  );
}, same);

function WholeMessage(props: MessageProps) {
  const { t, language, message, follows, actions, names, highlighted } = props;
  const covered = useCovered(actions.me);
  // What a key or a right-click asked of the message's tools: its emoji picker, deleting, its menu.
  const [asked, setAsked] = useState<Asked>(null);
  const held = useHold(() => setAsked("menu"));
  // What its words and times are drawn by, where no part of it asks itself.
  useDrawnBy();
  useOwnEmoji();
  useEmojiNames();
  const clock = new Intl.DateTimeFormat(language, clockShape());
  const at = when(message.ts);
  const tombstone = message.subtype === "tombstone";
  const broadcastReply = message.subtype === "thread_broadcast" && Boolean(message.thread);
  // 환경설정 › 메시지 및 미디어: emoji alone shown big (on as it comes).
  const jumbo = useMyPref("emoji_jumbo") !== "false" && useMyPref("emoji_plain") !== "true";
  // A person's name as the workspace knows it now (a newcomer's arrives a
  // moment after their first line).
  // The bot's own line (a channel's reminder come) is the messenger's.
  const slackbot = message.user === MESSENGER;
  const who = slackbot ? t("systemName") : message.under?.name || names[message.user] || message.name;
  // What an app drew stands in place of the message's words.
  const as = drawnAs(message);
  const channel = useContext(KitPlaceContext)?.channel ?? "";
  const stays = useStays(channel), reacts = useReacts(channel);
  const may = useRights(message, actions);
  const { editing, edit, editor } = useMessageEdit({ t, language, message, names, actions, to: may.toChannel && !broadcastReply ? may.channel : undefined, channel: may.channel, may: may.edit });
  const body = editor ?? (
    <>
      {message.hidden && <div className="m-text m-tombstone">{t("hiddenByRule")}</div>}
      {!message.hidden && (tombstone || as.words) && (
        <div className={`m-text${tombstone ? " m-tombstone" : ""}${!tombstone && jumbo && jumboText(message.text) ? " m-jumbo" : ""}`}>
          {tombstone ? (
            t("deleted")
          ) : (
            <ScreenBoundary t={t} card of={message}>
              {message.moved ? <MovedLine t={t} moved={message.moved} names={names} />
              : message.reminder ? <span>{reminderWords(t, message.reminder, when(message.ts))}</span>
              : richBlocks(message.blocks).length > 0 ? (
                <RichBlocks blocks={richBlocks(message.blocks)} names={names} me={actions.me} card={serversCard(message)} shares />
              ) : (
                <span className={message.subtype === "me_message" ? "m-me-message" : undefined}><MrkdwnText text={message.text} names={names} me={actions.me} /></span>
              )}
              {message.subtype === ARRIVED && message.user !== actions.me && <NoMoreArrivals t={t} />}
            </ScreenBoundary>
          )}
          {message.edited && !tombstone && <span className="m-edited"> {t("edited")}</span>}
        </div>
      )}
      {!tombstone && (
        <MessageParts t={t} language={language} message={message} names={names} actions={actions} channel={channel} sender={who} at={at}
          kit={as.kit} buttons={as.buttons} />
      )}
      <LeftLine t={t} message={message} actions={actions} />
      <Reactions t={t} message={message} actions={actions} onMore={(by) => setAsked({ react: by.getBoundingClientRect() })} />
      <ThreadLink t={t} language={language} message={message} actions={actions} names={names} />
    </>
  );
  const tools = !editing && !tombstone && !message.ephemeral && !message.sending && (
    <Tools t={t} language={language} message={message} actions={actions} may={may} onEdit={edit} asked={asked} onAsked={() => setAsked(null)} offers={props.amongPins ? PINNED : undefined} />
  );
  // A thread's first message of a person the reader hid isn't said over a reply to it.
  const saidRoot = covered(props.root?.user) ? undefined : props.root;
  const [name, focusing] = useMessageName(message, { t, language, names, who, me: actions.me, draft: actions.threadDraftAt?.(message.ts), todo: Boolean(actions.todoAt?.(message.ts)), root: saidRoot });
  // What its time leads to: a reply where it stands among its thread's, one shown in the conversation too there.
  const replies = message.thread && (message.subtype !== "thread_broadcast" || !actions.onThread) ? message.thread : undefined;
  const own = tombstone || message.sending || message.left || message.ephemeral ? undefined : { channel: actions.channelOf?.(message.ts) ?? "", ts: message.ts, thread: replies };
  const marked = markerOf({ t, language, message, actions, names, pins: !props.amongPins, also: broadcastReply ? props.alsoIn : undefined });
  const className = ["m-message", follows && "m-follow", editing && "m-editing", highlighted && "m-highlight", marked?.lit, message.left && "m-left"].filter(Boolean).join(" ");
  const marker = marked?.marker;
  if (message.subtype === "huddle_thread" && message.room)
    return <HuddleLine t={t} room={message.room} channel={message.room.channels[0] ?? ""} me={actions.me} names={names} when={clock.format(at)} />;
  // One begun in a thread: in a thread its reply, elsewhere its conversation's line.
  if (message.subtype === "thread_broadcast" && message.room)
    return actions.onThread ? (
      <HuddleInThreadLine t={t} room={message.room} root={props.root ?? message.root} names={names} me={actions.me} when={clock.format(at)} ts={message.ts}
        onOpen={() => actions.onThread?.(message.thread ?? "")} />
    ) : <HuddleReply t={t} room={message.room} me={actions.me} names={names} when={clock.format(at)} ts={message.ts} also={props.alsoIn} />;
  // A message with the focus: ↑↓ to the one before or after, E edit, Delete
  // delete (one's own), R react, T or → its thread, P pin, F forward, A to-do,
  // ⇧⌘S save, U unread from it, M remind, V add to a list, L copy its link, ⌘C
  // copy its words.
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.target !== event.currentTarget) return;
    const key = letterKey(event);
    const run = (action: () => void) => {
      event.preventDefault();
      action();
    };
    if (event.key === "ArrowUp" || event.key === "ArrowDown") {
      run(() => stepRow(event.currentTarget, event.key === "ArrowUp" ? -1 : 1));
      // One still on its way, or gone, is only gone past.
    } else if (tombstone || message.sending) return;
    else if (event.metaKey && event.shiftKey && key === "s") run(() => actions.onSave(message.ts, !message.saved));
    // Its words copied where nothing on the screen is chosen to be.
    else if ((event.metaKey || event.ctrlKey) && !event.altKey && !event.shiftKey && key === "c" && message.text && window.getSelection()?.isCollapsed !== false)
      run(() => void copyText(wordsSaid(message, names)));
    else if (event.metaKey || event.ctrlKey || event.altKey) return;
    else if (key === "r" && !reacts || stays && (key === "e" || key === "p" || key === "u" && stays === "archived")) return;
    else if (key === "e" && may.edit) run(edit);
    else if ((event.key === "Delete" || event.key === "Backspace")) run(() => setAsked("delete"));
    else if (key === "r") run(() => setAsked("react"));
    else if ((key === "t" || event.key === aheadKey()) && actions.onThread) run(() => (actions.onThread?.(message.ts), focusThread(message.ts)));
    else if (key === "p") run(() => (message.pinnedBy ? setAsked("unpin") : actions.onPin(message.ts, true)));
    else if (key === "l" && actions.onCopyLink) run(() => actions.onCopyLink?.(message.ts));
    else if (key === "u" && actions.onMarkUnread) run(() => actions.onMarkUnread?.(message.ts));
    else if (key === "f" && actions.onForward) run(() => actions.onForward?.(message));
    else if (key === "m" && actions.onRemind) run(() => setAsked("remind"));
    else if (key === "v" && message.text) run(() => setAsked("list"));
    else if (key === "a" && actions.onRemind) run(() => actions.onRemind?.(message.ts, actions.todoAt?.(message.ts) ? null : undefined));
  };
  const root = { className, role: "listitem", tabIndex: -1, "data-ts": message.ts, "data-edits": may.edit || undefined, "aria-label": name, ...focusing, onKeyDown, ...(tools ? held : {}),
    // Its menu, at the pointer.
    onContextMenu: (event: MouseEvent<HTMLDivElement>) => {
      const at = tools ? menuAsked(event) : null;
      if (at) setAsked(at);
    },
    // ⌥ and a press: unread from it on, as U.
    onClick: (event: MouseEvent<HTMLDivElement>) => {
      if (!event.altKey || !tools || !actions.onMarkUnread || (event.target as HTMLElement).closest("a, button, input, [contenteditable]")) return;
      event.preventDefault();
      // The press leaves no keys on it: read by Esc right after, it has no ring round it.
      event.currentTarget.blur();
      actions.onMarkUnread(message.ts);
    } };
  if (follows) {
    return (
      <div {...root}>
        {marker}
        {/* The hour alone; its half of the day beside it where every message says its time in the gutter. */}
        <SentTime t={t} language={language} at={at} to={own} className="m-follow-time">{clock.format(at).split(/(\p{Nd}.*\p{Nd})/u).map((part, index) => (index === 1 ? part : part && <span key={index}>{part}</span>))}</SentTime>
        <div>{body}</div>
        {tools}
      </div>
    );
  }
  return (
    <div {...root}>
      {marker}
      <WriterFace under={message.under} name={who} size={36} id={props.unnamed ? undefined : message.user} bot={message.bot} menu={!message.bot} />
      {/* Edited in place, the box stands where its name and words did. */}
      {editing ? <div>{body}</div> : <div>
        {tombstone ? <span className="m-sender" /> : <SenderName id={props.unnamed ? undefined : message.user} bot={message.bot} who={who} />}
        {message.bot && !slackbot && !tombstone && <BotWord t={t} bot={message.bot} user={message.user} />}
        {message.subtype === "slackbot_response" && (
          <span className="m-auto-info" role="img" title={t("autoSetBy")} aria-label={t("autoSetBy")}><I.Info size={14} /></span>
        )}
        {!tombstone && <ExternalMark t={t} id={message.user} />}
        {!tombstone && !props.unnamed && <StatusEmoji t={t} language={language} id={message.user} />}
        {message.via && !tombstone && <ViaMark t={t} name={message.via} app={message.viaApp} />}
        <SentTime t={t} language={language} at={at} to={own}>{props.sent ?? clock.format(at)}</SentTime>
        {broadcastReply && actions.onThread && !props.amongPins && <RepliedTo t={t} root={props.root} names={names} me={actions.me} onOpen={() => actions.onThread?.(message.thread ?? "")} />}
        {body}
      </div>}
      {tools}
    </div>
  );
}
