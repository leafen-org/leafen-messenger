// A file's address opened in a window of its own by someone it wasn't given to
// — passed on, kept from before, or typed —, which the server answers with the
// messenger's page: the file is whoever's is signed in here to open, by an
// address of their own (FilePage.tsx).
const PLACE = /^\/messenger\/files\/([^/]+)\/([^/]+)$/;

/** marked: the address was one this page goes on to (FilePage.tsx), and didn't open. */
export type FileAsked = { id: string; name: string; download: boolean; marked: boolean };

/** The file this page's address names, null for any other page. What the
 * address says of whom it was given to is taken off it: it is no one's here. */
export function fileAsked(): FileAsked | null {
  const { pathname, search } = window.location;
  const [, id, name] = PLACE.exec(pathname) ?? [];
  if (!id || !name) return null;
  const said = new URLSearchParams(search), download = said.has("download"), marked = said.has("window");
  window.history.replaceState(window.history.state, "", pathname + (download ? "?download=1" : ""));
  let read = name;
  try {
    read = decodeURIComponent(name);
  } catch {
    // Its name as it is written, where that isn't one written by us.
  }
  return { id, name: read, download, marked };
}
