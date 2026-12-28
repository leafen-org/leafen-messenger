// One item of the Activity tab: who and when, what it says and where it came
// from; at its end how many wait unread in it, or that the reader has answered
// it since or done it. Unread ones stand out by their words. On hover marking it
// read or unread, clearing it and its ⋮ menu, a reminder putting it off; and a
// reminder's "완료로 표시".
import { useState, type ReactNode, type MouseEvent } from "react";
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { fromStart, sidesOf } from "@leafen/shared-web/readingSides";

import { ActivityMenu, SnoozeMenu } from "./ActivityMenu";
import { MENTION_KINDS } from "./activityViews";
import { AlikePlace, AT, ChannelWords, useChannelLocked } from "./channelMark";
import { isDirect } from "./channelNames";
import { commentWords } from "./commentWords";
import { aboutOf, conversationLine, type ConversationLine } from "./conversationLine";
import { EmojiFace, EmojiWords } from "./EmojiFace";
import { useCovered } from "./hidePeople";
import * as I from "./icons";
import { LineSaid } from "./wordsSaid";
import { heldIn, heldWords } from "./messageHeld";
import { worded } from "./list/model";
import { listed } from "./namesSaid";
import { plainLines } from "./mrkdwn";
import { writerName, writerUnder, type RawMessage } from "./raw";
import type { CanvasMention } from "./canvasesWire.generated";
import type { ListRecordNamed } from "./listsWire.generated";
import type { TodoObject } from "./todosWire.generated";
import type { Words } from "./words";
import { Reactions } from "./Reactions";
import { SentTime } from "./SentTime";
import { itemTime } from "./threadTime";
import { MESSENGER } from "./ui";
import { WriterFace } from "./WriterFace";

export type FeedItem = {
  key: string;
  feed_ts: string;
  is_unread: boolean;
  is_cleared: boolean;
  // How many messages of its conversation or thread wait unread, and what the reader first wrote there after it.
  unread_count?: number;
  answered?: { ts: string; text: string };
  item: {
    type: string;
    user?: string;
    channel?: string;
    channel_type?: string;
    message?: { ts: string; text?: string; user?: string; thread_ts?: string } & Pick<RawMessage, "files" | "attachments" | "blocks" | "reactions" | "username" | "icons" | "bot_profile"> & ConversationLine;
    reaction?: string;
    file_comment?: { id: string; file: string; title: string; filetype: string; anchor: string; thread?: string; text: string; files?: { name?: string }[] };
    // Named in a canvas: which, the section, and its words.
    canvas_mention?: CanvasMention;
    list_record?: ListRecordNamed;
    // A reminder's to-do, as todos.list has it.
    todo?: TodoObject;
  };
};

/** Whether an item says the words of a message: the one it is of, or what the reader answered it with. */
export const saysOf = ({ item, answered }: FeedItem, channel: string, ts: string) => item.channel === channel && (item.message?.ts === ts || answered?.ts === ts);

export type RowActions = {
  open: (item: FeedItem) => void;
  mark: (keys: string[], how: "read" | "unread" | "clear") => void;
  clearThrough: (item: FeedItem) => void;
  // The to-do it is of or its message has, none as undefined; making one, or taking it away.
  todo: (item: FeedItem) => string | undefined;
  addTodo: (item: FeedItem) => void;
  copyLink: (item: FeedItem) => void;
  complete: (item: FeedItem) => void;
  // A reaction of the reader's on its message, put there or taken away.
  react: (item: FeedItem, name: string, add: boolean) => void;
  mute: (item: FeedItem) => void;
  // A reminder on its message then, or asking when; null takes a reminder's own away.
  remind: (item: FeedItem, due?: Date | null) => void;
  openAtHome: (item: FeedItem) => void;
};

// What a reminder is of: whose words, for a message's; its own, else.
function reminded(todo: TodoObject | undefined, names: Record<string, string>): string {
  const words = todo?.title || todo?.text || "";
  const writer = todo?.message_user ? writerName({ user: todo.message_user, username: todo.message_username }, names) : "";
  return writer && words ? `${writer}: ${words}` : words;
}

