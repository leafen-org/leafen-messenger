// Where a link in a message's words leads, as the pointer rests on it: a small card over it with the whole address, to
// open or to copy — of one named otherwise too, whose words don't say it. One layer for every message of the page, as a
// button's name is (Tips.tsx). It stays while the pointer is on either.
import { useEffect, useRef, useState } from "react";
import { copyText } from "@leafen/shared-web/copyText";

import { sayDone } from "./act";
import * as I from "./icons";
import { narrow } from "./phone";
import { RESTS_SHORT, TipBubble, useTipGone } from "./tip";
import { words } from "./words";
import "./linkPeeks.css";

// A link of a message's own words: a mention, a canvas or a message named in them has a card or a name of its own.
const LINK = '.m-text a[href][target="_blank"]:not([class])';
const LEAVES = 250;

export function LinkPeeks() {
  const [at, setAt] = useState<HTMLAnchorElement | null>(null);
  const timer = useRef(0);
  const soon = (wait: number, link: HTMLAnchorElement | null) => {
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setAt(link?.isConnected ? link : null), wait);
  };
  const close = () => {
    window.clearTimeout(timer.current);
    setAt(null);
  };
  useEffect(() => {
    let over: Element | null = null;
    const moved = (event: PointerEvent) => {
      const on = event.pointerType === "mouse" && event.target instanceof Element ? event.target.closest(`.m-link-peek, ${LINK}`) : null;
      if (on === over) return;
      over = on;
      if (on instanceof HTMLAnchorElement && event.buttons === 0 && !narrow()) soon(RESTS_SHORT, on);
      else if (on?.matches(".m-link-peek")) window.clearTimeout(timer.current);
      else soon(LEAVES, null);
    };
    const pressed = (event: Event) => !(event.target instanceof Element && event.target.closest(".m-link-peek")) && close();
    document.addEventListener("pointerover", moved, { capture: true, passive: true });
    document.addEventListener("pointerdown", pressed, { capture: true, passive: true });
    document.addEventListener("keydown", close, { capture: true, passive: true });
    return () => {
      window.clearTimeout(timer.current);
      document.removeEventListener("pointerover", moved, { capture: true });
      document.removeEventListener("pointerdown", pressed, { capture: true });
      document.removeEventListener("keydown", close, { capture: true });
    };
  }, []);
  useTipGone(at, close);
  if (!at) return null;
  const t = words();
  return (
    <TipBubble at={at} className="m-link-peek" named={t("link")}>
      <div className="m-link-peek-head">
        <I.LinkIcon size={16} />
        <strong>{t("link")}</strong>
        <a className="m-icon-button" href={at.href} target="_blank" rel="noreferrer noopener" aria-label={t("openWord")} title={t("openWord")} onClick={close}><I.OpenInNew size={16} /></a>
        <button type="button" className="m-icon-button" aria-label={t("copyLink")} title={t("copyLink")}
          onClick={() => void copyText(at.href).then((copied) => copied && (sayDone(t("linkCopied")), close()))}><I.Copy size={16} /></button>
      </div>
      <p dir="ltr">{at.href}</p>
    </TipBubble>
  );
}
