// How far the reader read, told to the server: each conversation and each
// thread, one marked unread, and all of them at once. What it didn't hear of —
// read while it wasn't reached — is kept on this device, the last word of each,
// and told as it is back, before what waits is counted anew (workspace.ts): what
// was read meanwhile doesn't come back unread, here or on another device. The
// next page tells what one left closed had kept. A late word takes nobody back:
// one read is said only to go on (forward), one marked unread says the newest
// message its screen had, which the reader may have read past since on another
// device, and all read says until when the screen heard of everything.
import { act, sayWhy } from "./act";
import { callMethod } from "./api";
import { keep, keptJSON } from "./kept";
import { comesLater } from "./outgoing";
import { heardThrough, lineNow } from "./reach";

type One = { channel: string; thread?: string; ts: string; unread?: true; newest?: string };
type Mark = (One | { through: string | null }) & { at: number };
type Marks = Record<string, Mark>;

/** What became of a mark: the server has it, or it is kept here till it does (left); or it was refused. */
export type Told = { ok: true; left?: true; waits?: boolean } | { ok: false; error: string };

const NAME = "left-marks", ALL = "all";
const keyOf = (mark: Mark) => ("channel" in mark ? `${mark.channel}|${mark.thread ?? ""}` : ALL);
const FIRST_WAIT_MS = 2_000;
const LONGEST_WAIT_MS = 30_000;
// The longest what waits is not counted for them.
const TOLD_WITHIN_MS = 3_000;

// The last of each asked of the server, and not answered yet.
const asking = new Map<string, Mark>();
// What takes back that all was read, by when it was pressed; and those taken back before the server had them.
const undoes = new Map<number, string>();
const undone = new Set<number>();

const marks = () => keptJSON<Marks>(NAME, {});
function change(how: (left: Marks) => void) {
  const left = marks(), was = JSON.stringify(left);
  how(left);
  const now = JSON.stringify(left);
  if (now !== was) keep(NAME, now === "{}" ? null : now);
}
// The later word of one stands.
const put = (left: Marks, mark: Mark) => {
  const key = keyOf(mark);
  if (!left[key] || left[key].at <= mark.at) left[key] = mark;
};

function ask(mark: Mark) {
  if (!("channel" in mark)) return callMethod("conversations.markAll", mark.through ? { through: mark.through } : {});
  const { channel, thread, ts, unread, newest } = mark, seen = { ...(newest && { newest }) };
  if (thread) return callMethod("subscriptions.thread.mark", { channel, thread_ts: thread, ts, ...(unread && { unread: "true", ...seen }) });
  return callMethod("conversations.mark", { channel, ts, ...(unread ? seen : { forward: "true" }) });
}

async function tell(mark: Mark): Promise<Told> {
  const key = keyOf(mark);
  asking.set(key, mark);
  const answer = lineNow() === "away" ? { ok: false as const, error: "network" } : await ask(mark);
  // One said since goes over it.
  if (asking.get(key) !== mark) return answer.ok ? { ok: true } : { ok: true, left: true };
  asking.delete(key);
  // That all was read can't wait where it isn't known until when.
  if (!answer.ok && comesLater(answer.error) && !("through" in mark && !mark.through)) {
    change((left) => put(left, mark));
    later();
    return { ok: true, left: true };
  }
  change((left) => {
    if (left[key] && left[key].at <= mark.at) delete left[key];
  });
  if (!answer.ok) return answer;
  if (key === ALL) {
    const undo = "undo" in answer && typeof answer.undo === "string" ? answer.undo : "";
    if (undone.delete(mark.at)) void act("conversations.markAll", { undo });
    else undoes.set(mark.at, undo);
  }
  return { ok: true, waits: "waits" in answer && answer.waits === true };
}

/** A conversation read up to a message, or a thread to a reply. */
export const tellRead = (channel: string, ts: string, thread?: string): Promise<Told> => tell({ channel, thread, ts, at: Date.now() });

/** One left unread: a conversation read up to a time, a thread from a reply on; newest: the newest message the screen has of it. */
export const tellUnread = (channel: string, ts: string, newest: string | undefined, thread?: string): Promise<Told> =>
  tell({ channel, thread, ts, unread: true, newest, at: Date.now() });

/** All of them read; what takes it back. */
export function tellAllRead(): () => void {
  const at = Date.now();
  let before: Marks = {};
  // What was kept of each is read with all, and stands again with it taken back.
  change((left) => {
    before = { ...left };
    for (const key of Object.keys(left)) delete left[key];
  });
  asking.clear();
  const went = tell({ through: heardThrough(), at });
  void went.then((told) => !told.ok && sayWhy(told.error));
  return () => {
    const undo = undoes.get(at);
    if (undo !== undefined) return void (undoes.delete(at), act("conversations.markAll", { undo }));
    if (asking.get(ALL)?.at === at) return void undone.add(at);
    change((left) => {
      if (left[ALL]?.at === at) delete left[ALL];
      for (const mark of Object.values(before)) put(left, mark);
    });
    later();
  };
}

let telling: Promise<void> | null = null;
async function round() {
  // One asked as the line went may never be answered: asked again.
  change((left) => asking.forEach((mark) => put(left, mark)));
  const left = Object.values(marks());
  // What was said of one after all were read goes over that.
  for (const mark of left) if (!("channel" in mark)) await tell(mark);
  await Promise.all(left.map((mark) => "channel" in mark && tell(mark)));
}
const run = () => (telling ??= round().finally(() => (telling = null)));

let timer = 0;
let wait = FIRST_WAIT_MS;
function later() {
  window.clearTimeout(timer);
  // With the line down it goes as that is back.
  timer = window.setTimeout(() => void (lineNow() === "away" ? later() : run()), wait);
  wait = Math.min(wait * 2, LONGEST_WAIT_MS);
}

/** Tells what is kept here, before how far each was read is asked: once it is told, or has taken too long. */
export async function marksTold(): Promise<void> {
  if (asking.size === 0 && Object.keys(marks()).length === 0) return;
  wait = FIRST_WAIT_MS;
  await Promise.race([run(), new Promise((done) => window.setTimeout(done, TOLD_WITHIN_MS))]);
}

// A page closed before the server answered leaves them to the next.
const leave = () => asking.size > 0 && change((left) => asking.forEach((mark) => put(left, mark)));
window.addEventListener("pagehide", leave);
document.addEventListener("visibilitychange", () => document.visibilityState === "hidden" && leave());
