// The open conversation's messages as far back as the reader has scrolled, read
// a page at a time: the newest page first, the page before it each time the
// list reaches its top (conversations.history's cursor), and the newest page
// again after the live line comes back, merged with what was there so nothing
// that happened while it was down is missing. Going to a message reads the
// messages up to it and after it, the newer ones then read as the list reaches
// its bottom; until the newest is shown, new messages are left for that
// reading. What is done to the messages while a page is on its way is done to
// it too (useRedone.ts). A thread is read to its end, page by page.
import { startTransition, useCallback, useEffect, useMemo, useRef, useState } from "react";

import { useAlone, withAlone } from "./aloneLines";
import { callMethod, list, nextCursor } from "./api";
import { keepPage, keptFrom, keptPage, letGoOfPage } from "./keptPages";
import { letGoOfPlace } from "./listPlaces";
import type { RawMessage, Thread } from "./raw";
import type { ShownMessage } from "./Message";
import { useRedone } from "./useRedone";

const PAGE = "50";
/** How many messages are read before and after the one gone to. */
export const HALF = Number(PAGE) / 2;

// How two message timestamps compare: "1700000000.000100" as numbers.
const at = (ts: string) => Number(ts);

// Those of a page that aren't there yet.
const fresh = (page: ShownMessage[], now: ShownMessage[]) => page.filter((message) => !now.some((known) => known.ts === message.ts));

/** Messages as something done to them left them, kept to those read (was): one put back from further up, or come
 * further on, while there is more to read there, is left for the page it is on. */
function within(now: ShownMessage[], was: ShownMessage[], older: boolean, behind: boolean): ShownMessage[] {
  const from = older ? at(was[0]?.ts ?? "0") : 0;
  const to = behind ? at(was.at(-1)?.ts ?? "0") : Infinity;
  const read = (one: ShownMessage) => at(one.ts) >= from && at(one.ts) <= to;
  return now === was || now.every(read) ? now : now.filter(read);
}

