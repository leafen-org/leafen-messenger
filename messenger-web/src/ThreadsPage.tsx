// The threads the reader follows, the Threads view: those with something
// unread first, a line that says so, and the rest, in each lot the one last
// replied in first; each with its first message, its latest replies — the
// unread ones under a line — and a box to reply in. Each stays where it stood
// as the page opened, while it is read and written in.
import { Fragment, useCallback, useEffect, useLayoutEffect, useRef, useState, type MouseEvent, type RefObject } from "react";

import { callMethod, failure, list } from "./api";
import { CalledIn, useCallable } from "./callable";
import { AlikePlace, MarkOf } from "./channelMark";
import { Composer } from "./Composer";
import { doneTo, placeOf } from "./events";
import { ReadFailed, whyWords } from "./FailedLine";
import { pastLast } from "./focusPlaces";
import type { Conversation, Person } from "./Frame";
import { useNamed } from "./hidePeople";
import * as I from "./icons";
import type { LiveEvent } from "./live";
import { useLive } from "./liveBus";
import { useCompact } from "./looksPrefs";
import { Message, when, type MessageActions, type ShownMessage } from "./Message";
import { namesTogether } from "./namesSaid";
import { rowKey, useOutgoing, whyNotSent, withWaiting } from "./outgoing";
import { shownOf, type RawMessage } from "./raw";
import { isSame } from "./renumbered";
import { scheduleAt, type WaitingAt } from "./scheduled";
import { useBefore } from "./seen";
import { sendFiles } from "./sendFiles";
import type { useDrafts } from "./useDrafts";
import { unheard } from "./unheard";
import { readThread } from "./useHistory";
import { useRedone } from "./useRedone";
import { useThreadShut } from "./threadShut";
import { threadTime, useMinute } from "./threadTime";
import { threadOpened, threadSeen } from "./unreadMarks";
import type { Words } from "./words";
import "./threads.css";

type Raw = { root_msg: RawMessage & { channel: string }; latest_replies: RawMessage[] | null; unread_count: number; last_read: string };
// waited: whether something in it was unread as it came on the page.
// marked: marked unread here, read up to when.
type Followed = { channel: string; root: ShownMessage; replies: ShownMessage[]; unread: number; read: string; waited: boolean; marked?: string };

const keyOf = (one: Followed) => `${one.channel}|${one.root.ts}`;
const latestOf = (one: Followed) => Number(one.replies.at(-1)?.ts ?? 0);

// One the reader stopped following, there for a reply that named them: read, it
// is among their threads no more, and stays here until the page is left.
const stays = (one: Followed) => one.waited && one.root.followed === false;

// Threads just followed stand first among the read ones.
function inLots(old: Followed[], come: Followed[]): Followed[] {
  const at = old.findIndex((one) => !one.waited);
  return at < 0 ? [...old, ...come] : [...old.slice(0, at), ...come, ...old.slice(at)];
}

