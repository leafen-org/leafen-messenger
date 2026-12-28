// The scroll bars, the same in every browser: a round gray thumb over the end of what scrolls, taking no room from it, so
// nothing in it moves as there comes to be more than it shows. It is seen in what the pointer is over alone — and for a
// moment in what the keys scroll — and is held and drawn along as any bar's. The browser's own are put away wherever there
// is a mouse (scrollBars.css); under a finger they stay, which take no room there.
//
// The thumbs only are drawn: the pointer on one is still over what lies under it, whose hover and wheel go on, and a press
// where a thumb stands is taken before anything else hears of it.
import "./scrollBars.css";

const WIDE = 8;
const EDGE = 2;
const LEAST = 32;
// How long what the keys scrolled goes on showing how far it is.
const KEYED_MS = 900;

type Way = "y" | "x";
type Bar = { way: Way; thumb: HTMLElement; box: Element | null; from: number; to: number; seen: [number, number] };

// at: where the pointer has it; it goes on from there by how far the pointer goes, and one that went past the end is
// waited for. over: how much there was to scroll as it was last moved.
let held: { bar: Bar; at: number; over: number } | null = null;
let freed: Element | null = null;
/** Whose bar is held, or was let go just now: what scrolls then is moved by its reader. */
export const barHeldIn = (box: Element) => held?.bar.box === box || freed === box;

const most = (box: Element, way: Way) => (way === "y" ? box.scrollHeight - box.clientHeight : box.scrollWidth - box.clientWidth);
const scrolls = (box: Element, way: Way, style: CSSStyleDeclaration) =>
  /auto|scroll/.test(way === "y" ? style.overflowY : style.overflowX) && most(box, way) > 1 && style.getPropertyValue("--scroll-bar") !== "none";

/** What of the page scrolls each way under this: the nearest, up to what stands over the page by itself. */
function around(from: Element | null): Record<Way, Element | null> {
  const found: Record<Way, Element | null> = { y: null, x: null };
  for (let at = from; at && at !== document.documentElement; at = at.parentElement) {
    const style = getComputedStyle(at);
    // A field of one line scrolls as it is written in, and shows no bar.
    if (at.tagName !== "INPUT") for (const way of ["y", "x"] as const) if (!found[way] && scrolls(at, way, style)) found[way] = at;
    if (style.position === "fixed" || (found.y && found.x)) break;
  }
  return found;
}

/** Its part from a to b that nothing covers, the longest of them where there are more; in the screen's own measure. */
function uncovered(box: Element, way: Way, across: number, from: number, to: number): [number, number] {
  const own = (at: number) => {
    const hit = way === "y" ? document.elementFromPoint(across, at) : document.elementFromPoint(at, across);
    return Boolean(hit && box.contains(hit));
  };
  const last = to - from - 1;
  const steps = Math.max(4, Math.ceil(last / 24));
  const at = (step: number) => from + 0.5 + (last * step) / steps;
  if ([0, 0.25, 0.5, 0.75, 1].every((part) => own(at(part * steps)))) return [from, to];
  let best: [number, number] = [0, 0];
  // The edge between one that is seen and one that isn't, to the pixel.
  const edge = (inside: number, outside: number) => {
    while (Math.abs(inside - outside) > 1) own((inside + outside) / 2) ? (inside = (inside + outside) / 2) : (outside = (inside + outside) / 2);
    return inside;
  };
  for (let step = 0; step <= steps; step++) {
    if (!own(at(step))) continue;
    const first = step;
    while (step < steps && own(at(step + 1))) step++;
    const run: [number, number] = [first ? edge(at(first), at(first - 1)) : from, step < steps ? edge(at(step), at(step + 1)) : to];
    if (run[1] - run[0] > best[1] - best[0]) best = run;
  }
  return best;
}

