// ⌘. closes the pane beside what is open, and pressed again, with none there,
// opens the one it was: a thread, a profile, a group, a workflow, a file's
// details, what a search found here, the keyboard shortcuts. However it was
// closed, and where it stood alone: gone on from, a place's own is waiting there.
import { useEffect, useRef } from "react";

/** at: what is open now, undefined where a pane is no pane of it (beside a list over the whole width); again: opens the
 * pane that stands beside it now, none with none there. Gives what opens the last one again: whether there was one. */
export function usePaneAgain(at: string | undefined, again: (() => void) | undefined): () => boolean {
  const last = useRef<{ at: string; again: () => void } | null>(null);
  useEffect(() => {
    if (at && again) last.current = { at, again };
  });
  return () => {
    if (!at || again || last.current?.at !== at) return false;
    last.current.again();
    return true;
  };
}