export function ThreadsPage(props: {
  t: Words;
  language: string;
  me: Person;
  names: Record<string, string>;
  people: Person[];
  drafts: ReturnType<typeof useDrafts>;
  // What the reader scheduled in each thread, reading that again, and the page of all of it.
  later: { scheduled: WaitingAt; onScheduled: () => unknown; onSeeScheduled: () => void };
  placeOf: (id: string) => Conversation | null;
  onOpen: (conversation: Conversation) => void;
  actionsIn: (place: Conversation, change: (ts: string, how: (message: ShownMessage) => ShownMessage | null) => void) => MessageActions;
}) {
  const { t, names } = props;
  // What is done to them while they are read is done to what comes too.
  const { now: threads, set: setThreads, change: changeThreads, begin } = useRedone<Followed[] | null>(null);
  const [more, setMore] = useState("");
  const [why, setWhy] = useState("");
  const outgoing = useOutgoing(props.me);
  // The threads opened whole, by their key: kept so as they are read anew.
  const whole = useRef(new Map<string, ShownMessage[]>());
  const shown = useCallback((raw: RawMessage) => shownOf(raw, names), [names]);
  const take = (raw: Raw): Followed => ({
    channel: raw.root_msg.channel, root: shown(raw.root_msg), replies: (raw.latest_replies ?? []).map(shown),
    unread: raw.unread_count, read: raw.last_read, waited: raw.unread_count > 0,
  });
  // Every reply of one opened whole, read.
  const readWhole = async (channel: string, root: string, key: string) => {
    const reading = begin();
    const { thread } = await readThread(channel, root, shown);
    reading.over();
    if (!thread) return;
    whole.current.set(key, thread.replies);
    setThreads((now) => now && reading.so(now.map((one) => (keyOf(one) === key ? { ...one, replies: thread.replies } : one))));
  };
  // anew: what happened to them went unheard, and nothing the page doesn't say again is known to stand.
  const load = async (after = "", anew = false): Promise<void> => {
    const reading = begin();
    const answer = await callMethod("subscriptions.thread.getView", after ? { current_ts: after } : {});
    if (!answer.ok) return reading.over(), setWhy(answer.error);
    const page = (list<Raw>(answer, "threads") ?? []).map(take);
    const next = answer.has_more ? String(answer.max_ts) : "";
    setWhy("");
    const held = new Set((threadsNow.current ?? []).map(keyOf));
    // What the page doesn't tell of any more and stays is read by itself: null for one that is gone.
    const alone = new Map<string, Followed | null>();
    if (!after) {
      const told = new Set(page.map(keyOf));
      await Promise.all((threadsNow.current ?? []).filter((one) => stays(one) && !told.has(keyOf(one))).map(async (one) => {
        const { thread, why: failed } = await readThread(one.channel, one.root.ts, shown);
        if (!thread && !["thread_not_found", "channel_not_found", "not_in_channel"].includes(failed ?? "")) return void alone.set(keyOf(one), one);
        const first = Number(one.replies[0]?.ts ?? 0);
        alone.set(keyOf(one), thread?.replies.length ? { ...one, root: thread.parent, unread: 0, replies: thread.replies.filter((reply) => Number(reply.ts) >= first) } : null);
      }));
    }
    reading.over();
    // Threads read since are given again among the rest: a page of them alone is gone past.
    if (after && next && page.every((one) => held.has(keyOf(one)))) return load(next);
    // Read anew at its start, what was read past the first page stays, and
    // where reading on goes on from.
    const kept = !after && held.size > page.length;
    if (!kept) setMore(next);
    setThreads((now) => {
      const fresh = new Map(page.map((one) => [keyOf(one), one]));
      // The page holds every unread one, then those last replied in after its last.
      const end = page.at(-1);
      const reaches = (one: Followed) => !after && (!next || (end !== undefined && !end.unread && latestOf(one) >= latestOf(end)));
      const old = (now ?? []).flatMap((was) => {
        const one = fresh.get(keyOf(was));
        // Not followed any more, or deleted.
        if (!one) {
          const left = alone.get(keyOf(was));
          return left ? [left] : left === null || reaches(was) ? [] : [was];
        }
        const first = Number(one.replies[0]?.ts ?? 0);
        const older = anew && !whole.current.has(keyOf(was)) ? [] : was.replies.filter((reply) => !one.replies.some((same) => same.ts === reply.ts) && Number(reply.ts) < first);
        // What was unread as the page opened stays under its line while it is read.
        return [{ ...one, read: was.read, waited: was.waited, marked: was.marked, replies: was.replies.length > one.replies.length ? [...older, ...one.replies] : one.replies }];
      });
      const come = page.filter((one) => !held.has(keyOf(one)));
      return reading.so(after || !now ? [...old, ...come] : [...come.filter((one) => one.waited), ...inLots(old, come.filter((one) => !one.waited))]);
    });
  };
  const compact = useCompact();
  const threadsNow = useRef(threads);
  threadsNow.current = threads;
  useEffect(() => void load(), [names]);
  const changeIn = (which: (one: Followed) => boolean) => (ts: string, how: (message: ShownMessage) => ShownMessage | null) =>
    changeThreads((now) => now &&
      now.flatMap((one) => {
        if (!which(one)) return [one];
        const root = one.root.ts === ts ? how(one.root) : one.root;
        if (!root) return [];
        return [{ ...one, root, replies: one.replies.flatMap((reply) => (reply.ts === ts ? [how(reply)].filter((next): next is ShownMessage => next !== null) : [reply])) }];
      }),
    );
  // What an event does to those shown, at once: what is read anew says the latest of each alone.
  const hear = (event: LiveEvent) => {
    const channel = placeOf(event), raw = event as unknown as RawMessage;
    for (const [ts, how] of doneTo(event, props.me.id)) changeIn((one) => one.channel === channel)(ts, how);
    if (event.type !== "message" || /^message_/.test(raw.subtype ?? "") || raw.is_ephemeral || !raw.thread_ts) return;
    changeThreads((now) => now && now.map((one) =>
      one.channel !== channel || one.root.ts !== raw.thread_ts || one.root.ts === raw.ts || one.replies.some((reply) => reply.ts === raw.ts) ? one : { ...one, replies: [...one.replies, shown(raw)] }));
  };
  // Something in one of them, or a thread newly followed: read anew, once for
  // what comes together.
  const due = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => () => clearTimeout(due.current), []);
  useLive((event) => {
    if (event.type === "thread_waits" || event.type === "thread_seen") {
      const told = `${event.channel}|${event.thread_ts}`, waits = event.type === "thread_waits";
      const next = (one: Followed) => (waits ? { ...one, unread: 1, marked: String(event.ts) } : one.unread > 0 && latestOf(one) <= Number(event.ts) ? { ...one, unread: 0 } : one);
      return changeThreads((now) => now && now.map((one) => (keyOf(one) === told ? next(one) : one)));
    }
    hear(event);
    const inThread = event.type === "message" && (event.thread_ts || (event.message as RawMessage | undefined)?.thread_ts || event.subtype === "message_deleted");
    if (unheard(event, /^(message|reaction_|thread_)/)) {
      void load("", true);
      for (const one of threads ?? []) if (whole.current.has(keyOf(one))) void readWhole(one.channel, one.root.ts, keyOf(one));
      return;
    }
    if (!inThread && !["reaction_added", "reaction_removed", "thread_subscribed"].includes(event.type)) return;
    clearTimeout(due.current);
    due.current = setTimeout(() => void load(), 250);
  });
  const now = useMinute();
  const page = useRef<HTMLDivElement>(null);
  if (!threads) return <div className="m-threads" aria-busy={!why}>{why && <ReadFailed t={t} why={why} words={t("threadsFailed")} onRetry={() => void load()} />}</div>;
  return (
    <div className="m-threads">
      <div className="m-header"><h1>{t("threads")}</h1></div>
      <UnreadAbove t={t} box={page} threads={threads} onStale={() => void load()} />
      <div className={compact ? "m-threads-list m-compact-theme" : "m-threads-list"} ref={page}>
        {threads.length === 0 && (
          <div className="m-threads-none">
            <I.Thread size={40} />
            <h2>{t("threadsNone")}</h2>
            <p>{t("threadsNoneHelp")}</p>
          </div>
        )}
        {threads.map((one, at) => {
          const place = props.placeOf(one.channel);
          if (!place) return null;
          const key = keyOf(one);
          return (
            <Fragment key={key}>
            {!one.waited && threads[at - 1]?.waited && <div className="m-threads-read" role="separator"><span>{t("threadsRead")}</span></div>}
            <OneThread
              {...props}
              now={now}
              one={one}
              place={place}
              whole={Boolean(whole.current.get(key))}
              actions={props.actionsIn(place, changeIn((each) => keyOf(each) === key))}
              outgoing={outgoing}
              onReplied={(raw) => hear({ ...raw, type: "message", channel: one.channel } as unknown as LiveEvent)}
              onWhole={() => void readWhole(one.channel, one.root.ts, key)}
            />
            </Fragment>
          );
        })}
        {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
        {more && <button type="button" className="m-outline m-threads-more" onClick={() => void load(more)}>{t("threadsMore")}</button>}
      </div>
    </div>
  );
}

