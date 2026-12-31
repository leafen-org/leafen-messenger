// Files' addresses are signed for some hours; a tab left open for the day
// asks for them anew before they run out, so a picture never breaks and a
// download never fails for being old.
import { useEffect, useMemo, useState } from "react";

import { callMethod } from "./api";
import { addressed, staysChanged, type Stays } from "./fileStays";
import { listen, useLive } from "./liveBus";
import type { ShownFile } from "./MessageFiles";

type Addresses = { url: string; download: string; stays?: Stays; still?: string; changes: number };
// The newest addresses known, by the file's ID, whichever screen asked.
const known = new Map<string, Addresses>();
const listeners = new Set<() => void>();

// How many times a workspace changed what stays of its files (fileStays.ts): each file shown since is asked for anew,
// once, however long the address it was read with lasts.
let changes = 0;
listen((event) => void (staysChanged(event) && changes++));
const behind = (file: ShownFile) => changes > 0 && (known.get(file.id)?.changes ?? 0) < changes;

// How long before an address ends another is asked for, and how long a file
// asked about isn't asked about again (one no longer the reader's to see).
export const EARLY = 10 * 60 * 1000;
const asked = new Map<string, number>();
// …and after which change each was asked about.
const askedAfter = new Map<string, number>();
const waits = (file: ShownFile) => behind(file) && askedAfter.get(file.id) !== changes;

/** When a signed address stops opening its file (Infinity for never). */
export function ends(address: string): number {
  const exp = Number(new URL(address, window.location.href).searchParams.get("exp"));
  return exp ? exp * 1000 : Infinity;
}

async function renew(ids: string[]) {
  const since = changes;
  for (let from = 0; from < ids.length; from += 100) {
    const answer = await callMethod("files.addresses", { files: ids.slice(from, from + 100).join(",") });
    if (!answer.ok) return false;
    for (const [id, raw] of Object.entries(answer.files)) {
      if (raw.url_private) known.set(id, { ...addressed(raw.url_private, raw.url_private_download ?? raw.url_private), still: raw.thumb_video, changes: since });
    }
  }
  for (const heard of listeners) heard();
  return true;
}

/** Files with addresses that open them now and for a while. */
export function useFresh(files: ShownFile[]): ShownFile[] {
  const [turn, setTurn] = useState(0);
  useEffect(() => {
    const heard = () => setTurn((n) => n + 1);
    listeners.add(heard);
    return () => void listeners.delete(heard);
  }, []);
  const fresh = useMemo(
    () =>
      files.map((file) => {
        const newer = known.get(file.id);
        if (!newer || !file.url || newer.url === file.url || ends(newer.url) < ends(file.url) || (behind(file) && ends(newer.url) === ends(file.url))) return file;
        return { ...file, url: newer.url, download: newer.download, stays: newer.stays, clip: file.clip && { ...file.clip, still: newer.still ?? file.clip.still },
          ...(file.still && newer.still ? { still: newer.still } : {}) };
      }),
    [files, turn],
  );
  useLive((event) => {
    if (staysChanged(event)) setTurn((n) => n + 1);
  });
  useEffect(() => {
    const aging = fresh.filter((file) => file.url && Number.isFinite(ends(file.url)));
    if (aging.length === 0) return;
    const soonest = Math.min(...aging.map((file) => ends(file.url)));
    let timer = 0;
    const ask = () => {
      const now = Date.now();
      const old = aging.filter((file) => waits(file) || (ends(file.url) - EARLY <= now && (asked.get(file.id) ?? 0) < now - EARLY / 2)).map((file) => file.id);
      for (const id of old) (asked.set(id, now), askedAfter.set(id, changes));
      // Asking failed: those are asked again half a minute on, not left as
      // asked until their addresses end.
      if (old.length > 0) void renew(old).then((went) => !went && (old.forEach((id) => (asked.delete(id), askedAfter.delete(id))), (timer = window.setTimeout(ask, 30_000))));
    };
    // A long wait is cut short by a computer's sleep: looked at again each
    // time the tab is in front, too.
    timer = window.setTimeout(ask, aging.some(waits) ? 0 : Math.min(Math.max(soonest - EARLY - Date.now(), 0), 2 ** 31 - 1));
    document.addEventListener("visibilitychange", ask);
    return () => {
      window.clearTimeout(timer);
      document.removeEventListener("visibilitychange", ask);
    };
  }, [fresh]);
  return fresh;
}
