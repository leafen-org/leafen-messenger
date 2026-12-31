// The line written in, as a phone's keys come up: the screen grows shorter
// over them, and a canvas or a window that scrolls held its low lines where
// the keys are now, the one just pressed among them. It comes up over the
// foot of what holds it. One the reader had scrolled away from stays there.
import { bringLineOver, caretLineBottom, pageScrollOf } from "@leafen/shared-web/lineInSight";

/** What is written in now, and what in it may scroll it. */
function written(): { field: HTMLElement; from: Element } | null {
  const field = document.activeElement;
  if (!(field instanceof HTMLElement)) return null;
  if (field.isContentEditable) return { field, from: field };
  return field.matches("input, textarea") && field.parentElement ? { field, from: field.parentElement } : null;
}

/** The foot of what scrolls it, or of the screen (foot) over that. */
const footOf = (from: Element, foot: number) => Math.min(foot, pageScrollOf(from)?.getBoundingClientRect().bottom ?? foot);

/** Asked before the screen grows shorter, where it ended (foot): what has the line written in show after, if it showed. */
export function writtenStays(foot: number): ((now: number) => void) | null {
  const at = written();
  if (!at || caretLineBottom(at.field) > footOf(at.from, foot)) return null;
  return (now) => void bringLineOver(at.from, caretLineBottom(at.field), footOf(at.from, now));
}