export function useHistory(shown: (raw: RawMessage) => ShownMessage, openID: () => string | undefined) {
  const { now: messages, set: setMessages, change: done, begin } = useRedone<ShownMessage[]>([]);
  // Where the page before the oldest shown starts; "" once the conversation's
  // first message is shown, so its welcome can be.
  const [older, setOlder] = useState("");
  const [loaded, setLoaded] = useState(false);
  // Whether newer messages than the newest shown are left to read, after
  // going to an older message.
  const [behind, setBehind] = useState(false);
  // Both as they are from now on, for what is done next, drawn or not yet.
  const olderRef = useRef("");
  const behindRef = useRef(false);
  const left = (above: string, below: boolean) => {
    olderRef.current = above;
    behindRef.current = below;
    setOlder(above);
    setBehind(below);
  };
  // A page put on to those shown, on its way.
  const paging = useRef(false);
  const shownNow = useRef(messages);
  shownNow.current = messages;
  // The page read last by around, for where the reader last read: none
  // while one is read, or where it didn't come.
  const lastPage = useRef<RawMessage[] | null>(null);
  // A read that failed — never shown as no messages: why, where (above the
  // oldest shown, or below the newest), and reading it again.
  type Failure = { why: string; at: "top" | "bottom"; again: () => void };
  const [failure, showFailure] = useState<Failure | null>(null);
  const failed = useRef<Failure | null>(null);
  const setFailure = (now: Failure | null) => showFailure((failed.current = now));
  // How often the list was begun anew: a page asked for before that is let go. What it is begun with, on its way.
  const begun = useRef(0);
  const anew = () => ((paging.current = false), ++begun.current);
  const opening = useRef<Promise<unknown>>(undefined);

  /** Something done to the messages: to those shown, and to a page on its way. */
  const change = useCallback((how: (now: ShownMessage[]) => ShownMessage[]) => {
    const above = olderRef.current !== "", below = behindRef.current;
    done(how, (now) => within(how(now), now, above, below));
  }, []);
  // A page put to those shown, with what was done to them since it was asked for.
  const put = (reading: ReturnType<typeof begin>, all: (now: ShownMessage[]) => ShownMessage[], above: string, below: boolean) => {
    setMessages((now) => {
      const read = all(now);
      return read === now ? now : within(reading.so(read), read, above !== "", below);
    });
    left(above, below);
  };

  // The conversation whose newest messages are shown, "" while they are read
  // or older ones are: kept as they stand, for when it is opened again.
  const newestOf = useRef("");
  useEffect(() => {
    if (newestOf.current && newestOf.current === openID()) keepPage(newestOf.current, messages);
  }, [messages]);

  /** The conversation's newest page, in place of what was shown — what it
   * last showed, if it was open before, until the page comes; null when
   * it didn't come, or another conversation is open by then. */
  const first = useCallback(
    async (channel: string): Promise<RawMessage[] | null> => {
      const mine = anew();
      newestOf.current = "";
      setMessages([]);
      // The press draws whose conversation it is first; a whole list of
      // messages comes right after, and gives way to another press.
      startTransition(() => setMessages(keptPage(channel)));
      left("", false);
      setLoaded(false);
      setFailure(null);
      const reading = begin();
      const asking = callMethod("conversations.history", { channel, limit: PAGE });
      opening.current = asking;
      const answer = await asking;
      reading.over();
      if (openID() !== channel || mine !== begun.current) return null;
      if (!answer.ok) {
        // Not the reader's to read any more: nothing of it stays.
        if (answer.error === "channel_not_found") {
          letGoOfPage(channel);
          setMessages([]);
        }
        setFailure({ why: answer.error, at: "top", again: () => void first(channel) });
        return null;
      }
      const page = (list<RawMessage>(answer, "messages") ?? []).reverse();
      const read = page.map(shown);
      newestOf.current = channel;
      put(reading, () => read, nextCursor(answer), false);
      setLoaded(answer.ok);
      return page;
    },
    [shown, openID],
  );

  /** The conversation's newest page, shown at its end wherever the reader was in it. */
  const newest = useCallback((channel: string) => (letGoOfPlace(channel), first(channel)), [first]);

  /** The messages up to one (it too) and those after it, in place of what
   * was shown (meanwhile, what is given); whether it was found, null when they
   * didn't come or another conversation is open by then. */
  const around = useCallback(
    async (channel: string, ts: string, meanwhile: ShownMessage[] = []): Promise<boolean | null> => {
      const mine = anew();
      lastPage.current = null;
      newestOf.current = "";
      setMessages([]);
      if (meanwhile.length > 0) startTransition(() => setMessages(meanwhile));
      left("", false);
      setLoaded(false);
      setFailure(null);
      const half = String(HALF);
      const reading = begin();
      const asking = Promise.all([
        callMethod("conversations.history", { channel, latest: ts, inclusive: "true", limit: half }),
        callMethod("conversations.history", { channel, oldest: ts, limit: half }),
      ]);
      opening.current = asking;
      const [upTo, after] = await asking;
      reading.over();
      if (openID() !== channel || mine !== begun.current) return null;
      if (!upTo.ok || !after.ok) {
        setFailure({ why: upTo.ok ? (after.ok ? "" : after.error) : upTo.error, at: "top", again: () => void around(channel, ts) });
        return null;
      }
      const page = [...(list<RawMessage>(upTo, "messages") ?? []).reverse(), ...(list<RawMessage>(after, "messages") ?? []).reverse()];
      const read = page.map(shown), more = after.has_more === true;
      lastPage.current = page;
      newestOf.current = more ? "" : channel;
      put(reading, () => read, nextCursor(upTo), more);
      setLoaded(upTo.ok);
      return page.some((message) => message.ts === ts);
    },
    [shown, openID],
  );

  /** The messages around where the reader last read, read in place of what
   * was shown; the first one after it ("" for none), null when they didn't
   * come or another conversation is open by then. */
  const fromRead = useCallback(
    async (channel: string, read: string): Promise<string | null> => {
      const page = (await around(channel, read, keptFrom(channel, read, HALF))) === null ? null : lastPage.current;
      return page && (page.find((message) => Number(message.ts) > Number(read))?.ts ?? "");
    },
    [around],
  );

  /** The page after the newest shown, put below it. */
  const loadNewer = useCallback(async () => {
    const channel = openID();
    const newest = shownNow.current[shownNow.current.length - 1];
    if (!channel || !newest || !behindRef.current || paging.current) return;
    paging.current = true;
    const mine = begun.current, reading = begin();
    try {
      setFailure(null);
      const answer = await callMethod("conversations.history", { channel, oldest: newest.ts, limit: PAGE });
      reading.over();
      if (openID() !== channel || mine !== begun.current) return;
      if (!answer.ok) {
        setFailure({ why: answer.error, at: "bottom", again: () => void loadNewer() });
        return;
      }
      const page = (list<RawMessage>(answer, "messages") ?? []).reverse().map(shown);
      put(reading, (now) => [...now, ...fresh(page, now)], olderRef.current, answer.has_more === true);
    } finally {
      if (mine === begun.current) paging.current = false;
    }
  }, [shown, openID]);

  /** A new message from the live line, put below the newest shown — left
   * for reading on while newer ones are still to read. */
  const append = useCallback((message: ShownMessage) => change((now) => (now.some((known) => known.ts === message.ts) ? now : [...now, message])), []);

  /** The page before the oldest shown, put above it. */
  const loadOlder = useCallback(async () => {
    const channel = openID();
    const cursor = olderRef.current;
    if (!channel || !cursor || paging.current) return;
    paging.current = true;
    const mine = begun.current, reading = begin();
    try {
      setFailure(null);
      const answer = await callMethod("conversations.history", { channel, cursor, limit: PAGE });
      reading.over();
      if (openID() !== channel || mine !== begun.current) return;
      if (!answer.ok) {
        setFailure({ why: answer.error, at: "top", again: () => void loadOlder() });
        return;
      }
      const page = (list<RawMessage>(answer, "messages") ?? []).reverse().map(shown);
      put(reading, (now) => [...fresh(page, now), ...now], nextCursor(answer), behindRef.current);
    } finally {
      if (mine === begun.current) paging.current = false;
    }
  }, [shown, openID]);

  /** The newest page again, after the live line was down: new messages,
   * edits, reactions and deletions in it replace what was shown from its
   * oldest on; when more came than a page holds, the page stands alone and
   * what came before it is read on scrolling up. What didn't come while it
   * was down is asked for again itself. */
  const catchUp = useCallback(async () => {
    const channel = openID();
    // One being opened comes first: its answer may be from before the line came back.
    await opening.current;
    if (!channel || openID() !== channel) return;
    const missed = failed.current;
    if (missed) {
      missed.again();
      // It was all of the conversation, not a page beside those shown.
      if (newestOf.current === "" && !behindRef.current) return;
    }
    // Further on than what is shown, the reading on brings it.
    if (behindRef.current) return;
    const mine = begun.current, reading = begin();
    const answer = await callMethod("conversations.history", { channel, limit: PAGE });
    reading.over();
    if (openID() !== channel || mine !== begun.current || !answer.ok) return;
    const page = (list<RawMessage>(answer, "messages") ?? []).reverse().map(shown);
    const cursor = nextCursor(answer);
    const oldest = page[0];
    const newestShown = shownNow.current[shownNow.current.length - 1];
    if (!cursor || !oldest || !newestShown || at(newestShown.ts) < at(oldest.ts)) return put(reading, () => page, cursor, false);
    put(reading, (now) => [...now.filter((message) => at(message.ts) < at(oldest.ts)), ...page], olderRef.current, false);
  }, [shown, openID]);

  /** The conversation's history changed at once — messages of before came
   * into it, or many went: what is above the oldest shown is read again, and
   * the newest, for those that came among what is shown (a copy of a shared
   * channel brought back from being archived here, filled in). */
  const changed = useCallback(
    async (channel: string) => {
      const oldest = shownNow.current[0];
      if (openID() !== channel) return;
      if (!oldest) return void first(channel);
      const mine = begun.current, reading = begin();
      const newest = await callMethod("conversations.history", { channel, limit: PAGE });
      reading.over();
      if (openID() !== channel || mine !== begun.current) return;
      if (newest.ok) {
        const came = (list<RawMessage>(newest, "messages") ?? []).map(shown);
        const below = behindRef.current;
        put(reading, (now) => {
          const all = within([...now, ...fresh(came, now)].sort((a, b) => at(a.ts) - at(b.ts)), now, true, below);
          return all.length > now.length ? all : now;
        }, olderRef.current, below);
      }
      if (olderRef.current) return;
      const further = begin();
      const answer = await callMethod("conversations.history", { channel, latest: oldest.ts, limit: PAGE });
      further.over();
      if (openID() !== channel || mine !== begun.current || !answer.ok) return;
      const page = (list<RawMessage>(answer, "messages") ?? []).reverse().map(shown);
      put(further, (now) => [...fresh(page, now), ...now], nextCursor(answer), behindRef.current);
    },
    [shown, openID, first],
  );

  // With what was said to the reader alone, among them.
  const start = loaded && !older, alone = useAlone(openID() ?? "");
  const drawn = useMemo(() => withAlone(messages, alone, { start, behind }), [messages, alone, start, behind]);
  return { messages: drawn, change, changed, start, behind, failure, loadOlder, loadNewer, first, newest, around, fromRead, append, catchUp };
}

/** A thread from its parent to its last reply, page by page — with why it
 * stopped, should a page after the first fail (never shown as the whole
 * thread); null with why when not even its first page could be read. What
 * was read so far is told page by page while more is left (soFar). */
export async function readThread(
  channel: string,
  ts: string,
  shown: (raw: RawMessage) => ShownMessage,
  soFar?: (thread: Thread) => void,
): Promise<{ thread: Thread | null; why?: string }> {
  const all: RawMessage[] = [];
  let cursor = "";
  let why: string | undefined;
  do {
    const answer = await callMethod("conversations.replies", { channel, ts, ...(cursor ? { cursor } : {}) });
    if (!answer.ok) {
      why = answer.error;
      break;
    }
    all.push(...(list<RawMessage>(answer, "messages") ?? []).filter((message) => !all.some((known) => known.ts === message.ts)));
    cursor = nextCursor(answer);
    if (cursor && all.length > 0) soFar?.({ parent: shown(all[0]!), replies: all.slice(1).map(shown), reading: true });
  } while (cursor);
  const page = all.map(shown);
  if (page.length === 0) return { thread: null, why };
  return { thread: { parent: page[0], replies: page.slice(1), stopped: why }, why };
}
