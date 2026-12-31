// Where the reader has been: the conversation open now and the one they were
// in before it, which an agent they open is told of (app_context_changed) —
// opened in the conversations' place, the one they came from; beside them, the
// one that is open, as it changes.
import { useSyncExternalStore } from "react";

let now = "";
let before = "";
const heard = new Set<() => void>();

/** The reader came to a conversation. */
export function cameTo(id: string) {
  if (!id || id === now) return;
  [before, now] = [now, id];
  heard.forEach((one) => one());
}

/** The conversation they were in before this one. */
export function cameFrom(): string {
  return before;
}

/** The conversation open now, "" until one is. */
export const useOpenNow = () => useSyncExternalStore((change) => (heard.add(change), () => void heard.delete(change)), () => now);
