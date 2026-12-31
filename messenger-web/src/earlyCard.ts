// A card in the window's corner — whose sign-in this is, a new version
// (shared-web signedInByLink.ts, newBuildCard.ts) — stands clear over the boxes messages are written in there — their send
// button is in that corner —, following the tallest of them as they grow, and
// over whatever else stands under a conversation's messages with buttons of its
// own: a card to join by, a line over the box; and over the card at the foot of
// the messages of a channel just come into. Where there is none it is at the
// corner itself; over the pills of workflows going on too, which stand above
// these in the same corner. A box is counted while it stands within its own
// height of the foot of the panel it is in — the window's, or higher with a band
// along it (a call going on, notifications to allow), which they stand over by
// themselves too. A pane open beside the conversation — a thread, a profile, a
// channel's details — keeps its own corner: the card stands at the end of the
// conversation's column, and over the pane where that column is too narrow for
// it. What scrolls there leaves the card's room under its last line (early.css).
import { sidesOf } from "@leafen/shared-web/readingSides";

const boxes = new Map<HTMLElement, number>();
// Conversations' messages: all that is under them in their panel is stood over.
const lists = new Set<HTMLElement>();
// Cards with buttons across the foot of those messages, stood over while they are at it.
const ends = new Set<HTMLElement>();
// The bands along the window's foot, under every panel, with buttons at their
// end: the corner's cards stand over them on any screen, a box there or none.
const bands = new Set<HTMLElement>();
// The pills of workflows going on: over the boxes and bands, the card over them.
const pills = new Set<HTMLElement>();

/** What a box stands in: its widest ancestor no wider than it and its edges. */
function columnOf(box: HTMLElement): HTMLElement {
  let column = box;
  while (column.parentElement && column.parentElement.offsetWidth <= box.offsetWidth + 64) column = column.parentElement;
  return column;
}

const panelOf = (box: HTMLElement) => box.closest<HTMLElement>(".m-panel");
const footOf = (box: HTMLElement) => panelOf(box)?.getBoundingClientRect().bottom ?? window.innerHeight;

const inPane = (one: HTMLElement) => one.closest(".m-thread") !== null;