// What became of a list's item: which of its fields changed, or that it is the reader's now.
function itemSaid(t: Words, kind: string, record: ListRecordNamed): string {
  const item = record.text || t("untitledItem");
  if (kind !== "list_record_updated") return t("activityAssigned", { item });
  const fields = (record.changed ?? []).map((field) => worded(t, field).name);
  return fields.length ? t("activityItemEdited", { item, fields: listed(fields) }) : t("activityItemEditedAlone", { item });
}

export function ActivityRow(props: {
  t: Words;
  language: string;
  // Now, a minute at a time (threadTime.ts).
  now: Date;
  feed: FeedItem;
  names: Record<string, string>;
  me: string;
  placeName: (channel: string) => string;
  compact: boolean;
  picking: boolean;
  picked: boolean;
  onPick: () => void;
  // Open beside the list now; the one the keys go to first.
  opened: boolean;
  first: boolean;
  actions: RowActions;
}) {
  const { t, feed, names, actions } = props;
  const { item } = feed;
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const [snoozing, setSnoozing] = useState(false);
  const reminder = item.type === "reminder";
  const channel = item.channel ?? item.todo?.channel_id ?? "";
  const place = channel ? props.placeName(channel) : "";
  // A channel is named with its mark, a private one's lock (channelMark.tsx); the Web API's "group" is a private channel.
  const marked = item.channel_type === "channel" || item.channel_type === "group" || (reminder && channel !== "" && !isDirect(channel));
  const locked = useChannelLocked(channel, item.channel_type === "group");
  const shownPlace = marked ? AT : place;
  const placed = (said: string) =>
    said.includes(AT) ? <span><ChannelWords said={said} name={place} locked={locked} marking="always" hashIcon size={13} /></span> : <EmojiWords text={said} />;
  // One a person the reader hid did — come before they were hidden — is
  // theirs unnamed, and what they wrote covered, as their message is.
  const covered = useCovered(props.me);
  const hidden = !reminder && covered(item.user);
  const theirs = covered(item.message?.user ?? item.todo?.message_user) || (hidden && Boolean(item.file_comment || item.canvas_mention));
  // What a message did is its writer's, under the name and the face it has where it was said: the messenger's own has nobody else to name.
  const wrote = item.message && item.type !== "message_reaction" && [item.user, MESSENGER].includes(item.message.user) ? item.message : undefined;
  const who = reminder ? t("reminder") : hidden ? t("hiddenPerson") : wrote ? writerName(wrote, names) : (item.user && names[item.user]) || "";
  // A line the messenger wrote of the conversation is said in the reader's language, a topic's words drawn as they were written.
  const line = item.message && conversationLine(t, { ...item.message, about: aboutOf(item.message) });
  const text = theirs
    ? t("hiddenPersonMessage")
    : item.todo?.message_unreachable ? t("todoMessageLost")
    : reminder
    ? reminded(item.todo, names)
    : item.list_record ? item.list_record.text || t("untitledItem")
    : item.canvas_mention?.text ?? (item.file_comment ? commentWords(item.file_comment) : line ?? (item.message?.text || heldWords(t, heldIn({ text: "", ...item.message }))));
  // A keyword is said as a mention ("…의 멘션").
  const inThread = Boolean(item.message?.thread_ts && item.message.thread_ts !== item.message.ts);
  const onList = item.file_comment?.filetype === "list";
  const commented = fileNameInLine(item.file_comment?.title ?? "") || t(onList ? "untitledList" : "untitled");
  const where: [ReactNode, string] = item.type === "channel_post"
    ? [null, shownPlace]
    : item.canvas_mention
    ? [<I.Canvas size={16} />, t("activityMentionIn", { place: fileNameInLine(item.canvas_mention.title ?? "") || t("untitled") })]
    : item.file_comment
    ? item.type === "file_comment_mention"
      ? [<I.At size={16} />, t("activityMentionInThread", { place: commented })]
      : [<I.Thread size={16} />, onList || item.file_comment.thread ? t("activityThreadIn", { place: commented }) : t("activityCommentIn", { file: commented })]
    : MENTION_KINDS.includes(item.type)
    ? [<I.At size={16} />, t(inThread ? "activityMentionInThread" : "activityMentionIn", { place: shownPlace })]
    : item.type === "thread_v2"
      ? [<I.Thread size={16} />, t("activityThreadIn", { place: shownPlace })]
      : item.type === "message_reaction"
        ? [<I.Smile size={16} />, t("activityReactionIn", { place: shownPlace })]
        : item.type === "internal_channel_invite"
          ? [<I.Send size={16} />, t("activityInvitedTo", { place: shownPlace })]
          : item.list_record
            ? [<I.At size={16} />, t("activityMentionIn", { place: item.list_record.list_title || t("untitledList") })]
          : reminder
            ? [<I.Bookmark size={16} />, channel ? t("activityReminderIn", { place: shownPlace }) : item.todo?.file_title ? t("activityReminderIn", { place: fileNameInLine(item.todo.file_title) }) : t("reminder")]
            : [null, item.channel_type === "mpim" && place ? place : t("directMessage")];
  // Said of a channel, which another workspace may have by the same name.
  const alike = where[1].includes(AT) && <AlikePlace id={channel} />;
  // A message's own words, as its conversation draws them.
  const words = <LineSaid message={text && text === item.message?.text ? item.message : { text }} names={names} me={props.me} />;
  const body =
    item.type === "internal_channel_invite" ? (
      <span>{placed(t("activityInvited", { name: who, place: shownPlace }))}</span>
    ) : item.type === "message_reaction" ? (
      <span className="m-activity-reacted">
        <span className="m-activity-emoji"><EmojiFace name={item.reaction ?? ""} /></span>
        <span>{words}</span>
      </span>
    ) : item.list_record ? (
      <span className="m-activity-reacted">
        <I.ListTable size={16} />
        <span>{itemSaid(t, item.type, item.list_record)}</span>
      </span>
    ) : words;
  const at = new Date(Number(feed.feed_ts) * 1000);
  const tools = (
    <span className="m-activity-tools" role="group" onClick={(event) => event.stopPropagation()}>
      {reminder && item.todo && (
        <span className="m-menu-holder">
          <button type="button" className="m-icon-button" aria-label={t("reminderAgain")} title={t("reminderAgain")} aria-haspopup="menu" aria-expanded={snoozing} onClick={() => setSnoozing(!snoozing)}>
            <I.Clock size={18} />
          </button>
          {snoozing && <SnoozeMenu t={t} language={props.language} feed={feed} actions={actions} onClose={() => setSnoozing(false)} />}
        </span>
      )}
      <button type="button" className="m-icon-button" aria-label={t(feed.is_unread ? "markRead" : "markUnread")} title={t(feed.is_unread ? "markRead" : "markUnread")} onClick={() => actions.mark([feed.key], feed.is_unread ? "read" : "unread")}>
        {feed.is_unread ? <I.Check size={18} /> : <I.Unreads size={18} />}
      </button>
      {!feed.is_cleared && (
        <button type="button" className="m-icon-button" aria-label={t("clearItem")} title={t("clearItem")} onClick={() => actions.mark([feed.key], "clear")}>
          <I.Eraser size={18} />
        </button>
      )}
      <button
        type="button"
        className="m-icon-button"
        aria-label={t("moreActions")}
        aria-expanded={Boolean(menu)}
        onClick={(event) => {
          const box = event.currentTarget.getBoundingClientRect();
          setMenu(menu ? null : { x: fromStart(sidesOf(box).end - 300), y: box.bottom + 4 });
        }}
      >
        <I.Kebab size={18} />
      </button>
      {menu && <ActivityMenu t={t} language={props.language} feed={feed} at={menu} actions={actions} onClose={() => setMenu(null)} />}
    </span>
  );
  const pick = props.picking && (
    <input type="checkbox" className="m-activity-pick" aria-label={text} checked={props.picked} onClick={(event) => event.stopPropagation()} onChange={props.onPick} />
  );
  const face = reminder ? <span className="m-activity-icon"><I.Clock size={20} /></span> : (
    <WriterFace under={wrote && !hidden ? writerUnder(wrote) : undefined} name={who || "?"} size={props.compact ? 20 : 28} id={hidden ? undefined : wrote?.user ?? item.user} />
  );
  // Answered or done, whatever is read of it since.
  const doneWords = item.todo?.status === "completed" ? t("activityDone") : feed.answered ? t("activityAnswered", { text: plainLines(feed.answered.text, names) }) : "";
  // A reaction calls on nobody: its row is never drawn as waiting, nor counted.
  const waits = feed.is_unread && item.type !== "message_reaction";
  const state = waits ? <span className="m-activity-count" aria-label={t("activityUnreadCount", { count: feed.unread_count ?? 1 })}>{feed.unread_count ?? 1}</span>
    : doneWords ? <span className="m-activity-seen" role="img" aria-label={doneWords} title={doneWords}><I.Check size={12} /></span> : null;
  const own = {
    role: "listitem", "data-leads": "", "data-key": feed.key,
    tabIndex: props.opened || props.first ? 0 : -1, "aria-current": props.opened || undefined,
    onClick: () => actions.open(feed),
    onContextMenu: (event: MouseEvent) => {
      if (event.target instanceof Element && event.target.closest(".m-menu, .m-menu-catch")) return;
      event.preventDefault();
      setMenu({ x: event.clientX, y: event.clientY });
    },
  };
  const placed_ = <span className="m-activity-place">
    {item.type === "dm" ? where[1] : placed(item.list_record?.list_title ?? item.file_comment?.title ?? item.canvas_mention?.title ?? shownPlace)}{alike}
  </span>;
  const when = <SentTime t={t} language={props.language} at={at} className="m-activity-when">{itemTime(t, props.language, at, props.now)}</SentTime>;
  const row = `m-activity-row${props.compact ? " m-compact" : ""}${waits ? " m-unread" : ""}${props.picked ? " m-picked" : ""}`;
  return (
    <div className="m-activity-one" role="presentation">
      {pick}
      {props.compact ? (
        <div {...own} className={row}>
          {face}
          <strong className="m-activity-who">{who}</strong>
          <span className="m-activity-state">{state}</span>
          <span className="m-activity-kind">{item.type === "channel_post" ? <I.Hash size={20} /> : where[0] ?? <I.Bubbles size={20} />}</span>
          <span className="m-activity-line">{body}</span>
          {placed_}
          {when}
          {tools}
        </div>
      ) : (
        <div {...own} className={row}>
          {face}
          <div className="m-activity-words">
            <span className="m-activity-top"><strong>{who}</strong>{when}</span>
            <span className="m-activity-text">{body}</span>
            {reminder && item.todo && item.todo.status !== "completed" && (
              <button type="button" className="m-activity-complete" onClick={(event) => (event.stopPropagation(), actions.complete(feed))}>
                <I.Check size={14} /> {t("markDone")}
              </button>
            )}
            <span className="m-activity-where">{where[0]}{placed(where[1])}{alike}</span>
            {item.type === "message_reaction" && item.message && !theirs && (
              <span className="m-activity-reactions" onClick={(event) => event.stopPropagation()}>
                <Reactions t={t} message={{ ts: item.message.ts, reactions: item.message.reactions }} actions={{ me: props.me, onReact: (_, name, add) => actions.react(feed, name, add) }} />
              </span>
            )}
          </div>
          {state}
          {tools}
        </div>
      )}
    </div>
  );
}
