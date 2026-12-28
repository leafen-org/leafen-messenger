// Whether a reply goes to its conversation too, as the thread's box is ticked:
// for one reply, with files or without, now or later — the tick goes with it,
// and is back with one that didn't go, its words back in the box.
import { useState } from "react";

import type { Said } from "./scheduled";
import type { SentFile, ShownFile } from "./sendFiles";

type Sent = Promise<string | null> | void;
type Send = (text: string, alsoChannel: boolean, blocks?: string) => Sent;
type SendFiles = (text: string, blocks: string | undefined, files: SentFile[], shown: ShownFile[], alsoChannel?: boolean) => Promise<string | null>;

type Schedule = (said: Said, at: Date) => Sent;

/** What goes as it is, or once its files are up: words in its place say why they never were. */
export type Soon<What extends object> = What | (() => Promise<What | string>);
async function asReady<What extends object>(what: Soon<What>, go: (what: What) => Sent): Promise<string | null> {
  if (typeof what !== "function") return (await go(what)) ?? null;
  const got = await what();
  return typeof got === "string" ? got : ((await go(got)) ?? null);
}
export type WithFiles = { files: SentFile[]; shown: ShownFile[] };

/** starts: ticked as it opens (a scheduled reply edited). */
export function useAlsoChannel(onSend: Send | undefined, onSendFiles: SendFiles | undefined, onSchedule: Schedule | undefined, starts = false) {
  const [on, set] = useState(starts);
  const gone = async (also: boolean, go: () => Sent): Promise<string | null> => {
    set(false);
    const why = (await go()) ?? null;
    if (why && also) set(true);
    return why;
  };
  return {
    on,
    set,
    send: onSend && ((text: string, also: boolean, blocks?: string) => gone(also, () => onSend(text, also, blocks))),
    sendFiles: onSendFiles && ((text: string, blocks: string | undefined, what: Soon<WithFiles>) =>
      gone(on, () => asReady(what, ({ files, shown }) => onSendFiles(text, blocks, files, shown, on)))),
    schedule: onSchedule && ((what: Soon<Said>, at: Date) => gone(on, () => asReady(what, (said) => onSchedule(said, at)))),
  };
}
