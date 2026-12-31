// A conversation's tabs after its messages in their one order, for its tab
// row and its tab manager alike: as the messenger lists them (menuOrder.ts)
// till its people move one, then as they are kept, with the built-in ones not
// kept yet (pins, workflows, files and links) after them; a built-in one
// shows as its manager left it, else once it holds something. Those that
// don't show keep their place among those that do.
import { TABS } from "./menuOrder";
import { BUILT_IN, type BuiltIn, type FolderTab, type LinkTab, type Tab } from "./useTabs";

export type TabRow = { key: string; tab: Tab } | { key: string; folder: FolderTab } | { key: string; link: LinkTab } | { key: string; builtIn: BuiltIn["type"]; id?: string; shown: boolean; set: boolean };

export function tabRows(o: { tabs: Tab[]; folders: FolderTab[]; links: LinkTab[]; builtIns: BuiltIn[]; order: string[]; ordered: boolean }, holds: Record<BuiltIn["type"], boolean>): TabRow[] {
  const rows: TabRow[] = [];
  const builtInRow = (type: BuiltIn["type"], kept?: BuiltIn): TabRow => ({
    key: kept?.id ?? type,
    builtIn: type,
    id: kept?.id,
    shown: kept?.hidden === false || (kept?.hidden === undefined && holds[type]),
    set: kept?.hidden !== undefined,
  });
  for (const id of o.order) {
    const tab = o.tabs.find((one) => one.id === id);
    if (tab) rows.push({ key: tab.id, tab });
    const folder = o.folders.find((one) => one.id === id);
    if (folder) rows.push({ key: folder.id, folder });
    const link = o.links.find((one) => one.id === id);
    if (link) rows.push({ key: link.id, link });
    const kept = o.builtIns.find((one) => one.id === id);
    if (kept) rows.push(builtInRow(kept.type, kept));
  }
  for (const tab of o.tabs) if (!o.order.includes(tab.id)) rows.push({ key: tab.id, tab });
  for (const type of BUILT_IN) if (!o.builtIns.some((one) => one.type === type)) rows.push(builtInRow(type));
  // Its own tabs in the order they came; no two built-in ones are of a kind.
  if (!o.ordered) rows.sort((a, b) => placeOf(a) - placeOf(b));
  return rows;
}

const placeOf = (row: TabRow) => TABS.indexOf("builtIn" in row ? row.builtIn : "own");
/** Whether a canvas is begun before this row while the conversation has none ("캔버스 추가"): where its own tabs stand,
 * right after the messages where its people ordered them. */
export const addsBefore = (row: TabRow | undefined, ordered: boolean) => ordered || !row || placeOf(row) > TABS.indexOf("add");
