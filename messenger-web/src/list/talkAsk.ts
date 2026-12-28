// How a list's item is to open as the list opens it: on its thread, where a
// comment on it was followed; and by itself, not beside the list, where the
// reader came to it from their activity. Apart from the list's screens, which
// come as a list is first opened.
let asked = "";
let alone: { item: string; changed: string[] } | null = null;

/** Has the item's thread open as the list opens it. */
export const askTalk = (item: string) => void (asked = item);

/** Whether the item's thread is asked to open, and not yet. */
export const asksTalk = (item: string) => asked !== "" && asked === item;

/** Whether the item's thread was asked to open, once. */
export const takeTalk = (item: string) => {
  const was = asked === item;
  if (was) asked = "";
  return was;
};

/** An item open by itself, and the fields the reader was told changed. */
export type Lone = { item: string; changed: string[] };

/** Has the item open by itself as its list opens it. */
export const askAlone = (item: string, changed: string[] = []) => void (alone = { item, changed });

/** Whether the item was asked to open by itself, once; asked for one, another opens beside its list. */
export const takeAlone = (item: string): Lone | null => {
  const was = alone?.item === item ? alone : null;
  alone = null;
  return was;
};
