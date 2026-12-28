// Where the keys are in the sidebar's tree (SidebarTree.tsx), kept as its rows
// are drawn anew: a row moved to another section — starred, moved, taken back —
// is another element there, the one that had the focus gone with it.
const ITEM = '[role="treeitem"]';

/** The tree's items as they are shown, in their order: none under a bulk
 * managing's veil or a closed part. */
export function treeItems(tree: Element): HTMLElement[] {
  return [...tree.querySelectorAll<HTMLElement>(ITEM)].filter((item) => !item.closest("[inert]") && item.getClientRects().length > 0);
}

/** The item the keys were on last, and where it stood. */
let last: { item: HTMLElement; at: number } | null = null;
export const keysOn = () => last?.item ?? null;
export function keepKeys(tree: Element, item: HTMLElement) {
  last = { item, at: treeItems(tree).indexOf(item) };
}

/** What had the focus, to give it back to: a row of the sidebar's drawn anew
 * is the one drawn for its conversation now (data-item), one gone from there
 * the row now where it stood. */
export function drawnAgain(was: HTMLElement | null | undefined): HTMLElement | null {
  if (!was || was.isConnected) return was ?? null;
  const tree = document.querySelector(".m-sidebar-list");
  if (!tree || !was.dataset.item) return null;
  const again = tree.querySelector<HTMLElement>(`[data-item="${CSS.escape(was.dataset.item)}"]`);
  if (again || last?.item !== was) return again;
  const all = treeItems(tree);
  return all[Math.min(Math.max(last.at, 0), all.length - 1)] ?? null;
}