function place(): void {
  let along = 0;
  for (const band of bands) {
    const { top, height } = band.getBoundingClientRect();
    if (height > 0) along = Math.max(along, window.innerHeight - top);
  }
  const paneStarts = [...document.querySelectorAll(".m-thread")].filter((pane) => pane.clientWidth > 0).map((pane) => sidesOf(pane.getBoundingClientRect()).start);
  const counted: { up: number; pane: boolean; wide: boolean; after: number }[] = [];
  for (const [box, within] of boxes) {
    // A huddle's window stands over the card itself, and over the page's boxes by this; the threads' own boxes scroll
    // with them, clear of it.
    if (box.closest(".m-huddle-window, .m-threads-list")) continue;
    const { top, bottom, height } = box.getBoundingClientRect();
    const under = footOf(box) - bottom;
    // One along the panel's foot, not an edit or a card higher up.
    if (height > 0 && under >= 0 && under < within) {
      // A column too narrow for the card leaves it at the window's corner, as
      // does the frame's own edge beside a column with no pane after it.
      const column = sidesOf(columnOf(box).getBoundingClientRect());
      const pane = inPane(box);
      // One a pane is opened over, in a narrow window, ends where that starts.
      const end = pane ? column.end : Math.min(column.end, ...paneStarts);
      const wide = end - column.start >= 352;
      const gap = window.innerWidth - end;
      counted.push({ up: window.innerHeight - top, pane, wide, after: wide && gap >= 64 ? gap : 0 });
    }
  }
  const under: { up: number; pane: boolean }[] = [];
  for (const list of lists) {
    if (list.closest(".m-huddle-window")) continue;
    const { bottom, height } = list.getBoundingClientRect();
    // Not over what takes most of a low window: they would leave it by its top.
    if (height > 0 && footOf(list) - bottom < window.innerHeight / 2) under.push({ up: window.innerHeight - bottom, pane: inPane(list) });
  }
  for (const end of ends) {
    const { top, bottom, height } = end.getBoundingClientRect();
    const left = (end.closest(".m-list")?.getBoundingClientRect().bottom ?? window.innerHeight) - bottom;
    // Not one scrolled away from there, nor one the list keeps clear with room of its own under it.
    if (height > 0 && left > -1 && left < 48) under.push({ up: window.innerHeight - top, pane: inPane(end) });
  }
  const own = counted.filter((one) => !one.pane), pane = counted.filter((one) => one.pane);
  const stands = own.some((one) => one.wide) ? own : pane.length > 0 ? pane : own;
  const onPane = stands.length > 0 && stands === pane;
  const beside = stands.length > 0 ? Math.min(...stands.map((one) => one.after)) : 0;
  const highest = (ones: { up: number }[]) => Math.max(along, ...ones.map((one) => one.up));
  // The pills are at the window's corner whatever is open, over all that is there; the card is over them where it is there too.
  let over = highest([...stands, ...under.filter((one) => one.pane === onPane)]);
  document.documentElement.toggleAttribute("data-card-on-pane", onPane);
  document.documentElement.style.setProperty("--over-bands", `${Math.round(along)}px`);
  const boxed = highest([...counted, ...under]);
  document.documentElement.style.setProperty("--over-boxes", `${Math.round(boxed)}px`);
  let piled = 0;
  for (const pill of pills) {
    const { top, height } = pill.getBoundingClientRect();
    if (height > 0) piled = Math.max(piled, window.innerHeight - top);
  }
  document.documentElement.style.setProperty("--over-pills", `${Math.round(piled)}px`);
  if (beside === 0) over = Math.max(over, piled);
  document.documentElement.style.setProperty("--over-composer", `${Math.round(over)}px`);
  document.documentElement.style.setProperty("--beside-composer", `${Math.round(beside)}px`);
}

const sized = new ResizeObserver(place);
// One that moves down to the bottom as what is over it comes, its size the same: told of on its way too, as a band
// along the foot leaves it short of the window's own.
const moved = new IntersectionObserver(place, { rootMargin: "-70% 0px 0px 0px", threshold: [0, 0.25, 0.5, 0.75, 1] });
// One scrolled to the messages' foot, whole, and away from it.
const scrolled = new IntersectionObserver(place, { threshold: [0, 1] });
window.addEventListener("resize", place);

function keepClear(box: HTMLElement | null, within: number) {
  if (!box) return;
  boxes.set(box, within);
  place();
  sized.observe(box);
  moved.observe(box);
  // A band come or gone under it moves the box, its size the same.
  const panel = panelOf(box);
  if (panel) sized.observe(panel);
  return () => {
    boxes.delete(box);
    sized.unobserve(box);
    if (panel && ![...boxes.keys()].some((other) => panelOf(other) === panel)) sized.unobserve(panel);
    moved.unobserve(box);
    place();
  };
}

/** A box messages are written in, a canvas's bar that puts things in, or a list's round button, as its element's ref. */
export const clearOfCard = (box: HTMLElement | null) => keepClear(box, 80);

const oneOf = (kind: Set<HTMLElement>, seen?: IntersectionObserver) => (one: HTMLElement | null) => {
  if (!one) return;
  kind.add(one);
  place();
  sized.observe(one);
  seen?.observe(one);
  return () => {
    kind.delete(one);
    sized.unobserve(one);
    seen?.unobserve(one);
    place();
  };
};

/** The pills of workflows going on, as their element's ref. */
export const pillsClearOfCard = oneOf(pills);

/** A band along the window's foot, as its element's ref. */
export const bandClearOfCard = oneOf(bands);

/** A conversation's messages, what stands under them kept clear, as their element's ref. */
export const underClearOfCard = oneOf(lists);

/** A card with buttons at the foot of a conversation's messages, as its element's ref. */
export const endClearOfCard = oneOf(ends, scrolled);
