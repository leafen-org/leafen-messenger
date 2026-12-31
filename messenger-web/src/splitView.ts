// The split view: a second pane in the thread's place, beside what is open,
// holding one thing at a time — a conversation (its own thread opened in it, a
// way back at the thread's head), a thread alone, a canvas or a list. A sidebar
// row's menu or ⌘⌥ and a press on it, a conversation's or a thread's ⋮, a
// canvas's or a list's ⋮ open it; its ✕ closes it. What it holds is kept on
// this device, there again as the messenger opens. The simplified layout
// (oneAtATime.ts) has none: no line offers it, no press opens it, and what it
// held waits for the layout to end.
import { useMemo, useState } from "react";

import { callMethod } from "./api";
import { focusBox } from "./focusPlaces";
import type { Conversation } from "./Frame";
import { keep, keptJSON, useKept } from "./kept";
import { broadcast, useLive } from "./liveBus";
import { simpleNow, useSimple } from "./oneAtATime";
import { useKeysBack } from "./paneKeys";
import type { GivenView } from "./useGivenFiles";

export type SplitView =
  | { kind: "given"; view: GivenView }
  // A conversation; thread, one of its threads opened in the pane, ← back to
  // it; at, a message it opened at (a to-do's); tab, the tab of it asked for;
  // app, the agent it is with, opened from the top bar.
  | { kind: "conversation"; id: string; thread?: string; at?: string; tab?: "workflows"; app?: string }
  | { kind: "thread"; id: string; ts: string };

// A conversation by its row, and the agent it is with.
type Asked = SplitView | { kind: "place"; place: Conversation; app?: string };

const KEPT = "split-view";
const MAC = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform);

/** Opens something in the split view, from wherever it is asked for: a
 * conversation known by its row (a person's direct message opened for them
 * when there is none yet), or what the pane holds. back: a thread opened from
 * what stood in its place, what its ← goes back to. */
export const openInSplit = (what: Asked, back?: () => void) =>
  void (!simpleNow() && broadcast({ type: "split_open", what, back }));

/** Takes a conversation out of the split view, opened in its own place from there instead. */
export const leaveSplit = (id: string) => broadcast({ type: "split_leave", id });

/** Whether a press asks for the split view: ⌘⌥ (Ctrl Alt elsewhere). */
export const splitAsked = (event: { metaKey: boolean; ctrlKey: boolean; altKey: boolean }) =>
  event.altKey && (MAC ? event.metaKey : event.ctrlKey) && !simpleNow();

/** Whether a menu offers the split view here: never in the simplified layout. */
export const useSplitOffered = () => !useSimple();

/** The agent open in the split view from the top bar, and its conversation. */
export function useSplitAgent(): { app: string; id: string } | null {
  const kept = useKept(KEPT);
  return useMemo(() => {
    const held = kept ? keptJSON<SplitView | null>(KEPT, null) : null;
    return held?.kind === "conversation" && held.app ? { app: held.app, id: held.id } : null;
  }, [kept]);
}

/** What a menu's line says of the press that does the same. */
export const splitKeys = MAC ? "⌘ Opt" : "Ctrl Alt";

// A person's direct message, opened for them when the reader has none with them yet.
async function idOf(place: Conversation): Promise<string | undefined> {
  if (place.kind !== "dm") return place.id;
  if (place.person.conversation) return place.person.conversation;
  if (!place.id.startsWith("U")) return place.id;
  const answer = await callMethod("conversations.open", { users: place.person.id });
  return answer.ok ? answer.channel?.id : undefined;
}

/** What the split view holds (null for none, or for a conversation not known
 * here, or not yet), and what changes it; opened, what stood in its place
 * gives way (onOpen). */
export function useSplitView(onOpen: () => void, known: (id: string) => boolean) {
  const kept = useKept(KEPT);
  const held = useMemo(() => (kept ? keptJSON<SplitView | null>(KEPT, null) : null), [kept]);
  const simple = useSimple();
  const view = held && !simple && (held.kind === "given" || known(held.id)) ? held : null;
  const [back, setBack] = useState<(() => void) | undefined>();
  const put = (next: SplitView | null, from?: () => void) => (setBack(() => from), keep(KEPT, next ? JSON.stringify(next) : null));
  useLive((event) => {
    if (event.type === "split_leave" && held?.kind === "conversation" && held.id === event.id) put(null);
    // A thread opened from details gives way as others open.
    if (back && (event.type === "open_link" || (event.type === "open_file" && event.details))) put(null);
    // Its conversation goes by another ID now (renumbered.ts).
    if (event.type === "channel_id_changed" && held && held.kind !== "given" && held.id === event.old_channel_id) put({ ...held, id: String(event.new_channel_id) }, back);
    if (event.type !== "split_open") return;
    onOpen();
    const what = event.what as Asked;
    // A person's conversation shows once it is known (opened for them); the focus goes into its box.
    if (what.kind !== "place") put(what, event.back as (() => void) | undefined);
    else void idOf(what.place).then((id) => id && put({ kind: "conversation", id, app: what.app }));
    if (what.kind !== "given") focusBox("split");
  });
  // Closed, the keys are back at what it was opened from: a thread's at its message, where its conversation is the one open.
  const alone = view?.kind === "thread" ? view.ts : undefined;
  useKeysBack(view ? alone ?? "split" : undefined, "split", alone ? { ts: alone, within: ".m-view" } : undefined);
  return {
    view,
    back: view?.kind === "thread" ? back : undefined,
    close: () => put(null),
    /** A thread of the conversation in the pane opened there, or back from it to the conversation (""). */
    thread: (ts: string) => void (held?.kind === "conversation" && put({ ...held, thread: ts || undefined })),
  };
}
