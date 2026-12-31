// A message shown somewhere besides its conversation — in the activity, as a
// direct message's newest words, among those pinned, kept or found — says there
// what it says now: as the live line tells that it was edited or taken back,
// the list showing it is read again, and one that doesn't show it isn't. As the
// line comes back after something was said unheard, any of them may be told of.
import { useLive } from "./liveBus";
import { SAID, unheard } from "./unheard";

/** shows: whether the list shows a message, by its conversation and time; again: reads the list anew, for a message
 * of a conversation (gone: its time, where it was deleted), or for "" as the line comes back. */
export function useRetold(shows: (channel: string, ts: string) => boolean, again: (channel: string, gone: string) => void) {
  useLive((event) => {
    if (event.type === "hello") return void (unheard(event, SAID) && again("", ""));
    if (event.type !== "message" || typeof event.channel !== "string") return;
    const gone = event.subtype === "message_deleted";
    const ts = gone ? event.deleted_ts
      : event.subtype === "message_changed" ? (event.message as { ts?: string } | undefined)?.ts
      : undefined;
    if (ts && shows(event.channel, String(ts))) again(event.channel, gone ? String(ts) : "");
  });
}
