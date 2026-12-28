// A message box's emoji button and the picker it opens, at the box's start
// the emoji picked goes where the caret was as the button was pressed
// (Composer.tsx is the box).
import { useRef, useState, type CSSProperties, type RefObject } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";

import { caretToEnd } from "./boxWords";
import { choose, ensureLines, insertEmoji } from "./editing";
import { emojiChar, ownEmojiPicture } from "./emoji";
import { EmojiPicker } from "./EmojiPicker";
import * as I from "./icons";
import { phoneKeys } from "./phone";
import { Catch } from "./Under";
import type { Words } from "./words";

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
      onClick={(event) => {
        const selection = window.getSelection();
        range.current = selection && selection.rangeCount > 0 && editor.current?.contains(selection.anchorNode) ? selection.getRangeAt(0).cloneRange() : null;
        // At the box's start, and over what is written in it.
        const box = (event.currentTarget.closest(".m-composer") ?? event.currentTarget).getBoundingClientRect(), words = editor.current?.getBoundingClientRect() ?? box;
        setAt({ position: "fixed", insetInlineStart: sidesOf(box).start - 4, bottom: window.innerHeight - words.top });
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