/** The pill over the threads while some unread are gone past, come above where the reader is:
 * to what is new in the first of them, or all of them read, the reader staying where they are. */
function UnreadAbove({ t, box, threads, onStale }: { t: Words; box: RefObject<HTMLDivElement | null>; threads: Followed[]; onStale: () => void }) {
  const [above, setAbove] = useState(0);
  const past = () => {
    const list = box.current, top = list?.getBoundingClientRect().top ?? 0;
    return [...(list?.querySelectorAll<HTMLElement>("[data-waits]") ?? [])].filter((end) => end.getBoundingClientRect().bottom <= top);
  };
  useLayoutEffect(() => {
    const list = box.current;
    if (!list) return;
    const count = () => setAbove(past().length);
    count();
    list.addEventListener("scroll", count, { passive: true });
    return () => list.removeEventListener("scroll", count);
  }, [threads]);
  // Read on another of their screens, they wait here no more.
  useLive((event) => event.type === "activity_changed" && above > 0 && onStale());
  if (above === 0) return null;
  // Gone as it is pressed: one on the keys goes on from the thread come to, or the one they are at.
  const goOn = (event: MouseEvent, thread?: Element | null) => event.detail === 0 && thread?.querySelector<HTMLElement>("[data-ts]")?.focus({ preventScroll: true });
  const toFirst = (event: MouseEvent) => {
    const first = past()[0]?.closest(".m-threads-one");
    (first?.querySelector(".m-new-line") ?? first)?.scrollIntoView({ block: "start" });
    goOn(event, first);
  };
  const readAll = async (event: MouseEvent) => {
    const top = box.current?.getBoundingClientRect().top ?? 0;
    goOn(event, [...(box.current?.querySelectorAll(".m-threads-one") ?? [])].find((one) => one.getBoundingClientRect().bottom > top));
    const waiting = new Set(past().map((end) => end.dataset.waits));
    const heard = await Promise.all(threads.filter((one) => waiting.has(keyOf(one))).map((one) => threadSeen(one.channel, one.root.ts, one.replies.at(-1)?.ts ?? "")));
    // Those the server didn't hear of wait still.
    if (heard.includes(false)) onStale();
  };
  return (
    <div className="m-threads-over">
      <div className="m-new-below">
        <button type="button" onClick={toFirst}>
          <I.ArrowUp size={14} />
          {t("threadsUnread", { count: above })}
        </button>
        <button type="button" aria-label={t("markAsRead")} onClick={(event) => void readAll(event)}><I.Close size={12} /></button>
      </div>
    </div>
  );
}

