// A picture opened large (FileViewer.tsx), looked at closely: turned, and
// zoomed — by the bar's buttons and slider about the middle of what is seen, by
// two fingers and by two taps where they are —, and moved about under a finger
// or the pointer as far as its edges. Whole, a finger pulling it down closes it.
import { useEffect, useRef, useState, type PointerEvent } from "react";

import * as I from "./icons";
import type { ShownFile } from "./MessageFiles";
import type { Words } from "./words";

/** Where a picture is zoomed from and to, 100 as it is whole in the view; and what two taps zoom it to. */
const LEAST = 100;
const MOST = 400;
const TAPPED = 250;
// Two taps this soon after each other and this near are one; a finger moved further is no tap.
const SOON_MS = 300;
const NEAR = 30;
const STILL = 10;
// Pulled down so far it closes as it is let go, or so fast after a short way.
const FAR = 100;
const FAST = 0.5;

type Point = { x: number; y: number };
/** x, y: how far its middle stands from the view's. */
type Look = Point & { zoom: number; turn: number };
const WHOLE: Look = { zoom: LEAST, turn: 0, x: 0, y: 0 };

/** The look with its zoom and its place within what they may be: an edge of the picture comes no further in than the view's. */
function held(look: Look, picture: HTMLImageElement | null): Look {
  const room = picture?.parentElement;
  if (!picture || !room) return look;
  const zoom = Math.min(MOST, Math.max(LEAST, look.zoom)), size = [picture.offsetWidth, picture.offsetHeight];
  const [width, height] = (look.turn % 180 === 0 ? size : size.reverse()) as [number, number];
  const within = (at: number, whole: number, seen: number) => {
    const over = Math.max(0, ((whole * zoom) / 100 - seen) / 2);
    return Math.min(over, Math.max(-over, at));
  };
  return { ...look, zoom, x: within(look.x, width, room.clientWidth), y: within(look.y, height, room.clientHeight) };
}

/** The look zoomed so that what stands at a point (from the view's middle) goes to another, or stays there. */
function zoomedAt(look: Look, zoom: number, at: Point, to: Point = at): Look {
  const next = Math.min(MOST, Math.max(LEAST, zoom)), by = next / look.zoom;
  return { ...look, zoom: next, x: to.x - (at.x - look.x) * by, y: to.y - (at.y - look.y) * by };
}

/** How the picture is looked at, for its stage and its controls in the bar. */
export function useLook() {
  const [look, setLook] = useState(WHOLE);
  const picture = useRef<HTMLImageElement>(null), now = useRef(WHOLE);
  const put = (next: Look) => setLook((now.current = held(next, picture.current)));
  return { look, picture, now, put, whole: () => put(WHOLE) };
}
type Looking = ReturnType<typeof useLook>;

export function PictureControls({ t, looking: { look, now, put, whole } }: { t: Words; looking: Looking }) {
  const { zoom, turn } = look;
  const zoomTo = (to: number) => put(zoomedAt(now.current, to, { x: 0, y: 0 }));
  return (
    <>
      <button type="button" className="m-viewer-button" aria-label={t("rotate")} title={t("rotate")} onClick={() => put({ ...now.current, turn: (turn + 90) % 360, x: 0, y: 0 })}><I.Rotate size={18} /></button>
      <span className="m-viewer-zoom">
        <button type="button" aria-label={t("zoomOut")} title={t("zoomOut")} disabled={zoom <= LEAST} onClick={() => zoomTo(zoom - 25)}>−</button>
        <input type="range" min={LEAST} max={MOST} step={5} value={zoom} aria-label={t("zoom")} onChange={(event) => zoomTo(Number(event.target.value))} />
        <button type="button" aria-label={t("zoomIn")} title={t("zoomIn")} disabled={zoom >= MOST} onClick={() => zoomTo(zoom + 25)}>+</button>
      </span>
      {(zoom !== LEAST || turn !== 0) && (
        <button type="button" className="m-viewer-button" aria-label={t("zoomReset")} title={t("zoomReset")} onClick={whole}><I.Refresh size={18} /></button>
      )}
    </>
  );
}

