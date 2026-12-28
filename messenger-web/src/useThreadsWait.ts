// Whether a thread the reader follows has replies they haven't read: its row
// in the sidebar stands out until they have, counting those that call on them;
// and whether agents work in any of
// their threads, which the sidebar has a row for too (codeStates.ts).
import { useEffect, useRef, useState } from "react";

import { callMethod } from "./api";
import { noteAgentThreads } from "./codeStates";
import { useLive } from "./liveBus";
import { unheard } from "./unheard";

export type ThreadsWait = { waits: boolean; calls: number };

export function useThreadsWait(): ThreadsWait {
  const [waits, setWaits] = useState<ThreadsWait>({ waits: false, calls: 0 });
  const due = useRef<ReturnType<typeof setTimeout>>(undefined);
  const read = () => void callMethod("client.counts", { only: "threads" }).then((answer) => {
    // quiet: the mark stays as it was, read again as activity changes and the line comes back.
    if (!answer.ok) return;
    const { has_unreads: now, mention_count: calls } = answer.threads;
    setWaits((was) => (was.waits === now && was.calls === calls ? was : { waits: now, calls }));
    noteAgentThreads(answer.threads.has_agent_sessions);
  });
  useEffect(() => {
    read();
    return () => clearTimeout(due.current);
  }, []);
  useLive((event) => {
    // Following a thread, or no more, changes which of them wait too.
    if (!["activity_changed", "thread_subscribed"].includes(event.type) && !(event.type === "agent_session" && event.thread_ts) && !unheard(event, /^(activity_changed|thread_subscribed)$/)) return;
    clearTimeout(due.current);
    due.current = setTimeout(read, 400);
  });
  return waits;
}
