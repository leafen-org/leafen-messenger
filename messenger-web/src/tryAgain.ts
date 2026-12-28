// When a line cut from the server is asked for again: after a wait, or as soon as the browser says the network is back.
// Each screen waits a little more or less than the next, so that all those cut at once — an office's network, the server
// started again — don't come back to it in the same moment.

// The longest one waits once the network is back.
const BACK_WITHIN = 2_000;

/** Runs something after about so long, or sooner with the network back; what it answers lets go of it. */
export function tryAgain(run: () => void, after: number): () => void {
  let timer = window.setTimeout(go, after * (0.75 + Math.random() / 2));
  const back = () => {
    window.clearTimeout(timer);
    timer = window.setTimeout(go, Math.random() * Math.min(after, BACK_WITHIN));
  };
  const stop = () => {
    window.clearTimeout(timer);
    window.removeEventListener("online", back);
  };
  function go() {
    stop();
    run();
  }
  window.addEventListener("online", back);
  return stop;
}
