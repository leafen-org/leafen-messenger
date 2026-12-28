// What the reader has marked, read from the server: the open
// conversation's pins, their saved messages (a page at a time, with how
// many there are), and everything they have scheduled (and where: over a
// conversation's box, a thread's, and under the message that has one).
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { callMethod, list, nextCursor } from "./api";
import { reacted } from "./events";
import { inviteesGone, withWhoCame } from "./invitees";
import { useLive } from "./liveBus";
import type { Change } from "./messageActions";
import type { PinEvent, PinnedItem } from "./pinsWire.generated";
import { waitingAt, type Scheduled } from "./scheduled";
import { reloadScheduledComments } from "./scheduledComments";
import type { SavedItem } from "./starsWire.generated";
import { waitingIn } from "./waitingFiles";
import { readSavedFiles } from "./SavedFiles";
import type { RawMessage } from "./raw";
import { useRedone } from "./useRedone";
import type { ReactionEvent } from "./reactionsWire.generated";
import type { ShownMessage } from "./Message";

/** How many saved messages a page holds. */
const SAVED_PAGE = 50;

const DAY_MS = 86_400_000;
const readScheduled = () => callMethod("chat.scheduledMessages.list");

export function useMarks(shown: (raw: RawMessage) => ShownMessage, openID: () => string | undefined) {
  // What is done to a message while either list is being read is so in what comes too.
  const { now: pinned, set: setPinned, change: changePinned, begin: beginPins } = useRedone<ShownMessage[]>([]);
  const { now: saved, set: setSaved, change: changeSaved, begin: beginSaved } = useRedone<(ShownMessage & { channelName: string; channel: string })[]>([]);
  const [scheduledAll, setScheduledAll] = useState<Scheduled[]>([]);
  const shownRef = useRef(shown);
  shownRef.current = shown;
  useLive((event) => {
    const gone = inviteesGone(event);
    if (!gone) return;
    changePinned((now) => withWhoCame(now, gone));
    changeSaved((now) => withWhoCame(now, gone));
  });
  // A file deleted leaves the scheduled messages it was to go with, and one with nothing left goes too.
  useLive((event) => {
    if (event.type === "file_deleted" && scheduledAll.some((one) => one.files.some((file) => file.id === event.file_id))) void loadScheduled();
  });
  // A read that fails leaves what was shown and is tried again in a while,
  // once however often it failed.
  const retries = useRef(new Map<string, number>());
  const later = (key: string, again: () => void) => {
    if (!retries.current.has(key)) retries.current.set(key, window.setTimeout(() => (retries.current.delete(key), again()), 3000));
  };
  const loadPins = useCallback(async (channel: string) => {
    const reading = beginPins();
    const answer = await callMethod("pins.list", { channel });
    reading.over();
    // The reader went on to another conversation meanwhile.
    if (openID() !== channel) return;
    const items = list<Omit<PinnedItem, "message"> & { message: RawMessage }>(answer, "items");
    if (!items) {
      setPinned([]);
      later(`pins ${channel}`, () => channel === openID() && void loadPins(channel));
      return;
    }
    setPinned(reading.so(items.map((item) => ({ ...shownRef.current(item.message), pinnedBy: item.created_by ?? "" }))));
  }, []);
  // onItsWay takes the reading already asked for, as a conversation opens; what was just changed asks anew.
  const scheduledOnWay = useRef<ReturnType<typeof readScheduled> | null>(null);
  const loadScheduled = useCallback(async (onItsWay = false) => {
    void reloadScheduledComments(onItsWay);
    const reading = (onItsWay && scheduledOnWay.current) || readScheduled();
    scheduledOnWay.current = reading;
    const answer = await reading;
    if (scheduledOnWay.current === reading) scheduledOnWay.current = null;
    const items = list(answer, "scheduled_messages");
    if (!items) {
      later("scheduled", () => void loadScheduled());
      return;
    }
    const all = items.map(
      (item) => ({
        id: item.id,
        channel: item.channel_id,
        thread: item.thread_ts,
        broadcast: item.reply_broadcast,
        at: new Date(item.post_at * 1000),
        text: item.text,
        blocks: item.blocks,
        files: waitingIn(item),
        created: item.date_created,
      }),
    );
    setScheduledAll(all);
  }, []);
  const scheduledIn = useMemo(() => waitingAt(scheduledAll), [scheduledAll]);
  // The first due goes within seconds of its time, by the server's hand: read again then, and now and then while it can't go.
  useEffect(() => {
    const first = Math.min(...scheduledAll.map((one) => one.at.getTime()));
    if (!Number.isFinite(first)) return;
    const till = first + 8_000 - Date.now();
    const timer = window.setTimeout(() => till <= DAY_MS && void loadScheduled(), till > 0 ? Math.min(till, DAY_MS) : 60_000);
    return () => window.clearTimeout(timer);
  }, [scheduledAll]);
  // The saved messages a page at a time, the newest saved first: what is
  // shown is read again as a whole as anything changes, and the next page as
  // the list's end comes into view (SavedPage). The files are read apart.
  const [savedTotal, setSavedTotal] = useState(0);
  const [savedEnd, setSavedEnd] = useState({ left: false, reading: false, why: "" });
  const savedNext = useRef("");
  const savedShown = useRef(0);
  const reading = useRef(false);
  type SavedRaw = Omit<SavedItem, "message" | "file"> & { message?: RawMessage };
  const savedOf = (items: SavedRaw[]) => items
    .filter((item): item is SavedRaw & { channel: string; message: RawMessage } => Boolean(item.message && item.channel))
    .map((item) => ({ ...shownRef.current(item.message), saved: true, channel: item.channel, channelName: item.channel }));
  const loadSaved = useCallback(async () => {
    readSavedFiles();
    const asked = savedNext.current;
    const since = beginSaved();
    const answer = await callMethod("stars.list", { types: "message", limit: String(Math.max(SAVED_PAGE, savedShown.current)) });
    since.over();
    const items = list<SavedRaw>(answer, "items");
    if (!items) {
      later("saved", () => void loadSaved());
      return;
    }
    // A page read on meanwhile is read again with this.
    if (savedNext.current !== asked) return void loadSaved();
    const read = savedOf(items), messages = since.so(read);
    savedNext.current = nextCursor(answer);
    savedShown.current = messages.length;
    setSavedTotal((Number((answer.paging as { total?: number } | undefined)?.total) || read.length) - (read.length - messages.length));
    setSavedEnd({ left: savedNext.current !== "", reading: false, why: "" });
    setSaved(messages);
  }, []);
  const loadMoreSaved = useCallback(async () => {
    const cursor = savedNext.current;
    if (!cursor || reading.current) return;
    reading.current = true;
    setSavedEnd((end) => ({ ...end, reading: true, why: "" }));
    const since = beginSaved();
    const answer = await callMethod("stars.list", { types: "message", limit: String(SAVED_PAGE), cursor });
    since.over();
    reading.current = false;
    // Read again from the first meanwhile: this page is of the list before.
    if (savedNext.current !== cursor) return;
    const items = list<SavedRaw>(answer, "items");
    if (!items) return setSavedEnd({ left: true, reading: false, why: answer.ok ? "" : answer.error });
    savedNext.current = nextCursor(answer);
    const read = savedOf(items), more = since.so(read);
    if (more.length < read.length) setSavedTotal((count) => count - (read.length - more.length));
    setSavedEnd({ left: savedNext.current !== "", reading: false, why: "" });
    setSaved((old) => {
      const all = [...old, ...more.filter((one) => !old.some((was) => was.channel === one.channel && was.ts === one.ts))];
      savedShown.current = all.length;
      return all;
    });
  }, []);
  // Both change with the conversation's own (useMessageChange.ts): one deleted is in neither, nor counted among those
  // saved, its mark left for its replies or not; one back again is read where it stood.
  const savedNow = useRef(saved);
  savedNow.current = saved;
  const change = useCallback<Change>((ts, how) => {
    const next = (one: ShownMessage) => {
      const now = how(one);
      return now?.subtype === "tombstone" ? null : now;
    };
    changePinned((now) => (now.some((one) => one.ts === ts) ? now.flatMap((one) => (one.ts === ts ? next(one) ?? [] : one)) : now));
    const kept = savedNow.current.find((one) => one.ts === ts);
    if (kept && !next(kept)) {
      // Once, where both the conversation and the one beside it say so.
      savedNow.current = savedNow.current.filter((one) => one !== kept);
      setSavedTotal((count) => Math.max(0, count - 1));
    }
    changeSaved((now) => (now.some((one) => one.ts === ts)
      ? now.flatMap((one) => {
        const changed = one.ts === ts ? next(one) : one;
        return changed ? { ...changed, channel: one.channel, channelName: one.channelName } : [];
      }) : now));
  }, []);
  const putBack = useCallback((message: ShownMessage) => {
    const channel = openID();
    if (message.pinnedBy && channel) void loadPins(channel);
    if (message.saved) void loadSaved();
  }, []);
  useLive((event) => {
    if (event.type !== "file_deleted") return;
    const without = <T extends ShownMessage>(list: T[]) =>
      list.map((one) => (one.files?.some((file) => file.id === event.file_id) ? { ...one, files: one.files.filter((file) => file.id !== event.file_id) } : one));
    changePinned(without);
    changeSaved(without);
  });
  // What is done in a conversation that isn't open is said of no message on the screen but the saved ones: a reaction, a pin.
  const marked = (channel: string, ts: string | undefined, how: (one: ShownMessage) => Partial<ShownMessage>) => {
    const here = (one: { channel: string; ts: string }) => one.channel === channel && one.ts === ts;
    changeSaved((now) => (now.some(here) ? now.map((one) => (here(one) ? { ...one, ...how(one) } : one)) : now));
  };
  useLive((event) => {
    if (event.type === "reaction_added" || event.type === "reaction_removed") {
      const { item, reaction, user } = event as unknown as ReactionEvent;
      marked(item.channel, item.ts, (one) => ({ reactions: reacted(one.reactions, reaction, user, event.type === "reaction_added") }));
    } else if (event.type === "pin_added" || event.type === "pin_removed") {
      const { item, user } = event as unknown as PinEvent;
      marked(item.channel, item.message?.ts, () => ({ pinnedBy: event.type === "pin_added" ? user : undefined }));
    }
  });
  const savedRead = { ...savedEnd, next: () => void loadMoreSaved(), again: () => void loadMoreSaved() };
  return { pinned, saved, savedTotal, savedRead, scheduledAll, scheduledIn, loadPins, loadScheduled, loadSaved, change, putBack };
}
