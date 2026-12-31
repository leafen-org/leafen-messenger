// The thread open beside its conversation: its parent, how many replies, each
// of them, and a box to reply in right after the last, in the list, scrolled
// with it (on a phone, and in an app's talk, at the pane's foot) — read as it
// is seen to its end; at its head a ⋮ (ThreadHeadMenu.tsx).
import { Fragment, useEffect, useMemo, useReducer, useRef, type KeyboardEvent } from "react";
import { createPortal } from "react-dom";

import { ScreenBoundary } from "./ScreenBoundary";
import { SessionBar } from "./AgentSession";
import { useAlone, withAlone } from "./aloneLines";
import { leavesBox } from "./boxWords";
import { AT, ChannelWords, useChannelLocked } from "./channelMark";
import { Composer } from "./Composer";
import { pastLast } from "./focusPlaces";
import { ReadFailed } from "./FailedLine";
import { CalledIn, useCallable } from "./callable";
import { conversationName, type Conversation, type FrameProps } from "./Frame";
import * as I from "./icons";
import { JoinCard } from "./JoinCard";
import { useLinkAsks } from "./LinkAccessAsk";
import { TalkOffers, TalkStatus } from "./kit/Talk";
import { followsLast, Message, when, type ShownMessage } from "./Message";
import { broadcast, useLive } from "./liveBus";
import { useCompact } from "./looksPrefs";
import { clockShape } from "./myPrefs";
import { newestThere, rowKey } from "./outgoing";
import { drawnBy } from "./renumbered";
import { useSeen } from "./seen";
import { ThreadBack } from "./threadBack";
import { sendFiles } from "./sendFiles";
import { AloneLine } from "./SystemLine";
import { openInSplit, useSplitOffered } from "./splitView";
import { useThreadShut } from "./threadShut";
import { threadTime, useMinute } from "./threadTime";
import { ThreadHeadMenu } from "./ThreadHeadMenu";
import { PaneResizer } from "./Resizer";
import { IconButton } from "./ui";
import { threadOpened } from "./unreadMarks";
import { useSimple } from "./oneAtATime";
import { useNarrow } from "./phone";
import { useKeptAtEnd, useOpensThread } from "./threadEnd";
import { useViewerSide } from "./viewerSide";
import "./threadPane.css";

// The reply another may show under: none after what only the reader sees, a line of its own.
const saidBefore = (reply?: ShownMessage) => (reply && reply.subtype !== "ephemeral" ? reply : null);

/** The thread at the conversation's side; or, an app's talked with, in the
 * conversation's place, its first message the app's own mark. */
// inSplit: the thread is the split view's (splitView.ts), alone there or of the conversation there — not opened there again
// from its ⋮.
// edge: it stands in the pane's column beside the conversation, its left edge dragged to widen it.
export function ThreadPane(props: FrameProps & { current: Conversation; talk?: { onNew: () => void }; onBack?: () => void; over?: boolean; inSplit?: "alone" | "conversation"; edge?: boolean }) {
  return <ScreenBoundary t={props.t} of={props.thread?.parent.ts} onClose={props.onCloseThread}><OpenThread {...props} /></ScreenBoundary>;
}

