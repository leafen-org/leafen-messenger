// The handle that moves one thing among those of its kind beside it
// ([data-moves], a step in its list or a branch in its step): dragged, it goes
// along with the pointer, a line where it would be put; by the keys, ↑ and ↓.
import { useEffect, useRef, type PointerEvent as Press } from "react";
import { imeComposing } from "@leafen/shared-web/fieldKeyBoundary";

import { useKnown } from "./context";

const PAST = 4, NEAR = 56, STEP = 12;

export function Grip(props: { onMove: (by: number) => void }) {
  const { t } = useKnown();
  const move = useRef(props.onMove);
  move.current = props.onMove;
  const putDown = useRef<(() => void) | null>(null);
  useEffect(() => () => putDown.current?.(), []);
  const takeUp = (event: Press<HTMLButtonElement>) => {
    const grip = event.currentTarget, own = grip.closest<HTMLElement>("[data-moves]");
    if (event.button !== 0 || putDown.current || !own) return;
    const beside = [...own.parentElement!.querySelectorAll<HTMLElement>(":scope > [data-moves]")];
    const from = beside.indexOf(own), others = beside.filter((one) => one !== own);
    const page = own.closest<HTMLElement>(".m-wf-canvas"), top = page?.scrollTop ?? 0, began = event.clientY;
    let y = began, to = from, going = false, frame = 0;
    const mark = () => {
      others.forEach((one) => one.removeAttribute("data-drop"));
      to = others.filter((one) => ((at) => y > at.top + at.height / 2)(one.getBoundingClientRect())).length;
      if (to !== from) (others[to] ?? others.at(-1))?.setAttribute("data-drop", others[to] ? "before" : "after");
      own.style.transform = `translateY(${y - began + (page?.scrollTop ?? 0) - top}px)`;
    };
    // The page goes on as what is dragged nears its end.
    const goOn = () => {
      const box = page?.getBoundingClientRect();
      const by = !box ? 0 : y < box.top + NEAR ? -STEP : y > box.bottom - NEAR ? STEP : 0;
      if (by) {
        page!.scrollTop += by;
        mark();
      }
      frame = requestAnimationFrame(goOn);
    };
    const onMove = (now: PointerEvent) => {
      y = now.clientY;
      if (!going && Math.abs(y - began) < PAST) return;
      if (!going) {
        going = true;
        own.setAttribute("data-moving", "");
        goOn();
      }
      mark();
    };
    const onKey = (key: KeyboardEvent) => {
      if (key.key !== "Escape") return;
      key.preventDefault();
      key.stopPropagation();
      putDown.current?.();
    };
    const drop = () => {
      const by = going ? to - from : 0;
      putDown.current?.();
      if (by) move.current(by);
    };
    const leave = () => putDown.current?.();
    putDown.current = () => {
      putDown.current = null;
      cancelAnimationFrame(frame);
      grip.removeEventListener("pointermove", onMove);
      grip.removeEventListener("pointerup", drop);
      grip.removeEventListener("lostpointercapture", leave);
      window.removeEventListener("keydown", onKey, true);
      others.forEach((one) => one.removeAttribute("data-drop"));
      own.removeAttribute("data-moving");
      own.style.transform = "";
    };
    grip.setPointerCapture(event.pointerId);
    grip.addEventListener("pointermove", onMove);
    grip.addEventListener("pointerup", drop);
    grip.addEventListener("lostpointercapture", leave);
    window.addEventListener("keydown", onKey, true);
  };
  return (
    <button type="button" className="m-icon-button m-wf-grip" aria-label={t("wfReorder")} title={t("wfReorder")} onPointerDown={takeUp}
      onKeyDown={(event) => {
        const by = event.key === "ArrowUp" ? -1 : event.key === "ArrowDown" ? 1 : 0;
        if (!by || imeComposing(event)) return;
        event.preventDefault();
        const own = event.currentTarget.closest("[data-moves]")!;
        const beside = by < 0 ? own.previousElementSibling : own.nextElementSibling;
        if (beside?.matches("[data-moves]")) props.onMove(by);
      }}>
      <span aria-hidden="true">⠿</span>
    </button>
  );
}
