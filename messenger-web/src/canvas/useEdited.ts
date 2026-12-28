// When a canvas was last edited and by whom, kept as it is edited: here, and
// on others' screens, whose edits come with whose screen each was. What the
// server says of it (canvases.info) is read again only for an edit nobody's
// screen here made (an app's) or that took words away alone, and for what
// came while the line was down.
import { useEffect, useMemo, useState } from "react";
import type { Transaction } from "yjs";

import type { CanvasInfo } from "./CanvasPane";
import type { CanvasLive } from "./useCanvasLive";

type Edited = { of: CanvasInfo; updated: number; updated_by?: string };

// The least between two sayings of it as someone writes on, and how long the
// server is given to have kept an edit before it is asked whose it was.
const SAID_AGAIN = 5_000;

export function useEdited(live: CanvasLive | null, info: CanvasInfo | null, me: string, ask: () => void): CanvasInfo | null {
  const [edited, setEdited] = useState<Edited | null>(null);
  const doc = live?.doc, provider = live?.provider;
  useEffect(() => {
    if (!doc || !provider || !info) return;
    let resting = 0, asking = 0;
    let last: Edited | null = null, said: Edited | null = null;
    const say = () => {
      if (last === said) return void (resting = 0);
      setEdited((said = last));
      resting = window.setTimeout(say, SAID_AGAIN);
    };
    const askSoon = () => {
      asking ||= window.setTimeout(() => ((asking = 0), ask()), SAID_AGAIN);
    };
    const onUpdate = (_update: Uint8Array, origin: unknown, _doc: unknown, made: Transaction) => {
      if (origin === provider && !provider.synced) return askSoon();
      const by = origin === provider ? whose(made) : me;
      if (!by) askSoon();
      const other = last?.updated_by !== by;
      last = { of: info, updated: Math.floor(Date.now() / 1000), updated_by: by };
      if (other) window.clearTimeout(resting);
      if (other || !resting) say();
    };
    const whose = (made: Transaction) => {
      for (const [client, clock] of made.afterState)
        if (clock > (made.beforeState.get(client) ?? 0)) return (provider.awareness.getStates().get(client)?.user as { id?: string } | undefined)?.id;
      return undefined;
    };
    doc.on("update", onUpdate);
    return () => {
      doc.off("update", onUpdate);
      window.clearTimeout(resting);
      window.clearTimeout(asking);
    };
    // Asking is the pane's own, the same in every drawing.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [doc, provider, info, me]);
  return useMemo(() => (info && edited?.of === info ? { ...info, updated: edited.updated, updated_by: edited.updated_by } : info), [info, edited]);
}
