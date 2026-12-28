// Come to a message — by its link, a pin, a search's result, a to-do —: its
// thread opens where the way there named one, and where it is there no more
// that is said, rather than the reader left among others without a word.
import type { Thread } from "./raw";
import { inThread } from "./useThreadOpen";

export const landing = (o: {
  /** The thread to open once its conversation is at the message, "" for none. */
  thread: { current: string };
  /** The thread a message the conversation's list doesn't hold is a reply in, as the server says; "" of none, null when another is open by then. */
  threadOf: (ts: string) => Promise<string | null>;
  /** Opens a thread, at a reply of it; what was read of it, null when there is none, undefined when it couldn't be read or another is open by then. */
  open: (ts: string, reply: string) => Promise<Thread | null | undefined>;
  opened: () => void;
  /** Stands where it was, among the messages about it. */
  near: () => void;
  gone: () => void;
}) =>
  /** found: whether the conversation's messages hold it, null when they weren't read or another is open by then. asked:
   * whether the reader went to it, not the tab as it opened again. */
  async (ts: string, found: boolean | null, asked = true) => {
    if (found === false) o.near();
    const named = o.thread.current;
    o.thread.current = "";
    // A link may lead to a reply without naming its thread.
    const thread = named || (asked && found === false ? await o.threadOf(ts) : "");
    if (thread === null) return;
    const read = thread ? await o.open(thread, ts) : null, held = read === undefined || Boolean(read && inThread(read, ts));
    if (thread) o.opened();
    // A reply is in its thread alone.
    if (asked && found === false && !held) o.gone();
  };
