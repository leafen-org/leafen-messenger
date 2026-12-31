// The split view's pane (splitView.ts), in the thread's place beside what is
// open: a canvas or a list as its own ⋮ opened it, or a conversation of its
// own — read, written in, marked read as it is seen and kept current by the
// live line apart from the open one — with its thread in its place, a way back
// to it at the thread's head, or a thread alone.
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { act } from "./act";
import { standsIn, toDay, type Day } from "./dayJump";
import { focusBox, focusSent } from "./focusPlaces";
import { leaveConversation, starConversation } from "./channelDrawn";
import { ConversationView } from "./ConversationView";
import { applyLive, type EventScope } from "./events";
import type { Conversation, FrameProps, ShownMessage, View } from "./Frame";
import { inviteesGone } from "./invitees";
import { useAppPlace } from "./kit/AppHome";
import { askLeave } from "./LeaveAsk";
import { broadcast, useLive } from "./liveBus";
import type { MessageActions } from "./Message";
import type { Change, InPlace } from "./messageActions";
import { newestThere, useOutgoing, whyNotSent, withWaiting } from "./outgoing";
import type { RawChannel, RawMessage, Thread } from "./raw";
import { drawnBy, isSame } from "./renumbered";
import type { SplitView } from "./splitView";
import { useSteadyActions } from "./steadyActions";
import { PaneResizer } from "./Resizer";
import { ThreadPane } from "./ThreadPane";
import type { useGivenFiles } from "./useGivenFiles";
import { useHistory } from "./useHistory";
import { useMarks } from "./useMarks";
import { useWhoIsIn } from "./useMembers";
import { useMessageChange } from "./useMessageChange";
import type { useReading } from "./useReading";
import { SAID, unheard } from "./unheard";
import { useReadStart } from "./useReadStart";
import { useRedone } from "./useRedone";
import { noteSending } from "./lastSent";
import type { Jump } from "./listPlaces";
import { asItStands } from "./opensAt";
import { useKeysBack } from "./paneKeys";
import { useThreadOpen } from "./useThreadOpen";
import { threadSeen } from "./unreadMarks";
import "./splitPane.css";

/** What the pane needs of the messenger: what it holds and what changes
 * that, where a conversation ID leads, what is known of the conversations,
 * how far each is read, and what a message's buttons do there. */
export type SplitTools = {
  view: SplitView;
  // What a thread alone in the pane was opened from.
  back?: () => void;
  close: () => void;
  thread: (ts: string) => void;
  placeOf: (id: string) => Conversation | null;
  raw: (id: string) => RawChannel | undefined;
  waiting: (id: string) => number;
  shown: (raw: RawMessage) => ShownMessage;
  reading: ReturnType<typeof useReading>;
  actionsIn: (place: Conversation, change: Change, there: InPlace) => MessageActions;
  steady: { todoAt: unknown; drafts: Record<string, unknown>; scheduled: unknown };
  given: ReturnType<typeof useGivenFiles>["pane"];
};

const none = () => undefined;

// edge: it stands beside the conversation, its left edge dragged to widen it.
export function SplitPane(props: FrameProps & { tools: SplitTools; edge?: boolean }) {
  const { view, close } = props.tools;
  const edge = props.edge && <PaneResizer label={props.t("paneWidth")} />;
  if (view.kind === "given")
    return <aside className="m-thread m-split-given m-split-pane" aria-label={props.t("openInSplit")}>{edge}{props.tools.given(view.view, close, undefined, false, close)}</aside>;
  const id = view.id;
  const place = props.tools.placeOf(id);
  if (!place) return null;
  return <SplitConversation key={drawnBy(id)} {...props} place={place} />;
}

