// The screens' live line to the server (the Web API's rtm.connect): one
// websocket that carries Slack-shaped events, opened again after it drops,
// waiting a little longer each time (up to half a minute) — but not for one
// signed out or kept out, whom the server turns away: asked once more, its
// answer says why, which the screen then shows (KeptOutWall.tsx).
//
// A line may stop without closing: the network gone from under it, a laptop
// that slept, a proxy that let go of it without a word. So one that is quiet
// for a while is asked (a ping, which the server answers), and at once where
// something says that the network changed or a call got no answer; one that
// says nothing back is over. The browser's own word that it is offline only
// has the line asked: a server on this computer or its network goes on
// answering. And a line that is down is tried at once, whatever is left of the
// wait, as the network is back, the page comes before the reader, the server
// answers something else or the reader would send something.
import { LiveSocket } from "@leafen/shared-web/liveSocket";
import { callMethod, readMessengerAnswer, socketHere } from "./api";
import { STOPPED_AFTER } from "./liveStopped";
import { noAnswer } from "./outgoing";
import { giveUp, lastAnswered, noteHeard, onReach, type Line } from "./reach";

export type LiveEvent = { type: string; [field: string]: unknown };

// What rtm.connect answers someone it will not let on again.
const TURNED_AWAY = new Set(["not_authed", "invalid_auth", "account_inactive", "access_paused", "two_factor_setup_required", "http_401", "http_403"]);

export type Live = {
  close: () => void;
  send: (event: LiveEvent) => void;
};

// How long a line stays up before a closed one is tried again after a
// second, not after the longer wait it had come to.
const STEADY_AFTER = 30_000;
const FIRST_WAIT = 1_000;
const LONGEST_WAIT = 30_000;
// How long it may be quiet before it is asked, before the reader and not; how
// long its answer is waited for, and where something says it may be gone.
const QUIET = 15_000;
const QUIET_HIDDEN = 60_000;
const ANSWERS_WITHIN = 8_000;
const ANSWERS_SOON = 3_000;
// How long one being opened may take, the page's first longest: nothing is
// known then of how far the server is. After one that took too long, the next
// has half as long again: the network may be slow rather than gone. Once the
// server has given it an address it may take as long as the first: that
// WebSockets are stopped on the way is found out by one that is left waiting,
// which takes a while (LiveSocket).
const OPENS_WITHIN = 4_000;
const OPENS_WITHIN_MOST = 12_000;
const FIRST_OPENS_WITHIN = 20_000;
// A far server is waited for longer: so many of its round trips.
const ANSWER_TRIPS = 3;
const OPENING_TRIPS = 8;
// Those who are back at once (an office's network) don't all come in the same moment.
const SPREAD = 1_000;

/** Opens the live line; `onEvent` hears every event, `onState` how it stands,
 * with the hello it came up with. */