/** Follows the pointer and the keys, for the whole of the page's life. */
export function drawScrollBars() {
  const bars = (["y", "x"] as const).map((way): Bar => {
    const thumb = document.body.appendChild(document.createElement("div"));
    thumb.className = "m-scroll-thumb";
    thumb.hidden = true;
    thumb.setAttribute("aria-hidden", "true");
    return { way, thumb, box: null, from: 0, to: 0, seen: [0, 0] };
  });
  const place = (bar: Bar) => {
    const { way, thumb, box } = bar;
    const over = box?.isConnected ? most(box, way) : 0;
    if (!box || over <= 1) return void ((thumb.hidden = true), (bar.seen = [0, 0]));
    const rect = box.getBoundingClientRect();
    const toStart = getComputedStyle(box).direction === "rtl";
    const start = way === "y" ? rect.top + box.clientTop : rect.left + box.clientLeft;
    const track = way === "y" ? box.clientHeight : box.clientWidth;
    const long = Math.min(track - 2 * EDGE, Math.max(LEAST, (track * track) / (track + over) - 2 * EDGE));
    const gone = way === "y" ? box.scrollTop : toStart ? over + box.scrollLeft : box.scrollLeft;
    bar.from = start + EDGE + (track - 2 * EDGE - long) * Math.max(0, Math.min(1, gone / over));
    bar.to = bar.from + long;
    const across = way === "x" ? rect.top + box.clientTop + box.clientHeight - EDGE - WIDE
      : toStart ? rect.left + box.clientLeft + EDGE : rect.left + box.clientLeft + box.clientWidth - EDGE - WIDE;
    bar.seen = held?.bar === bar ? [bar.from, bar.to] : uncovered(box, way, across + WIDE / 2, bar.from, bar.to);
    thumb.hidden = bar.seen[1] - bar.seen[0] < 1;
    const cut = `${bar.seen[0] - bar.from}px`, left = `${bar.to - bar.seen[1]}px`;
    Object.assign(thumb.style, way === "y"
      ? { left: `${across}px`, top: `${bar.from}px`, width: `${WIDE}px`, height: `${long}px`, clipPath: `inset(${cut} 0 ${left} 0)` }
      : { left: `${bar.from}px`, top: `${across}px`, width: `${long}px`, height: `${WIDE}px`, clipPath: `inset(0 ${left} 0 ${cut})` });
  };
  let asked = 0;
  const draw = () => {
    asked ||= requestAnimationFrame(() => {
      asked = 0;
      bars.forEach(place);
    });
  };
  const sized = new ResizeObserver(draw);
  const show = (boxes: Record<Way, Element | null>) => {
    if (bars.every((bar) => bar.box === boxes[bar.way])) return draw();
    sized.disconnect();
    for (const bar of bars) {
      const box = (bar.box = boxes[bar.way]);
      if (!box) continue;
      // In the colour of where it stands: a dark sidebar beside a light page has its own.
      bar.thumb.style.background = getComputedStyle(box).getPropertyValue("--m-scroll");
      for (const one of [box, box.firstElementChild, box.lastElementChild]) if (one) sized.observe(one);
    }
    draw();
  };

  let target: Element | null = null;
  let keyed = 0;
  let done = 0;
  const under = () => show(around(target));
  /** The thumb under the pointer: a little wider to take than it is seen. */
  const thumbAt = (event: MouseEvent) => bars.find(({ way, box, thumb, seen }) => {
    if (!box || !thumb.offsetWidth) return false;
    const [along, across] = way === "y" ? [event.clientY, event.clientX] : [event.clientX, event.clientY];
    const at = thumb.getBoundingClientRect();
    const side = way === "y" ? at.left : at.top;
    return along >= seen[0] && along < seen[1] && across >= side - EDGE && across < side + WIDE + EDGE;
  });
  const mark = (box: Element | null) => {
    const was = document.querySelector("[data-on-bar]");
    if (was === box) return;
    was?.removeAttribute("data-on-bar");
    box?.setAttribute("data-on-bar", "");
  };
  const first = { capture: true, passive: true };

  window.addEventListener("pointermove", (event) => {
    if (event.pointerType === "touch") return;
    if (held) {
      const { bar: { way, from, to, box } } = held;
      if (!box) return;
      const now = way === "y" ? event.clientY : event.clientX;
      const over = most(box, way);
      const track = (way === "y" ? box.clientHeight : box.clientWidth) - 2 * EDGE - (to - from);
      const each = over / Math.max(1, track);
      const was = way === "y" ? box.scrollTop : box.scrollLeft;
      box.scrollBy({ [way === "y" ? "top" : "left"]: (now - held.at) * each, behavior: "instant" });
      const went = (way === "y" ? box.scrollTop : box.scrollLeft) - was;
      // More came in over it, as older messages do: from here on by the new measure.
      held.at = over !== held.over ? now : held.at + went / each;
      held.over = over;
      return;
    }
    const now = event.target instanceof Element ? event.target : null;
    if (now !== target || done) {
      window.clearTimeout(done);
      done = 0;
      target = now;
      under();
    } else draw();
    mark(thumbAt(event)?.box ?? null);
  }, first);
  document.documentElement.addEventListener("pointerleave", () => {
    if (held) return;
    target = null;
    under();
    mark(null);
  });
  window.addEventListener("scroll", (event) => {
    const box = event.target;
    if (!(box instanceof Element)) return;
    // Scrolled by the keys, wherever the pointer rests.
    if (!held && performance.now() - keyed < 200 && !box.contains(target)) {
      const style = getComputedStyle(box);
      show({ y: scrolls(box, "y", style) ? box : null, x: scrolls(box, "x", style) ? box : null });
      window.clearTimeout(done);
      done = window.setTimeout(() => ((done = 0), under()), KEYED_MS);
    }
    if (bars.some((bar) => bar.box && (bar.box === box || box.contains(bar.box)))) draw();
  }, first);
  window.addEventListener("keydown", () => (keyed = performance.now()), first);
  window.addEventListener("resize", draw);
  // What a key opened over it covers its bar as well, the pointer still where it was: what opens takes the focus.
  window.addEventListener("focusin", draw, first);

  // A press on a thumb is the bar's alone, to its end: nothing under it is pressed, chosen or dragged, no menu closed by it,
  // and what is written in keeps the caret.
  const taken = (event: Event) => {
    event.preventDefault();
    event.stopImmediatePropagation();
  };
  let ours = false;
  window.addEventListener("pointerdown", (event) => {
    ours = false;
    const bar = event.button === 0 && event.pointerType !== "touch" ? thumbAt(event) : undefined;
    if (!bar) return;
    ours = true;
    taken(event);
    held = { bar, at: bar.way === "y" ? event.clientY : event.clientX, over: most(bar.box!, bar.way) };
    bar.box!.setPointerCapture(event.pointerId);
  }, true);
  const free = (event: PointerEvent) => {
    if (!held) return;
    taken(event);
    const box = (freed = held.bar.box);
    held = null;
    window.setTimeout(() => freed === box && (freed = null), 100);
    // Past the press's own click.
    window.setTimeout(() => (ours = false));
    draw();
  };
  window.addEventListener("pointerup", free, true);
  window.addEventListener("pointercancel", free, true);
  for (const kind of ["mousedown", "mouseup", "click"]) window.addEventListener(kind, (event) => ours && taken(event), true);
}
