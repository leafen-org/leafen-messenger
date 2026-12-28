// The live line while the workspace is open: every event handed on, what was
// missed before it first came up (its hello says) and while it was down read
// again, and how it stands once it has been up, or is stopped on the way
// (reach.ts). The reader is present while it stands.
import { useEffect, useRef } from "react";

import { openLive, type LiveEvent } from "./live";
import { setSender } from "./liveBus";
import { setLine, useLine } from "./reach";
import { sentSinceOpened } from "./unheard";
import type { Word } from "./words";
import { startPresence } from "./usePresence";

export function useLiveLine(o: { ready: boolean; onEvent: (event: LiveEvent) => void; onFirst: (hello: LiveEvent) => void; onBack: () => void }): Word | undefined {
  const wasUp = useRef(false);
  const latest = useRef(o);
  latest.current = o;
  useEffect(() => {
    if (!o.ready) return;
    const live = openLive(
      (event) => latest.current.onEvent(event),
      (line, hello) => {
        setLine(wasUp.current || line === "stopped" ? line : "up");
        if (!hello) return;
        // What reads again as the line comes up asks which (unheard.ts).
        hello.unheard = wasUp.current ? null : sentSinceOpened(hello);
        if (wasUp.current) latest.current.onBack();
        else latest.current.onFirst(hello);
        wasUp.current = true;
      },
    );
    setSender(live.send);
    const still = startPresence();
    return () => {
      still();
      setSender(null);
      live.close();
      setLine("up");
    };
  }, [o.ready]);
  const line = useLine();
  return line === "up" ? undefined : line === "stopped" ? "liveStopped" : "connecting";
}
