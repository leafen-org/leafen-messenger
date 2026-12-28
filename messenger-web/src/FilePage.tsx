// The page a file's address opens where it wasn't given to whoever opens it
// (fileAsked.ts): it goes on to the file at an address of the reader's own, or
// says there is none they may see. A file a browser only saves is saved, and
// this page stays under it with its name.
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import type { FileAsked } from "./fileAsked";
import { words } from "./words";

// The file this page went on to last in this tab, and when.
const WENT = "leafen:messenger:file-opened";
// How many times it goes on to one, coming here again from it, and within what.
const ROUNDS = 3;
const ROUNDS_MS = 5 * 60_000;

/** Goes on to the file. One that brings this page here again got there too late for the address it was given, or was
 * reloaded where the browser says that of no page: it is gone on to a few times, never round and round. */
function goOn(file: FileAsked, address: string): boolean {
  const [last, times = ""] = (sessionStorage.getItem(WENT) ?? "").split(" ");
  const [came] = performance.getEntriesByType("navigation") as PerformanceNavigationTiming[];
  const again = file.marked && last === file.id && came?.type !== "reload";
  const went = again ? times.split(",").filter((at) => Date.now() - Number(at) < ROUNDS_MS) : [];
  if (went.length >= ROUNDS) return false;
  sessionStorage.setItem(WENT, `${file.id} ${[...went, Date.now()].join(",")}`);
  window.location.replace(address);
  return true;
}

/** The reader's own addresses of a file, to look at and to save, as this page goes on to them; null for one they can't
 * see, undefined where that couldn't be asked. */
async function addressesOf(id: string): Promise<{ url: string; download: string } | null | undefined> {
  const answer = await callMethod("files.addresses", { files: id, window: "true" });
  if (!answer.ok) return undefined;
  const found = answer.files[id];
  return found?.url_private ? { url: found.url_private, download: found.url_private_download ?? found.url_private } : null;
}

export function FilePage({ file }: { file: FileAsked }) {
  const t = words();
  const [saves, setSaves] = useState("");
  const [why, setWhy] = useState<"" | "fileGone" | "filesFailed">("");
  useEffect(() => {
    document.title = file.name;
    let shown = 0;
    void addressesOf(file.id).then((found) => {
      if (!found) return setWhy(found === null ? "fileGone" : "filesFailed");
      const went = goOn(file, file.download ? found.download : found.url);
      // Still here after a while, the file was saved.
      shown = window.setTimeout(() => setSaves(found.download), went ? 1500 : 0);
    });
    return () => window.clearTimeout(shown);
  }, [file]);
  // The address it was given opens for a moment alone: pressed later, another is asked for.
  const save = () => void addressesOf(file.id).then((found) => (found ? window.location.assign(found.download) : setWhy(found === null ? "fileGone" : "filesFailed")));
  if (!why && !saves) return null;
  return (
    <main className="m-factor-wall">
      <div>
        <h1>{why ? t(why) : file.name}</h1>
        {saves && !why && <span><a className="m-outline" href={saves} download={file.name} onClick={(event) => (event.preventDefault(), save())}>{t("download")}</a></span>}
      </div>
    </main>
  );
}
