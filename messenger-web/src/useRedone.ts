// What a screen reads and changes both — a conversation's messages, a thread, a
// list —: what is done to it while an answer is on its way, by the reader or by
// the live line, is done to that answer too (meanwhile.ts). A reading puts what
// it read with set; everything else changes it with change.
import { useCallback, useState, type Dispatch, type SetStateAction } from "react";

import { redone } from "./meanwhile";

export type Redone<T> = {
  now: T;
  set: Dispatch<SetStateAction<T>>;
  change: (how: (now: T) => T, here?: (now: T) => T) => void;
  begin: ReturnType<typeof redone<T>>["begin"];
};

/** none: what is there before anything is read. A change may be drawn here in a way of its own (here). */
export function useRedone<T>(none: T): Redone<T> {
  const [now, set] = useState<T>(none);
  const [{ did, begin }] = useState(() => redone<T>());
  const change = useCallback<Redone<T>["change"]>((how, here = how) => {
    did(how);
    set(here);
  }, []);
  return { now, set, change, begin };
}
