// What a search found, read a page at a time, and how many there are, the same
// on the results' own page and beside a conversation searched: one deleted goes
// from both at once, and from what counts each kind (Kinds.tsx), and one whose
// deleting was refused comes back to them.
import { useCallback, useRef, useState } from "react";

import type { FileObject } from "../filesWire.generated";
import { useLive } from "../liveBus";
import { useRead, type Page, type Read } from "../useRead";
import { useRetold } from "../useRetold";
import type { Match } from "./SearchCard";

/** Reads a page from where the last one ended (cursor, "" for the first), so many of them shown already. */
type Reading<T> = (cursor: string, had: number) => Promise<Page<T>>;

/** anew: how many times what was found was read again since it was asked, for what counts the other kinds with it. */
export type FoundIn<T> = Read<T> & { anew: number };

function useFound<T>(key: string, read: Reading<T>): FoundIn<T> {
  const [anew, setAnew] = useState(0);
  const last = useRef(""), had = useRef(0);
  const found = useRead<T>(key, async (cursor) => {
    const again = !cursor && last.current === key;
    last.current = key;
    const page = await read(cursor, had.current);
    if (again) setAnew((times) => times + 1);
    return page;
  });
  had.current = found.items.length;
  return { ...found, anew };
}

/** The messages found. onTaken: a card's word that its message was taken back by its own tools (gone), or stands
 * after all — told before the live line tells it, and never told when the server refuses. */
export function useFoundMessages(key: string, read: Reading<Match>): FoundIn<Match> & { onTaken: (match: Match, gone: boolean) => void } {
  const found = useFound(key, read);
  const [taken, setTaken] = useState<Match[]>([]);
  useRetold((channel, ts) => found.items.some((one) => one.channel.id === channel && one.ts === ts), (channel, gone) => {
    if (!found.known) return;
    if (gone) found.put((now) => now.filter((one) => one.channel.id !== channel || one.ts !== gone));
    found.reload();
  });
  // One found by its file's name isn't, without the file.
  useLive((event) => {
    if (event.type === "file_deleted" && found.items.some((one) => one.files?.some((file) => file.id === event.file_id))) found.reload();
  });
  const onTaken = useCallback((match: Match, gone: boolean) => setTaken((now) => (now.includes(match) === gone ? now : gone ? [...now, match] : now.filter((one) => one !== match))), []);
  return { ...found, total: found.total - found.items.filter((one) => taken.includes(one)).length, onTaken };
}

/** The files found. */
export function useFoundFiles(key: string, read: Reading<FileObject>): FoundIn<FileObject> {
  const found = useFound(key, read);
  useLive((event) => {
    if (event.type !== "file_deleted" || !found.items.some((one) => one.id === event.file_id)) return;
    found.put((now) => now.filter((one) => one.id !== event.file_id));
    found.reload();
  });
  return found;
}
