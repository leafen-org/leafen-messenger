// ⌥↑ ⌥↓: the conversation before or after the row the reader is at, in the list
// beside it as it stands — sections, stars and what the reader sorts or hides
// as they show it. Where a page of the sidebar's own is open (Unreads,
// Threads…), it is the page's row they go on from.

// The conversations' rows and the pages' in the sidebar, or the direct messages' list.
const ROWS = '.m-sidebar-list [role="treeitem"][data-leads], .m-dms-list [role="listitem"]';
const PLACE = '[aria-level="2"], [role="listitem"]';

/** Opens it, or the nearest with something unread that way; false where no list stands beside. */
export function stepBeside(by: number, unreadOnly = false): boolean {
  const rows = [...document.querySelectorAll<HTMLElement>(ROWS)].filter((row) => row.getClientRects().length > 0);
  if (!rows.length) return false;
  const now = rows.findIndex((row) => row.getAttribute("aria-current") === "true");
  const fits = (row: HTMLElement) => row.matches(PLACE) && (!unreadOnly || row.classList.contains("m-unread"));
  // Past the first it goes on from the last, and past the last from the first; one with something unread is looked for that way alone.
  for (let gone = 0, at = now < 0 && by < 0 ? rows.length - 1 : now + by; gone < rows.length - Number(now >= 0); gone++, at += by) {
    if (unreadOnly && !rows[at]) break;
    const row = rows.at(at % rows.length)!;
    if (!fits(row)) continue;
    row.click();
    row.scrollIntoView({ block: "nearest" });
    break;
  }
  return true;
}
