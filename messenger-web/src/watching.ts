// The canvases and lists open on this screen, told to the server so their
// changes come on the live line (file_sub): together, as whatever shows one
// opens and closes it, and again as the line comes back. The server follows
// the first twenty of them (realtime/watch.go): what is open comes before what
// only a card shows, and of the cards the last to show.
import { listen, sendLive } from "./liveBus";

const open = new Map<string, number>();
const cards = new Map<string, number>();
const tell = () => sendLive({ type: "file_sub", ids: [...new Set([...open.keys(), ...[...cards.keys()].reverse()])] });

/** Follows a file until the answer is called; card: one a card shows, not open. */
export function watch(file: string, card = false): () => void {
  const held = card ? cards : open;
  held.set(file, (held.get(file) ?? 0) + 1);
  tell();
  return () => {
    const left = (held.get(file) ?? 1) - 1;
    if (left > 0) held.set(file, left);
    else held.delete(file);
    tell();
  };
}

listen((event) => {
  if (event.type === "hello" && open.size + cards.size > 0) tell();
});
