// A message box's emoji button and the picker it opens, over the line the
// caret is in and as far along as it: the emoji picked goes where the caret was as the button was pressed
// (Composer.tsx is the box).
import { useRef, useState, type CSSProperties, type RefObject } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";

import { caretPlace, caretToEnd } from "./boxWords";
import { choose, ensureLines, insertEmoji } from "./editing";
import { emojiChar, ownEmojiPicture } from "./emoji";
import { EmojiPicker } from "./EmojiPicker";
import * as I from "./icons";
import { phoneKeys } from "./phone";
import { Catch } from "./Under";
import type { Words } from "./words";

// How far over the caret's line the picker stands, how much of a low window is left beside it, and the least it is high:
// where the room over the line is less than it is, it comes down over that, whole in the window (useShiftedIn).
const OVER = 6, LEFT = 200, LEAST = 320;

/** The button, where the box's tools are, and the picker, where it opens over the box. */
export function useBoxEmoji(o: { t: Words; editor: RefObject<HTMLDivElement | null>; onPicked: () => void }) {
  const { t, editor } = o;
  const range = useRef<Range | null>(null);
  const [at, setAt] = useState<CSSProperties | null>(null);
  const button = (
    <button
      type="button"
      className="m-icon-button"
      aria-label={t("emoji")}
      title={t("emoji")}
      onMouseDown={(event) => event.preventDefault()}
      onClick={() => {
        const selection = window.getSelection();
        range.current = selection && selection.rangeCount > 0 && editor.current?.contains(selection.anchorNode) ? selection.getRangeAt(0).cloneRange() : null;
        const words = editor.current;
        if (!words) return;
        // At the box's start for a caret at its line's, and from there as far along as the caret.
        const box = sidesOf((words.closest(".m-composer") ?? words).getBoundingClientRect()).start, caret = caretPlace(words, range.current);
        const along = caret.start - sidesOf(words.getBoundingClientRect()).start - parseFloat(getComputedStyle(words).paddingInlineStart);
        setAt({ position: "fixed", insetInlineStart: box - 4 + along, bottom: window.innerHeight - caret.top + OVER, maxHeight: Math.max(LEAST, window.innerHeight - LEFT) });
      }}
    >
      <I.Smile size={18} />
    </button>
  );
  // The box has the keys again, its caret where it was, or at its words' end where it had none.
  const back = () => {
    setAt(null);
    const box = editor.current;
    if (!box) return;
    box.focus();
    ensureLines(box);
    if (range.current) choose(range.current);
    else caretToEnd(box);
  };
  // Closed with nothing picked, a phone's keyboard doesn't come up for a box that wasn't being written in.
  const close = () => (range.current || !phoneKeys() ? back() : setAt(null));
  const picker = at && (
    <>
      <Catch onClose={close} />
      <EmojiPicker
        t={t}
        style={at}
        onClose={close}
        onPick={(name) => {
          back();
          if (!editor.current) return;
          insertEmoji(emojiChar(name) ?? `:${name}:`, name, ownEmojiPicture(name));
          o.onPicked();
        }}
      />
    </>
  );
  return { button, picker };
}