function OneThread(props: {
  t: Words;
  language: string;
  me: Person;
  names: Record<string, string>;
  people: Person[];
  drafts: ReturnType<typeof useDrafts>;
  // What the reader scheduled in each thread, reading that again, and the page of all of it.
  later: { scheduled: WaitingAt; onScheduled: () => unknown; onSeeScheduled: () => void };
  onOpen: (conversation: Conversation) => void;
  one: Followed;
  place: Conversation;
  now: Date;
  whole: boolean;
  actions: MessageActions;
  outgoing: ReturnType<typeof useOutgoing>;
  onReplied: (raw: RawMessage) => void;
  onWhole: () => void;
}) {
  const { t, language, names, one, place, actions, me } = props;
  const callable = useCallable(props.people, place);
  const end = useRef<HTMLDivElement>(null);
  const front = useBefore(end);
  const [tries, setTries] = useState(0);
  const last = one.replies.at(-1)?.ts ?? "";
  // What comes while its end is before the reader stands under no line.
  const inView = useRef(false);
  const looked = useRef({ last, read: 0 });
  if (looked.current.last !== last) looked.current = { last, read: inView.current && front && !one.waited ? Number(last) : looked.current.read };
  // Come to the screen anew, one marked unread is read again.
  useEffect(() => threadOpened(one.channel, one.root.ts), []);
  // Read as its last reply comes before the reader.
  useEffect(() => {
    const box = end.current;
    if (!box || !front || !last) return;
    let marked = one.unread === 0;
    const look = new IntersectionObserver(([seen]) => {
      inView.current = Boolean(seen?.isIntersecting);
      if (!inView.current || marked) return;
      marked = true;
      // Not noted: tried again as it is next before the reader.
      void threadSeen(one.channel, one.root.ts, last).then((heard) => !heard && setTimeout(() => setTries((now) => now + 1), 5000));
    });
    look.observe(box);
    return () => look.disconnect();
  }, [front, last, one.unread, tries]);
  const wrote = [...new Set([one.root.user, ...(one.root.replyUsers ?? [])])];
  // The others in the order they wrote, the reader after them.
  const ids = [...wrote.filter((id) => id !== me.id), ...wrote.filter((id) => id === me.id)];
  // "나만" is said of a thread the reader alone wrote in; one they hid is unnamed (hidePeople.tsx).
  const named = useNamed(t, language, me.id);
  const who = ids.every((id) => id === me.id) ? [t("threadsOnlyMe")] : ids.map((id) => (id === me.id ? t("youWord") : named.covered(id) ? t("hiddenPerson") : (names[id] ?? ""))).filter(Boolean);
  const hidden = Math.max(0, (one.root.replyCount ?? 0) - one.replies.length);
  const inside: MessageActions = { ...actions, onThread: undefined, onMarkUnread: actions.onMarkUnread && ((ts) => actions.onMarkUnread?.(ts, { ts: one.root.ts, replies: one.replies })) };
  const readTo = one.marked === undefined ? Math.max(Number(one.read), looked.current.read) : Number(one.marked);
  const firstUnread = one.replies.find((reply) => Number(reply.ts) > readTo && reply.user !== me.id)?.ts;
  const place_ = `${one.channel}|${one.root.ts}`;
  const sentAt = (ts: string) => threadTime(t, language, when(ts), props.now);
  // One may only stay to be read.
  const shut = useThreadShut(place, one.channel);
  return (
    <CalledIn.Provider value={place}><section className="m-threads-one" aria-label={named.conversation(place)}>
      <header>
        <button type="button" data-leads onClick={() => props.onOpen(place)}>
          {place.kind !== "channel" ? named.conversation(place) : (
            <span className="m-channel-named"><MarkOf id={place.id} size={15} />{place.name}<AlikePlace id={place.id} /></span>
          )}
        </button>
        <small className="m-dim">{namesTogether(who)}</small>
      </header>
      <div className="m-threads-card" onKeyDown={pastLast}>
        <Message t={t} language={language} message={one.root} follows={false} actions={inside} names={names} sent={sentAt(one.root.ts)} />
        {hidden > 0 && <button type="button" className="m-threads-rest" onClick={props.onWhole}>{t("threadsRest", { count: hidden })}</button>}
        {withWaiting(one.replies, props.outgoing.waiting.filter((sent) => isSame(sent.channel, one.channel) && sent.thread === one.root.ts)).map((reply) => (
          <div key={rowKey(reply)}>
            {reply.ts === firstUnread && <div className="m-new-line" role="separator"><span>{t("newItems")}</span></div>}
            <Message t={t} language={language} message={reply} follows={false} actions={inside} names={names} alsoIn={{ channel: place.id, kind: place.kind }} sent={sentAt(reply.ts)} />
          </div>
        ))}
        <div ref={end} data-waits={one.unread > 0 ? place_ : undefined} />
        {shut ? <div className="m-archived-bar">{t(shut)}</div> : <Composer
          t={t} language={language}
          current={place}
          people={callable}
          thread
          placeholder={t("threadsReply")}
          draft={props.drafts.drafts[place_]?.blocks}
          draftFiles={props.drafts.drafts[place_]?.files}
          draftsKnown={props.drafts.known}
          place={place_}
          names={names}
          onDraft={(text, blocks, files) => props.drafts.save(one.channel, one.root.ts, text, blocks, false, files)}
          onSend={async (text, also, blocks) =>
            whyNotSent(await props.outgoing.send({ channel: one.channel, thread: one.root.ts, broadcast: Boolean(also) }, text, blocks, (answer) => props.onReplied(answer.message as RawMessage)))
          }
          onSendFiles={(text, blocks, files, shown, also) => sendFiles(one.channel, one.root.ts, text, blocks, files, shown, also)}
          onSchedule={async (said, at) => {
            const answer = await scheduleAt({ channel: one.channel, thread: one.root.ts, broadcast: said.broadcast }, said, at);
            void props.later.onScheduled();
            return failure(answer);
          }}
          scheduled={props.later.scheduled[place_]} onSeeScheduled={props.later.onSeeScheduled}
        />}
      </div>
    </section></CalledIn.Provider>
  );
}
