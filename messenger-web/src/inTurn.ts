// One thing pressed on and off, asked of the server one press after another:
// asked at once, the presses may reach it the other way round, and what was
// pressed last wouldn't be what stays. And the live line tells each press back
// a while after it is shown: one pressed again since is left at that, for the
// word of the earlier would show it as it was — and the next press, going by
// what is shown, would ask for the wrong thing.
const asked = new Map<string, Promise<unknown>>();
// Presses the live line hasn't told back, by what was pressed, the first first.
const untold = new Map<string, { on: boolean }[]>();
// How long a press's word is waited for once it is answered: a line that was down never tells it.
const TOLD_WITHIN = 10_000;

/** Asks once what was asked before of the same thing (its key) is answered, however it went. */
export function inTurn<T>(key: string, ask: () => Promise<T>): Promise<T> {
  const mine = (asked.get(key) ?? Promise.resolve()).then(ask, ask);
  const done = () => void (asked.get(key) === mine && asked.delete(key));
  asked.set(key, mine);
  mine.then(done, done);
  return mine;
}

/** A thing pressed on or off, in its turn: the answer, and whether it is what was pressed last. */
export async function press<Answer extends { ok: boolean }>(key: string, on: boolean, ask: () => Promise<Answer>): Promise<{ answer: Answer; last: boolean }> {
  const mine = { on }, waiting = untold.get(key) ?? [];
  waiting.push(mine);
  untold.set(key, waiting);
  const forget = () => {
    if (waiting.includes(mine)) waiting.splice(waiting.indexOf(mine), 1);
    if (!waiting.length && untold.get(key) === waiting) untold.delete(key);
  };
  const turn = inTurn(key, ask), answer = await turn;
  // One that changed nothing isn't told.
  if (answer.ok) window.setTimeout(forget, TOLD_WITHIN);
  else forget();
  return { answer, last: !asked.has(key) || asked.get(key) === turn };
}

/** Whether the live line's word that the reader pressed it on or off is of a press they have pressed over since. */
export function pressedSince(key: string, on: boolean): boolean {
  const waiting = untold.get(key);
  // Not a press of this screen's: another of theirs.
  if (waiting?.[0]?.on !== on) return false;
  waiting.shift();
  if (waiting.length) return true;
  untold.delete(key);
  return false;
}

/** What is pressed on and off, by its name: a message's reaction, keeping it and pinning it, an emoji on a canvas's section. */
export const pressKeys = {
  reaction: (channel: string, ts: string, name: string) => `reaction ${channel} ${ts} ${name}`,
  saved: (channel: string, ts: string) => `saved ${channel} ${ts}`,
  pinned: (channel: string, ts: string) => `pinned ${channel} ${ts}`,
  onCanvas: (file: string, anchor: string, name: string) => `reaction ${file} ${anchor} ${name}`,
};
