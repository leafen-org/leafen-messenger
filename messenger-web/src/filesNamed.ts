// The files whose names hold what is typed, as a search box suggests them while
// one types: over a list of files (FileFind.tsx) and in ⌘K's box.
import { useEffect, useState } from "react";

import { GIVEN_KINDS } from "./fileKinds";
import { readFiles, useSoon, type Filed } from "./readFiles";
import type { Words } from "./words";

/** What a file is called where it is picked. */
export const fileName = (t: Words, file: Filed) => file.title || t(GIVEN_KINDS[file.mimetype] === "list" ? "untitledList" : "untitled");

/** Those the reader may see, what they opened last first; words is what is typed ("" for none), among files.list's
 * arguments to find among some of them alone. */
export function useFilesNamed(t: Words, words: string, among?: Record<string, string>): Filed[] {
  const [found, setFound] = useState<Filed[]>([]);
  const soon = useSoon(words, 150);
  useEffect(() => {
    if (!soon) return;
    let here = true;
    // quiet: unread, it only suggests none; finding them all says why.
    void readFiles({ query: soon, sort: "viewed", ...among }, "").then((read) => here && "items" in read && setFound(read.items));
    return () => void (here = false);
  }, [soon]);
  const wanted = words.toLowerCase();
  // Those read for what was typed a moment ago hold it still, or aren't named.
  return wanted ? found.filter((one) => fileName(t, one).toLowerCase().includes(wanted)) : [];
}
