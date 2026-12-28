// What is written while a window or a menu stands over the screen never goes into what was being written behind it.
// A window takes the keys as it opens (dialogFocus.ts), but where words go is the page's own selection, which stays in
// the box behind: a letter pressed does nothing there, and words that come whole — a Korean syllable being put together,
// one dictated, an emoji of the system's own picker — went into the box, taking the focus there after them. Stopped here,
// once for every window and menu, now and later. The box has its caret, or the words chosen in it, again as it is gone back
// to: a window's own field takes the page's selection as it takes the keys, and a box focused after it has the caret before all its words.
const GROUND = ".m-modal-back, .m-viewer-back";
// Whatever stands over the screen: a window on its ground, a small one or a menu (Under.tsx), the search, a person's card.
const FRONT = `${GROUND}, .m-menu-catch, .m-quick, .m-profile-card, .m-emoji-picker`;

const field = (at: EventTarget | null): at is HTMLElement => at instanceof HTMLElement && (at.isContentEditable || at.matches("input, textarea"));

// Which of the grounds over the screen are in front: by their layer, one in another having that one's, and of a layer the last.
const layer = (ground: Element): number => {
  const holds = ground.parentElement?.closest(GROUND);
  return holds ? layer(holds) : Number(getComputedStyle(ground).zIndex) || 0;
};

/** The window's ground over the screen that something stands behind, if any: the front one, which it isn't in — one opened over a file
 * opened large has that behind it. */
export function windowOver(at: Element): Element | undefined {
  const [first, ...others] = document.querySelectorAll(GROUND);
  const front = first && others.reduce((top, one) => (layer(one) >= layer(top) ? one : top), first);
  return front?.contains(at) ? undefined : front;
}

// Whether the caret was put somewhere in a box: a box that takes the focus with none has it at its very start.
function putIn(selection: Selection, box: Element): boolean {
  if (!selection.rangeCount || !box.contains(selection.anchorNode)) return false;
  const { startContainer, startOffset } = selection.getRangeAt(0);
  const before = document.createRange();
  before.setStart(box, 0);
  before.setEnd(startContainer, startOffset);
  return !selection.isCollapsed || before.toString() !== "";
}

/** Watches where words go, for the whole page. */
export function keepTextInFront(): void {
  // Where the caret was in a box it was taken from.
  const left = new WeakMap<Element, Range>();
  const written = (event: Event) => {
    if (field(event.target) || !document.querySelector(FRONT)) return;
    if (event.cancelable) event.preventDefault();
    const selection = window.getSelection();
    const range = selection?.rangeCount ? selection.getRangeAt(0) : null;
    const box = (range?.startContainer instanceof Element ? range.startContainer : range?.startContainer.parentElement)?.closest('[contenteditable="true"]');
    if (!range || !box) return;
    left.set(box, range.cloneRange());
    selection!.removeAllRanges();
  };
  window.addEventListener("compositionstart", written, true);
  window.addEventListener("beforeinput", written, true);
  document.addEventListener("focusout", ({ target }) => {
    const selection = window.getSelection();
    if (target instanceof HTMLElement && target.matches(".m-editor") && selection?.rangeCount && target.contains(selection.anchorNode))
      left.set(target, selection.getRangeAt(0).cloneRange());
  }, true);
  document.addEventListener("focusin", ({ target }) => {
    if (!(target instanceof HTMLElement)) return;
    const range = left.get(target);
    left.delete(target);
    const selection = window.getSelection();
    if (range && selection && target.contains(range.startContainer) && !putIn(selection, target)) (selection.removeAllRanges(), selection.addRange(range));
  }, true);
  // A message's box behind a window that takes the focus by itself (a message just sent, a conversation gone to) gives it
  // back to the window. Two frames on: a window whose own button puts words in the box is gone by then.
  document.addEventListener("focusin", ({ target }) => {
    if (!(target instanceof HTMLElement) || !target.matches(".m-editor") || !windowOver(target)) return;
    requestAnimationFrame(() => requestAnimationFrame(() => {
      if (document.activeElement !== target) return;
      const own = windowOver(target)?.querySelector<HTMLElement>("[role=dialog], [role=alertdialog]");
      if (!own) return;
      if (!own.hasAttribute("tabindex")) own.tabIndex = -1;
      own.focus({ preventScroll: true });
    }));
  }, true);
}
