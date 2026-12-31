// Whether something written in a huddle's thread waits for the reader who talks in it: what another writes there does,
// till the thread is seen to its end — in the huddle's window, in the conversation's pane or, as the server says of a
// thread the reader follows, on another screen of theirs.
import { useEffect, useRef, useState } from "react";

import { callMethod, list } from "../api";
import { useSignedInID } from "../kept";
import { useLive } from "../liveBus";
import { isNews } from "../quietLines";
import type { RawMessage } from "../raw";

export function useThreadWaits(channel: string, root: string): boolean {
  const me = useSignedInID();
  const [waits, setWaits] = useState(false);
  const due = useRef(0);
  // quiet: the mark stays as it was, asked again as the reader's activity changes.
  const ask = () => void callMethod("conversations.replies", { channel, ts: root, limit: "1" }).then((answer) => {
    const thread = answer.ok ? list<RawMessage>(answer, "messages")?.[0] : undefined;
    if (thread?.subscribed) setWaits((thread.unread_count ?? 0) > 0);
  });
  useEffect(() => {
    setWaits(false);
    ask();
    return () => window.clearTimeout(due.current);
  }, [channel, root]);
  useLive((event) => {
    if (event.type === "activity_changed") {
      window.clearTimeout(due.current);
      due.current = window.setTimeout(ask, 400);
    }
    if (event.channel !== channel || event.thread_ts !== root) return;
    if (event.type === "thread_seen") setWaits(false);
    else if (event.type === "thread_waits" || (event.type === "message" && !event.is_ephemeral && isNews(event as { user?: unknown; subtype?: string }, me))) setWaits(true);
  });
  return waits;
}
