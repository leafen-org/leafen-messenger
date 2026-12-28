// The keys of an app's window, which closes by nothing pressed beside it: they
// are in it for as long as it is the one in front. It takes them as it opens
// and again as what was over it closes, and where what had them goes from
// under them — its button off while the app is asked, its blocks drawn anew by
// the app.
import { useEffect, useRef, type RefObject } from "react";

const FIELD = ".m-kit-body input:not([type=file]), .m-kit-body textarea";
const takes = (one: HTMLElement | null): one is HTMLElement => Boolean(one?.isConnected && !one.matches(":disabled"));

/** front: whether it is the one in front; drawn: what changes as what it holds may. */
export function useWindowKeys(own: RefObject<HTMLElement | null>, front: boolean, drawn: unknown[]) {
  // What in it had them last, for them to go back to.
  const had = useRef<HTMLElement | null>(null);
  const before = useRef(false);
  useEffect(() => {
    const box = own.current;
    if (!box) return;
    const heard = (event: FocusEvent) => event.target !== box && (had.current = event.target as HTMLElement);
    box.addEventListener("focusin", heard);
    return () => box.removeEventListener("focusin", heard);
  }, []);
  useEffect(() => {
    const box = own.current, came = front && !before.current;
    before.current = front;
    if (!box || !front) return;
    const now = document.activeElement as HTMLElement | null;
    if (now !== box && box.contains(now) && takes(now)) return;
    // Where something else over the screen has them since (a menu, a picture's window), they stay.
    if (!came && now && now !== document.body && !box.contains(now)) return;
    (takes(had.current) ? had.current : box.contains(had.current) ? box : box.querySelector<HTMLElement>(FIELD) ?? box).focus({ preventScroll: !came });
  }, [front, ...drawn]);
}