function SplitConversation(props: FrameProps & { tools: SplitTools; place: Conversation; edge?: boolean }) {
  const { tools, t } = props;
  const { view } = tools;
  const id = props.place.id;
  const alone = view.kind === "thread";
  const wanted = view.kind === "thread" ? view.ts : view.kind === "conversation" ? view.thread : undefined;
  // A message it was opened at (a to-do's), brought into view there.
  const at = view.kind === "conversation" ? view.at : undefined;
  // A channel as the App opens one: how many are in it, its topic, the reader in it or not.
  const current = asItStands(props.place, tools.raw(id));
  const inside = useWhoIsIn(current);
  const currentRef = useRef<Conversation | null>(current);
  currentRef.current = current;
  const openID = useCallback(() => id, [id]);
  const history = useHistory(tools.shown, openID);
  const marks = useMarks(tools.shown, openID);
  const threads = useRedone<Thread | null>(null);
  const { now: thread, set: setThread, change: changeThread } = threads;
  const threadRef = useRef(thread);
  threadRef.current = thread;
  const { change, putBack } = useMessageChange(history.change, changeThread, marks);
  const [jump, setJump] = useState<Jump>();
  const asked = view.kind === "conversation" ? view.tab : undefined;
  const [tab, setTab] = useState<View>(asked ?? "messages");
  useEffect(() => void (asked && setTab(asked)), [asked]);
  const readStart = useReadStart({ history, raw: tools.raw, waiting: tools.waiting, openID, setJump, ...tools.reading });
  useEffect(() => {
    if (alone) return;
    tools.reading.opened(id);
    if (at) void history.around(id, at).then((found) => found !== null && setJump({ ts: at, n: Date.now(), near: found ? undefined : id }));
    else void readStart.open(id);
    void marks.loadPins(id);
  }, [id, alone, at]);
  const openThread = useThreadOpen({
    currentRef, threadRef, thread: threads, shown: tools.shown,
    inList: (ts) => history.messages.find((one) => one.ts === ts),
    opened: none,
    failed: (why) => broadcast({ type: "refused", why }),
  });
  useEffect(() => {
    if (wanted) void openThread(wanted);
    else setThread(null);
  }, [wanted]);
  useKeysBack(alone ? undefined : wanted, "split", wanted ? { ts: wanted, within: ".m-split-conversation" } : undefined);

  // What the live line says of this conversation, as the App's own does to
  // the open one; the counts and the sidebar are the App's.
  const scope: EventScope = {
    current: () => currentRef.current, known: () => true, me: props.me, shown: tools.shown, change, setThread: changeThread, setMessages: history.change, append: history.append,
    setCurrent: none, counts: null, touchChannel: none, patchChannel: none, setRead: none, reload: none, drafts: none, todos: none,
    sections: none, activity: none, prefs: none, marked: readStart.told, historyChanged: (channel) => void history.changed(channel), loadPins: marks.loadPins, loadSaved: async () => undefined,
  };
  const toItsDay = (day: Day) => void toDay(id, day, {
    within: ".m-split-pane", stays: () => true, newest: () => history.newest(id),
    go: (ts, under) => (setJump((now) => ({ ts, n: (now?.n ?? 0) + 1, day: under })), void history.around(id, ts)),
  });
  useLive((event) => {
    if (event.type === "open_day" && event.channel === id && !standsIn("main", id)) return toItsDay(event.day as Day);
    // Unheard while the line was down, the messages are read again, and the thread where it stands.
    if (event.type === "hello") {
      if (!unheard(event, SAID)) return;
      if (!alone) void history.catchUp();
      if (threadRef.current) void openThread(threadRef.current.parent.ts, "", true);
      return;
    }
    const item = event.item as { channel?: string } | undefined;
    if (event.channel === id || item?.channel === id || event.type === "file_deleted" || inviteesGone(event)) applyLive(event, scope);
  });

  const outgoing = useOutgoing(props.me);
  // The server's message for one sent here, where it stands: its thread, and the conversation (one also sent there).
  const posted = (to: { thread?: string; broadcast?: boolean }, raw: unknown) => {
    const message = tools.shown(raw as RawMessage);
    if (to.thread) changeThread((now) => (!now || now.parent.ts !== to.thread || now.replies.some((one) => one.ts === message.ts) ? now : { ...now, replies: [...now.replies, message] }));
    if ((!to.thread || to.broadcast) && !history.behind && Number(message.ts) > Number(newestThere(history.messages)?.ts ?? 0)) history.append(message);
  };
  const waiting = outgoing.waiting.filter((one) => isSame(one.channel, id));
  const messages = useMemo(() => (history.behind ? history.messages : withWaiting(history.messages, waiting.filter((one) => !one.thread || one.broadcast))),
    [history.messages, history.behind, outgoing.waiting, id]);
  const shownThread = useMemo(() => {
    const replies = thread && withWaiting(thread.replies, waiting.filter((one) => one.thread === thread.parent.ts));
    return thread && replies !== thread.replies ? { ...thread, replies: replies ?? [] } : thread;
  }, [thread, outgoing.waiting, id]);

  const close = tools.close;
  const here: InPlace = { openThread: (ts) => (tools.thread(ts), focusBox("split")), putBack, unreadFrom: readStart.mark };
  const actions = useSteadyActions(tools.actionsIn(current, change, here), tools.steady.todoAt, tools.steady.drafts, tools.steady.scheduled);
  const pane: FrameProps = {
    ...props,
    current,
    messages,
    thread: shownThread,
    actions,
    view: tab,
    onView: setTab,
    pinned: marks.pinned,
    editingScheduled: undefined,
    // "/" runs its commands here: leaving closes the pane, details open beside.
    slash: props.slash?.in?.(current, {
      left: close,
      star: () => void starConversation(id, true),
      details: (tab) => broadcast({ type: "open_details", conversation: current, tab }),
    }),
    split: undefined,
    shortcuts: undefined,
    page: undefined,
    memberIDs: inside,
    outsiders: current.kind === "channel" && current.member === false ? inside : [],
    start: history.start,
    readFailure: history.failure,
    onOlder: history.loadOlder,
    behind: history.behind,
    onNewer: history.loadNewer,
    jump,
    onDay: toItsDay,
    newLine: readStart.lineIn(id),
    openedAt: readStart.openedAt(id),
    onLineSeen: () => readStart.lineSeen(id),
    onSeen: (ts) => !readStart.holds(id) && tools.reading.seen(id, ts),
    onShown: (on) => readStart.shown(id, on),
    onSeenThread: (parent, ts) => void threadSeen(id, parent, ts),
    onRetryThread: () => thread && void openThread(thread.parent.ts),
    onCloseView: close,
    onCloseThread: close,
    onSend: async (text, blocks) => {
      // ⌘Z in its empty box unsends it from the press on, as in the open conversation's.
      const unsendable = noteSending({ channel: id, text, blocks, at: Date.now() });
      const told = await outgoing.send({ channel: id }, text, blocks, (answer) => (unsendable(answer.ts), history.behind ? (focusSent(answer.ts, ".m-split-pane"), void history.newest(id)) : posted({}, answer.message)));
      if (!told.ok) unsendable(null);
      return whyNotSent(told);
    },
    onReply: async (text, also, blocks) => {
      const parent = threadRef.current?.parent;
      if (!parent) return "channel_not_found";
      const to = { channel: id, thread: parent.ts, broadcast: also };
      return whyNotSent(await outgoing.send(to, text, blocks, (answer) => posted(to, answer.message)));
    },
    onUndoSend: props.onUndoSend && (() => props.onUndoSend?.(id) ?? false),
    onStar: (add) => void starConversation(id, add),
    onLeave: () => void askLeave(id).then((way) => way && (close(), void leaveConversation(id, way))),
    onJoin: () => void act("conversations.join", { channel: id }),
    onDetails: (detail) => broadcast({ type: "open_details", conversation: current, tab: detail }),
    onNameGroup: () => broadcast({ type: "name_group", conversation: current }),
    given: (one) => tools.given(one, () => setTab("messages")),
  };
  const app = useAppPlace(current.kind === "dm" && current.person.bot ? current.person.id : "");
  // A talk with an agent stands in its messages' place, as in the conversation's own.
  if (shownThread && (alone || wanted) && !app.info?.assistant)
    return <ThreadPane {...pane} current={current} inSplit={alone ? "alone" : "conversation"} edge={props.edge} onBack={alone ? tools.back && (() => (close(), tools.back?.())) : () => tools.thread("")} />;
  if (alone) return <aside className="m-thread m-split-pane" aria-busy="true" />;
  return (
    <aside className="m-thread m-split-pane m-split-conversation" data-conversation={id} aria-label={t("openInSplit")}>
      {props.edge && <PaneResizer label={t("paneWidth")} />}
      <ConversationView {...pane} current={current} app={app} narrow />
    </aside>
  );
}
