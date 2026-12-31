// An agent's session: a thread agents work in, with its title — anyone in the
// conversation may rename it — and its status; while an agent works, a working
// line, with a stop button when the agent listens for one. A whole code
// channel's is said by its own bar (CodeChannel.tsx).
import { useEffect, useRef, useState } from "react";

import { fieldEnter, fieldGivesUp } from "@leafen/shared-web/fieldKeyBoundary";
import { useSavedAsItGoes } from "@leafen/shared-web/typedOver";
import { leftSaying } from "@leafen/shared-web/writtenTogether";
import { act } from "./act";
import type { AgentSession, AgentSessionEvent } from "./agentsWire.generated";
import { callMethod } from "./api";
import { useLive } from "./liveBus";
import type { Words } from "./words";

type Session = Pick<AgentSession, "title" | "status" | "stoppable">;

// The answers that say there is no session here: no bar, nothing to ask again.
const NONE = ["session_not_found", "channel_not_found", "thread_ts_not_allowed", "thread_ts_required"];
// How long one that couldn't be read waits to be asked again.
const READ_AGAIN = 30_000;

/** A session as it is, read as it shows and kept as it changes: a thread's, or a whole code channel's; null for none. */
export function useSession(channel: string, thread?: string): Session | null {
  const [session, setSession] = useState<Session | null>(null);
  useEffect(() => {
    setSession(null);
    let alive = true;
    let again = 0;
    // One that couldn't be read is asked again in a while; what the live
    // line tells of it meanwhile draws it at once.
    const read = () =>
      void callMethod("agents.sessions.info", placeOf(channel, thread)).then((answer) => {
        if (!alive) return;
        if (answer.ok) setSession(answer.session);
        else if (!NONE.includes(answer.error)) again = window.setTimeout(read, READ_AGAIN);
      });
    read();
    return () => {
      alive = false;
      window.clearTimeout(again);
    };
  }, [channel, thread]);
  useLive((event) => {
    if (event.type !== "agent_session" || event.channel !== channel || event.thread_ts !== thread) return;
    setSession(event as unknown as AgentSessionEvent);
  });
  return session;
}

const placeOf = (channel: string, thread?: string) => ({ channel_id: channel, ...(thread ? { thread_ts: thread } : {}) });

export function SessionBar({ t, channel, thread }: { t: Words; channel: string; thread: string }) {
  const session = useSession(channel, thread);
  const [naming, setNaming] = useState<string | null>(null);
  const opened = useRef("");
  // Its thread closed with the name still being written, the name is kept as if it were left.
  const goes = useRef(() => {});
  useSavedAsItGoes(() => goes.current());
  const place = placeOf(channel, thread);
  if (!session) return null;
  const rename = async () => {
    const title = naming?.trim() ?? "";
    setNaming(null);
    // The agent may have named it meanwhile.
    const said = title && leftSaying(opened.current, title, session.title);
    if (said) await act("agents.sessions.setTitle", { ...place, title: said });
  };
  goes.current = () => { if (naming !== null) void rename(); };
  return (
    <div className="m-session" role="group" aria-label={t("sessionLabel")}>
      <div className="m-session-head">
        {naming !== null ? (
          <input className="m-session-name" autoFocus value={naming} maxLength={200} aria-label={t("sessionRename")}
            onChange={(event) => setNaming(event.target.value)} onBlur={() => void rename()}
            onKeyDown={(event) => (fieldEnter(event) ? void rename() : fieldGivesUp(event) ? setNaming(null) : undefined)} />
        ) : (
          <button type="button" className="m-plain m-session-title" title={t("sessionRename")} onClick={() => ((opened.current = session.title), setNaming(session.title))}>
            {session.title || t("sessionUntitled")}
          </button>
        )}
        <span className={`m-session-status m-session-${session.status}`}>{t(`session_${session.status}`)}</span>
      </div>
      {session.status === "processing" && (
        <div className="m-session-working" role="status">
          <span>{t("sessionWorking")}</span>
          {session.stoppable && (
            <button type="button" className="m-plain m-session-stop" onClick={() => void act("agents.sessions.stop", place)}>{t("sessionStop")}</button>
          )}
        </div>
      )}
    </div>
  );
}
