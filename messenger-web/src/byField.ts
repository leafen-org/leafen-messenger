// What hangs from a field with nothing lying under it — a clock's times, a
// day's month — stays by the field: it moves with it as what they are in
// scrolls, and off a phone's keys as they come up.
const seen = window.visualViewport;

/** How far down the screen shows: to its foot, or to the keys of a phone. */
export const seenFoot = () => (seen ? Math.min(window.innerHeight, seen.height * seen.scale) : window.innerHeight);

/** Calls lie as the field may have moved, but for what is hung scrolling itself; what it gives ends that. */
export function stayByField(own: Element | null, lie: () => void): () => void {
  const scrolled = (event: Event) => event.target !== own && lie();
  window.addEventListener("scroll", scrolled, true);
  seen?.addEventListener("resize", lie);
  return () => {
    window.removeEventListener("scroll", scrolled, true);
    seen?.removeEventListener("resize", lie);
  };
}