export function PictureStage({ file, looking, onClose, onMissed }: { file: ShownFile; looking: Looking; onClose: () => void; onMissed: () => void }) {
  const { look, picture, now, put } = looking;
  const [pulled, setPulled] = useState(0);
  const [moving, setMoving] = useState(false);
  // The fingers down, and how it all stood as the last of them came or went.
  const down = useRef(new Map<number, Point>());
  const from = useRef({ look: WHOLE, mid: { x: 0, y: 0 }, apart: 1, at: 0, moved: false });
  const pull = useRef(0), tapped = useRef({ at: 0, x: 0, y: 0 });

  // The view turned on its side, or narrower beside its thread, has other edges.
  useEffect(() => {
    const sized = new ResizeObserver(() => put(now.current));
    if (picture.current?.parentElement) sized.observe(picture.current.parentElement);
    return () => sized.disconnect();
  }, []);

  /** The middle of the fingers down, from the view's, and how far apart they are. */
  const fingers = () => {
    const room = picture.current!.parentElement!.getBoundingClientRect(), [one, two = one] = [...down.current.values()] as [Point, Point?];
    return { mid: { x: (one.x + two.x) / 2 - room.left - room.width / 2, y: (one.y + two.y) / 2 - room.top - room.height / 2 }, apart: Math.hypot(one.x - two.x, one.y - two.y) || 1 };
  };
  const begin = (moved: boolean) => down.current.size > 0 && (from.current = { look: now.current, ...fingers(), at: performance.now(), moved });
  const pullTo = (by: number) => setPulled((pull.current = by));

  const press = (event: PointerEvent<HTMLDivElement>) => {
    if (event.button !== 0 || !picture.current || down.current.size > 1) return;
    event.currentTarget.setPointerCapture(event.pointerId);
    down.current.set(event.pointerId, { x: event.clientX, y: event.clientY });
    pullTo(0);
    begin(down.current.size > 1);
  };
  const move = (event: PointerEvent<HTMLDivElement>) => {
    if (!down.current.has(event.pointerId) || !picture.current) return;
    down.current.set(event.pointerId, { x: event.clientX, y: event.clientY });
    const { mid, apart } = fingers(), was = from.current, x = mid.x - was.mid.x, y = mid.y - was.mid.y;
    if (!was.moved && Math.hypot(x, y) < STILL) return;
    was.moved = true;
    setMoving(true);
    if (down.current.size > 1) put(zoomedAt(was.look, (was.look.zoom * apart) / was.apart, was.mid, mid));
    else if (was.look.zoom > LEAST) put({ ...was.look, x: was.look.x + x, y: was.look.y + y });
    else if (event.pointerType !== "mouse" && (pull.current > 0 || y > Math.abs(x))) pullTo(Math.max(0, y));
  };
  const lift = (event: PointerEvent<HTMLDivElement>, meant = true) => {
    if (!down.current.delete(event.pointerId)) return;
    if (down.current.size > 0) return void begin(true);
    setMoving(false);
    const was = from.current, took = performance.now() - was.at, by = pull.current;
    if (meant && (by > FAR || (by > NEAR && by / took > FAST))) return onClose();
    pullTo(0);
    if (!meant || was.moved || took > SOON_MS || event.pointerType === "mouse") return void (tapped.current.at = 0);
    const last = tapped.current, twice = performance.now() - last.at < SOON_MS && Math.hypot(event.clientX - last.x, event.clientY - last.y) < NEAR;
    tapped.current = { at: twice ? 0 : performance.now(), x: event.clientX, y: event.clientY };
    if (twice) put(zoomedAt(now.current, now.current.zoom > LEAST ? LEAST : TAPPED, was.mid));
  };
  return (
    <div className="m-viewer-stage" onPointerDown={press} onPointerMove={move} onPointerUp={(event) => lift(event)} onPointerCancel={(event) => lift(event, false)}>
      <img className="m-viewer-glow" src={file.url} alt="" aria-hidden="true" />
      <div className="m-viewer-room">
        <img ref={picture} className="m-viewer-picture" src={file.url} alt={file.alt || file.title} draggable={look.zoom === LEAST} onError={onMissed}
          data-turned={look.turn % 180 !== 0 || undefined} data-near={look.zoom > LEAST || undefined} data-moving={moving || undefined}
          style={{ transform: `translate(${look.x}px, ${look.y + pulled}px) rotate(${look.turn}deg) scale(${look.zoom / 100})`, opacity: 1 - Math.min(0.5, pulled / 600) }} />
      </div>
    </div>
  );
}