function OpenThread(props: FrameProps & { current: Conversation; talk?: { onNew: () => void }; onBack?: () => void; over?: boolean; inSplit?: "alone" | "conversation"; edge?: boolean }) {
  const { t, language, current, names, actions, onReply, onCloseThread } = props;
  const callable = useCallable(props.people, current);
  // What was said to the reader alone in it stands among its replies.
  const alone = useAlone(current.id);
  const thread = useMemo(() => {
    const open = props.thread;
    return open && { ...open, replies: withAlone(open.replies, alone, { thread: open.parent.ts, start: true, behind: false }) };
  }, [props.thread, alone]);
  const body = useRef<HTMLDivElement>(null);
  const offered = useSplitOffered();
  // The box stands in the list after the last reply, but on a phone and in an app's talk.
  const phone = useNarrow(), inList = !phone && !props.talk;
  // At its end: its last reply in sight, what stands after it — a line only the reader sees, a question of a link, the box — or not.
  const newest = thread ? newestThere(thread.replies)?.ts : undefined;
  const atEnd = () => {
    const list = body.current;
    if (!list || thread?.stopped || thread?.reading) return false;
    const last = newest && list.querySelector<HTMLElement>(`[data-ts="${newest}"]`);
    if (last) return last.getBoundingClientRect().bottom - list.getBoundingClientRect().bottom < 40;
    const foot = list.querySelector<HTMLElement>(":scope > :is(.m-composer, .m-archived-bar, .m-join-card)");
    return (foot ? foot.getBoundingClientRect().top - list.getBoundingClientRect().bottom : list.scrollHeight - list.scrollTop - list.clientHeight) < 40;
  };
  const clock = new Intl.DateTimeFormat(language, clockShape());
  // Asked of a reply's links, the question stands right after it.
  const asks = useLinkAsks({ t, channel: current.id, names, clock });
  const whole = Boolean(thread && !thread.reading), itself = `${current.id}|${thread?.parent.ts ?? ""}`;
  const keepPlace = useOpensThread(body, whole, itself, { at: thread?.at, replies: thread?.replies ?? [], me: actions.me, atEnd });
  useKeptAtEnd(body, whole, inList, itself);
  // An app's talk stands for its conversation's own messages.
  const seen = useSeen({
    box: body, newest, atEnd, onSeen: (ts) => thread && props.onSeenThread?.(thread.parent.ts, ts),
    ...(props.talk && thread ? { channel: current.id, onShown: props.onShown } : {}),
  });
  const shut = useThreadShut(current);
  // What can be done here, but opening the thread it is; a reply marked unread has the thread wait.
  const shown = useRef(thread);
  shown.current = thread;
  const inside = useMemo(() => ({ ...actions, onThread: undefined, onMarkUnread: actions.onMarkUnread && ((ts: string) => {
    if (shown.current) actions.onMarkUnread?.(ts, { ts: shown.current.parent.ts, replies: shown.current.replies });
  }) }), [actions]);
  const side = useViewerSide();
  const now = useMinute();
  // In the simplified layout the way back is the trail over the screen: the head is the thread's name and its ⋮ alone.
  const simple = useSimple(), compact = useCompact();
  const locked = useChannelLocked(current.id);
  // Read beside a file opened large, it closes with the file.
  useLive((event) => {
    if (event.type === "close_thread") onCloseThread?.();
  });
  const since = useUnreadFrom(current.id, thread?.parent);
  if (!thread) return null;
  // Where what the reader hadn't read as it opened begins.
  const fresh = since === undefined ? -1 : thread.replies.findIndex((one) => Number(one.ts) > Number(since) && one.user !== actions.me && !one.ephemeral);
  const name = conversationName(current);
  // Its messages' times as a thread says them (threadTime.ts).
  const sentAt = (ts: string) => threadTime(t, language, when(ts), now);
  // In the conversation's place (paneRoom.ts), it goes back to it, in place of closing.
  const back = props.over ? onCloseThread : props.onBack;
  // The thread's own count, not how many of its replies were read.
  // What only the reader sees counts for nobody.
  const replies = Math.max(thread.parent.replyCount ?? 0, thread.replies.filter((one) => !one.ephemeral).length);
  const place = `${current.id}|${thread.parent.ts}`;
  // A reply scheduled, edited in the box it was written in.
  const edited = props.editingScheduled?.thread === thread.parent.ts ? props.editingScheduled : undefined;
  // In a channel seen from outside, joining it is in the box's place.
  const outside = current.kind === "channel" && current.member === false && !current.archived;
  const foot = shut ? <div className="m-archived-bar">{t(shut)}</div> : <Composer
    key={edited ? `scheduled-${edited.id}` : `${drawnBy(current.id)}-${thread.parent.ts}`}
    t={t} language={language}
    current={current}
    people={callable}
    thread
    placeholder={props.talk ? t("messageToPerson", { name }) : t("threadsReply")}
    draft={edited ? edited.blocks : props.drafts?.[place]?.blocks}
    draftsKnown={edited ? true : props.draftsKnown}
    place={edited ? undefined : place}
    names={names}
    draftFiles={edited ? edited.files : props.drafts?.[place]?.files}
    editing={edited?.editing} startsAlso={edited?.broadcast}
    onDraft={edited ? undefined : (text, blocks, files) => props.onDraft?.(current.id, thread.parent.ts, text, blocks, files)}
    onSend={(text, also, blocks) => onReply?.(text, also, blocks)}
    onSendFiles={edited ? undefined : (text, blocks, files, shown, also) => sendFiles(current.id, thread.parent.ts, text, blocks, files, shown, also)}
    onSchedule={props.onSchedule && ((said, at) => props.onSchedule!({ channel: current.id, thread: thread.parent.ts, broadcast: said.broadcast }, said, at))}
    onSeeScheduled={() => props.onOutbox?.("scheduled")}
    scheduled={props.scheduled?.[place]}
  />;
  const box = outside ? <JoinCard t={t} channel={current.id} name={conversationName(current)} reply outsiders={props.outsiders ?? []} names={names} onJoin={props.onJoin} /> : foot;
  const where = current.kind === "channel" ? <ChannelWords said={`# ${AT}`} name={name} locked={locked} hashIcon size={13} /> : name;
  const toConversation = () => (onCloseThread?.(), broadcast({ type: "open_rail", tab: "home", going: true }), broadcast({ type: "open_message", channel: current.id, ts: thread.parent.ts }));
  // Esc in its box closes the thread alone, what is under it staying (its ←, where it has one): its words are a draft
  // by then and its files go on uploading. Not over a scheduled reply being edited, which is no draft.
  const leave = back ?? onCloseThread;
  const onKeyDown = (event: KeyboardEvent<HTMLElement>) => {
    if (!leave || props.talk || edited || !(event.target instanceof Element && event.target.closest(".m-composer")) || !leavesBox(event)) return;
    event.preventDefault();
    leave();
  };
  const pane = (
    <CalledIn.Provider value={current}><aside className={props.talk ? "m-thread m-talk" : props.inSplit ? "m-thread m-split-pane" : "m-thread"} aria-label={t(props.talk ? "talkNow" : "thread")} onKeyDown={onKeyDown}>
      {props.edge && !props.talk && <PaneResizer label={t("paneWidth")} />}
      {props.talk ? (
        <div className="m-talk-head">
          <strong>{thread.parent.talk?.title}</strong>
          <button type="button" className="m-plain" onClick={props.talk.onNew}>{t("talkNew")}</button>
        </div>
      ) : (
      <div className="m-thread-head" role="toolbar" aria-label={t("toolsPane")}>
        <div>
          {back && !simple && <IconButton label={t("back")} onClick={back}>{props.over ? <I.CaretLeft size={18} /> : <I.ArrowLeft size={18} />}</IconButton>}
          <strong>{t("thread")}</strong>
          {/* Beside its conversation the pane says "스레드" alone; in its conversation's place, and in a split view, it names where it is,
              a channel with its mark. */}
          {!simple && (props.inSplit || (!props.split && (props.over || phone))) && <span className="m-thread-where">{where}</span>}
          {/* Beside a list of its own (the activity's, a search's), it leads to its message there. */}
          {!simple && props.split && <button type="button" className="m-thread-where" onClick={toConversation}>{where}</button>}
        </div>
        <div className="m-thread-head-tools">
          <ThreadHeadMenu t={t} language={language} current={current} parent={thread.parent} actions={actions} names={names}
            onSplit={props.inSplit || !offered ? undefined : () => (openInSplit({ kind: "thread", id: current.id, ts: thread.parent.ts }), onCloseThread?.())} />
          {!props.over && !simple && <IconButton label={t("close")} onClick={onCloseThread}>
            <I.Close size={18} />
          </IconButton>}
        </div>
      </div>
      )}
      {/* Esc on a message here gives the focus back to the thread's message in the conversation, the thread staying. */}
      <div className={compact ? "m-thread-body m-compact-pane" : "m-thread-body"} role="list" ref={body} onScroll={() => (seen.look(), keepPlace())} onKeyDown={(event) => {
        pastLast(event);
        if (event.key !== "Escape" || !(event.target instanceof HTMLElement) || !event.target.matches("[data-ts]")) return;
        const there = document.querySelector<HTMLElement>(`.m-messages [data-ts="${CSS.escape(thread.parent.ts)}"]`);
        if (there) (event.preventDefault(), there.focus());
      }}>
        <ThreadBack.Provider value={() => actions.onThread?.(thread.parent.ts)}>
        <SessionBar t={t} channel={current.id} thread={thread.parent.ts} />
        {!thread.parent.talk && <Message t={t} language={language} message={thread.parent} follows={false} actions={inside} names={names} sent={sentAt(thread.parent.ts)} />}
        {replies > 0 && !props.talk && (
          <div className="m-thread-count-line" data-new={fresh === 0 || undefined}>
            <span>{t("replies", { count: replies })}</span>
            {fresh === 0 && <span className="m-thread-new">{t("newItems")}</span>}
          </div>
        )}
        {thread.replies.map((reply, at) => reply.subtype === "ephemeral" ? (
          <AloneLine key={reply.ts} t={t} message={reply} who={{ names, me: actions.me ?? "" }} time={clock.format(when(reply.ts))} />
        ) : (
          <Fragment key={rowKey(reply)}>
            {at === fresh && at > 0 && <div className="m-new-line" role="separator"><span>{t("newItems")}</span></div>}
            <Message t={t} language={language} message={reply} follows={!props.talk && at !== fresh && followsLast(saidBefore(thread.replies[at - 1]), reply)} actions={inside} names={names}
              alsoIn={{ channel: current.id, kind: current.kind }} sent={sentAt(reply.ts)} />
            {asks.get(reply.ts)}
          </Fragment>
        ))}
        {thread.parent.talk && !thread.replies.some((one) => one.user === actions.me) && <TalkOffers t={t} talk={thread.parent.talk} name={name} onAsk={(words) => onReply?.(words, false)} />}
        <TalkStatus channel={current.id} thread={thread.parent.ts} names={names} />
        {thread.reading && <div className="m-older" aria-busy="true" />}
        {thread.stopped && <ReadFailed t={t} why={thread.stopped} words={t("repliesStopped")} onRetry={() => props.onRetryThread?.()} />}
        </ThreadBack.Provider>
        <div className="m-messages-foot" />
        {inList && box}
      </div>
      {!inList && box}
    </aside></CalledIn.Provider>
  );
  return side && !props.talk ? createPortal(pane, side) : pane;
}

/** How far the reader had read a thread as it opened with replies waiting, or
 * marked it unread from; undefined with none waiting. Opened, it is read. */
function useUnreadFrom(channel: string, parent: ShownMessage | undefined): string | undefined {
  const at = useRef<{ ts?: string; since?: string }>({});
  const [, draw] = useReducer((now: number) => now + 1, 0);
  if (parent?.ts !== at.current.ts) at.current = { ts: parent?.ts, since: parent?.threadUnread ? parent.threadRead ?? "0" : undefined };
  useEffect(() => void (parent && threadOpened(channel, parent.ts)), [channel, parent?.ts]);
  useLive((event) => {
    if (event.type !== "thread_waits" || event.channel !== channel || event.thread_ts !== at.current.ts) return;
    at.current.since = String(event.ts);
    draw();
  });
  return at.current.since;
}
