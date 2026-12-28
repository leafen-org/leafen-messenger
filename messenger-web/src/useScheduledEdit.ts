// Editing a scheduled message: it opens its conversation as a "new message"
// view of it, its words and files in the box — a reply's in its thread's box,
// open beside —; the box's ✓ keeps the changes for the same
// time, its ▾ sends it now or keeps it as a draft. Opening another conversation
// leaves it as it was.
import { useState } from "react";

import { failure } from "./api";
import type { Conversation } from "./Frame";
import { itsTime, scheduleAnew, scheduledBlocks, sendScheduledNow, type Said, type Scheduled } from "./scheduled";
import type { WaitingFile } from "./waitingFiles";

export function useScheduledEdit(o: {
  open: (conversation: Conversation) => Promise<void>;
  placeOf: (channel: string) => Conversation | null;
  // Opens a conversation at a thread in it, the thread beside.
  openThread: (channel: string, ts: string) => void;
  reload: () => Promise<void>;
  // Opens the page of the scheduled messages.
  toList: () => void;
  // It made a draft instead, in one step, and words kept as a draft by themselves (useDrafts.ts).
  toDraft: (item: Scheduled, said: Said) => Promise<{ ok: boolean; error?: string }>;
  saveDraft: (channel: string, thread: string, text: string, blocks: string, files: WaitingFile[]) => Promise<boolean>;
}) {
  const [item, setItem] = useState<Scheduled | null>(null);
  // Each answers what went wrong (null when it went), the box kept when it did.
  const finish = async (it: Scheduled, then: () => Promise<string | null>): Promise<string | null> => {
    if (itsTime(it)) {
      setItem(null);
      await o.reload();
      return "already_sent";
    }
    const why = await then();
    if (why) return why;
    setItem(null);
    await o.reload();
    return null;
  };
  const editing = item
    ? {
        // Saved, the scheduled messages show it among them.
        onSave: async (said: Said) => {
          const why = await finish(item, async () => failure(await scheduleAnew(item, said)));
          if (!why) o.toList();
          return why;
        },
        onSendNow: (said: Said) => finish(item, () => sendScheduledNow(item, said)),
        onToDraft: (said: Said) =>
          finish(item, async () => {
            const { ok, error = "network" } = await o.toDraft(item, said);
            if (ok) return null;
            if (error !== "invalid_scheduled_message_id") return error;
            if (itsTime(item)) return "already_sent";
            // Let go of on another device meanwhile: what is written here is a draft by itself.
            return (await o.saveDraft(item.channel, item.thread ?? "", said.text, said.blocks ?? "", said.files)) ? null : "network";
          }),
      }
    : undefined;
  const blocks = item && (item.text.trim() || !item.files.length)
    ? (scheduledBlocks(item) ? item.blocks : [{ type: "rich_text", elements: [{ type: "rich_text_section", elements: [{ type: "text", text: item.text }] }] }])
    : undefined;
  return {
    start: async (it: Scheduled) => {
      const place = o.placeOf(it.channel);
      if (!place) return;
      if (it.thread) o.openThread(it.channel, it.thread);
      else await o.open(place);
      setItem(it);
    },
    clear: () => setItem(null),
    // A reply edited in its thread's box goes with it.
    closed: () => setItem((now) => (now?.thread ? null : now)),
    frame: item && editing ? { id: item.id, thread: item.thread, broadcast: item.broadcast, saved: (item.created ?? 0) * 1000, blocks, files: item.files, editing } : undefined,
  };
}
