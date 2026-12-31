// The pill that offers a search of the channel, where its days' names come to
// rest: once the reader has gone two of the list's heights up in it by
// themselves — led somewhere by a link, a day or a key, they are where they
// meant to be. It stays as they go down again, until the end of the list or
// another conversation opened; its ✕ puts it away there until the messenger is
// loaded anew.
import { useEffect, useRef, useState, type MouseEvent, type RefObject } from "react";

import * as I from "./icons";
import { useMyPref } from "./myPrefs";
import { narrow } from "./phone";
import { barHeldIn } from "./scrollBars";
import { MAC } from "./shortcutRows";
import type { Words } from "./words";
import "./findPill.css";

const HEIGHTS = 2;
// How long after the wheel turns the list may go on moving by it.
const GLIDES_MS = 600;
const NEAR = 40;
// The conversations whose pill was put away.
const away = new Set<string>();

/** Whether the reader has gone far up in a conversation's list, since it was opened or they were led somewhere in it (led);
 * moved is told of each scroll, by how much. */
export function useGoneUp(box: RefObject<HTMLElement | null>, conversation: string, led?: number) {
  const [on, setOn] = useState("");
  const own = useRef({ at: 0, up: 0 });
  useEffect(() => {
    Object.assign(own.current, { at: 0, up: 0 });
    setOn("");
  }, [conversation, led]);
  useEffect(() => {
    const list = box.current;
    if (!list) return;
    const turned = () => void (own.current.at = performance.now());
    const keyed = (event: KeyboardEvent) => event.key === "PageUp" && !event.shiftKey && !event.ctrlKey && turned();
    list.addEventListener("wheel", turned, { passive: true });
    list.addEventListener("touchmove", turned, { passive: true });
    window.addEventListener("keydown", keyed);
    return () => {
      list.removeEventListener("wheel", turned);
      list.removeEventListener("touchmove", turned);
      window.removeEventListener("keydown", keyed);
    };
  }, [conversation]);
  return {
    on: on === conversation,
    moved: (by: number) => {
      const list = box.current, now = own.current;
      if (!list || away.has(conversation)) return;
      if (list.scrollHeight - list.scrollTop - list.clientHeight < NEAR) return void ((now.up = 0), setOn(""));
      if (!barHeldIn(list) && performance.now() - now.at > GLIDES_MS) return;
      now.up = Math.max(0, now.up - by);
      if (now.up >= HEIGHTS * list.clientHeight && !narrow()) setOn(conversation);
    },
    close: () => (away.add(conversation), setOn("")),
  };
}

export function FindPill({ t, onFind, onClose }: { t: Words; onFind: () => void; onClose: (event: MouseEvent) => void }) {
  // ⌘F presses it (useShortcuts.ts), but for who would have the browser's own.
  const keyed = useMyPref("cmd_f_search") !== "false";
  return (
    <div className="m-find-pill">
      <button type="button" onClick={onFind}>
        <I.Search size={14} />
        <span>{t("searchMessagesInChannel")}</span>
        {keyed && <span className="m-find-pill-keys"><kbd>{MAC ? "⌘" : "Ctrl"}</kbd><kbd>F</kbd></span>}
      </button>
      <button type="button" aria-label={t("close")} onClick={onClose}>
        <I.Close size={12} />
      </button>
    </div>
  );
}

/** ⌘F where the pill stands before the reader: as pressed; whether it was. */
export function pressFindPill(): boolean {
  const pill = document.querySelector(".m-modal-back, .m-viewer-back, .m-menu-catch, .m-quick") ? null : document.querySelector<HTMLElement>(".m-view .m-find-pill:has(kbd) > button");
  pill?.click();
  return Boolean(pill);
}