export function openLive(onEvent: (event: LiveEvent) => void, onState: (line: Line, hello?: LiveEvent) => void): Live {
  let socket: WebSocket | null = null;
  let closed = false;
  let line: Line | null = null;
  let everUp = false;
  let wait = FIRST_WAIT;
  let steady = 0;
  // The next try, while none is being made (0: one is); the one being made, since when, and how long it may take.
  let next = 0;
  let turn = 0;
  let began = 0;
  let late = 0;
  let opens = OPENS_WITHIN;
  // Whether the one being made has an address and isn't open yet; how many in a row never were (liveStopped.ts).
  let opening = false;
  let unopened = 0;
  // When the line was last heard, when it was asked (0: not since) and for how long that waits; the next look at it;
  // how long its last answer took.
  let heardAt = 0;
  let askedAt = 0;
  let within = 0;
  let look = 0;
  let trip = 0;
  // When the server was last found to say nothing, till the line is up again.
  let silentAt = 0;

  function stands(now: Line, hello?: LiveEvent) {
    if (now === "away") silentAt = Date.now();
    if (line === now && !hello) return;
    line = now;
    onState(now, hello);
  }

  // Lets go of the socket there is, whose closing is no news then.
  function drop() {
    const was = socket;
    socket = null;
    opening = false;
    for (const timer of [steady, late, look]) window.clearTimeout(timer);
    askedAt = 0;
    was?.close();
  }

  // The one being made may take this long from now on.
  function lateIn(ms: number) {
    window.clearTimeout(late);
    late = window.setTimeout(() => hung(), Math.max(ms, trip * OPENING_TRIPS));
  }

  async function connect() {
    drop();
    window.clearTimeout(next);
    next = 0;
    const mine = ++turn;
    began = Date.now();
    lateIn(everUp ? opens : FIRST_OPENS_WITHIN);
    const answer = await callMethod("rtm.connect", { presence_aware: "true" });
    if (closed || mine !== turn) return;
    if (!answer.ok && TURNED_AWAY.has(answer.error)) {
      close();
      stands("again");
      return;
    }
    if (!answer.ok || typeof answer.url !== "string") return ((unopened = 0), failed(!answer.ok && noAnswer(answer.error)));
    let made: WebSocket;
    try {
      const address = socketHere(answer.url);
      made = new LiveSocket(address);
    } catch {
      return failed(false);
    }
    socket = made;
    opening = true;
    lateIn(FIRST_OPENS_WITHIN);
    made.onopen = () => ((opening = false), (unopened = 0));
    made.onmessage = (message) => {
      if (socket !== made) return;
      heard();
      try {
        const event = readMessengerAnswer(String(message.data)) as LiveEvent;
        if (event.type === "hello") cameUp(event);
        onEvent(event);
      } catch {
        // Not an event; nothing to do.
      }
    };
    made.onclose = () => socket === made && failed(false);
  }

  function cameUp(hello: LiveEvent) {
    noteHeard(Number(hello.now) || undefined);
    window.clearTimeout(late);
    // The wait goes back to a second once the line stayed up: one
    // closed again at once waits longer each time, as before.
    window.clearTimeout(steady);
    steady = window.setTimeout(() => (wait = FIRST_WAIT), STEADY_AFTER);
    // What set out while the server said nothing went over what is gone.
    if (silentAt) giveUp(silentAt);
    silentAt = 0;
    opens = OPENS_WITHIN;
    everUp = true;
    stands("up", hello);
    watch();
  }

  // It closed, or didn't open; silent: the server gave no answer.
  function failed(silent: boolean) {
    if (opening) unopened += 1;
    drop();
    stands(silent ? "away" : unopened >= STOPPED_AFTER ? "stopped" : "again");
    // Between half of the wait and all of it: those cut off together don't come back together.
    tryIn(wait * (0.5 + Math.random() / 2));
    wait = Math.min(wait * 2, LONGEST_WAIT);
  }

  // Nothing came of opening it in the time it may take. Where the server said nothing at all, its next try is made soon:
  // it reaches no server to weigh on.
  function hung() {
    if (closed) return;
    const silent = lastAnswered() < began;
    turn += 1;
    opens = Math.min(opens * 1.5, OPENS_WITHIN_MOST);
    if (!silent) return failed(false);
    giveUp(began);
    drop();
    stands("away");
    tryIn(Math.random() * SPREAD);
  }

  function tryIn(ms: number) {
    if (closed) return;
    window.clearTimeout(next);
    next = window.setTimeout(() => void connect(), ms);
  }

  // Tried now, whatever is left of the wait: anew, where what one being made goes over may be gone.
  function soon(anew = false, after = 0) {
    if (closed) return;
    if (line === "up") return ask(ANSWERS_SOON);
    wait = FIRST_WAIT;
    const going = Date.now() - began;
    if (next === 0 && !anew && (!everUp || going < Math.max(ANSWERS_SOON, trip * OPENING_TRIPS))) return;
    tryIn(Math.max(after, next === 0 ? 0 : FIRST_WAIT - going));
  }

  function heard() {
    heardAt = Date.now();
    noteHeard();
    if (!askedAt) return;
    trip = heardAt - askedAt;
    askedAt = 0;
    watch();
  }

  function ask(wait: number) {
    const now = Date.now();
    const longest = Math.max(wait, trip * ANSWER_TRIPS);
    if (askedAt) within = Math.min(within, now - askedAt + longest);
    else {
      askedAt = now;
      within = longest;
      if (socket?.readyState === WebSocket.OPEN) socket.send(JSON.stringify({ type: "ping", id: now }));
    }
    watch();
  }

  const mayBeQuiet = () => (document.visibilityState === "visible" ? QUIET : QUIET_HIDDEN);
  // Looks at the line when there may be something to see: its answer late, or it quiet for long.
  function watch() {
    window.clearTimeout(look);
    const most = askedAt ? within : mayBeQuiet();
    const left = (askedAt || heardAt) + most - Date.now();
    look = window.setTimeout(looked, Math.min(Math.max(left, 0), most));
  }

  function looked() {
    if (line !== "up") return;
    const now = Date.now();
    if (askedAt && now - askedAt >= within) return gone();
    // Far past the time to look at it, the computer slept.
    if (!askedAt && now - heardAt >= mayBeQuiet()) return ask(now - heardAt > mayBeQuiet() * 2 ? ANSWERS_SOON : ANSWERS_WITHIN);
    watch();
  }

  // It was asked and said nothing.
  function gone() {
    const asked = askedAt;
    const silent = lastAnswered() < asked;
    if (silent) giveUp(asked);
    drop();
    stands(silent ? "away" : "again");
    wait = FIRST_WAIT;
    tryIn(Math.random() * SPREAD);
  }

  const stopHearing = onReach((what) => {
    if (closed) return;
    if (what === "wanted") soon();
    else if (what === "unanswered" && line === "up") ask(ANSWERS_SOON);
    else if (what === "answered" && line === "away") {
      stands("again");
      // One being made goes on.
      if (next !== 0) soon();
    }
  });
  const online = () => soon(true, Math.random() * SPREAD);
  const offline = () => line === "up" && ask(ANSWERS_SOON);
  const shown = () => document.visibilityState === "visible" && soon();
  window.addEventListener("online", online);
  window.addEventListener("offline", offline);
  window.addEventListener("focus", shown);
  document.addEventListener("visibilitychange", shown);

  function close() {
    closed = true;
    turn += 1;
    window.clearTimeout(next);
    drop();
    stopHearing();
    window.removeEventListener("online", online);
    window.removeEventListener("offline", offline);
    window.removeEventListener("focus", shown);
    document.removeEventListener("visibilitychange", shown);
  }

  void connect();
  return {
    close,
    send(event) {
      if (socket?.readyState === WebSocket.OPEN) socket.send(JSON.stringify(event));
    },
  };
}
