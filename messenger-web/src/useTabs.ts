// A conversation's tabs beside its messages — its canvases, lists and files
// of its own that the reader may open, and whether it has files — read as it
// opens and kept by the live line (conversations.tabs.list,
// conversation_tabs_changed, file_change).
import { useCallback, useEffect, useState } from "react";

import { callMethod } from "./api";
import { useLive } from "./liveBus";
import { linkTarget } from "./mrkdwn";
import type { ConversationTab } from "./tabsWire.generated";

export type Tab = { id: string; type: "canvas" | "list" | "file"; label: string; file: string; title: string; empty: boolean; postsUpdates: boolean };
/** A folder's tab: the folder, and its name ("" for one without). */
export type FolderTab = { id: string; folder: string; title: string };
/** A link's tab: its address, what whoever put it there calls it ("" for its reader's own name of it, linkNamed.ts), and its
 * site's icon. */
export type LinkTab = { id: string; link: string; label: string; icon: string };
/** A conversation's own tab — its pins, files and links, workflows — as its
 * tab manager left it: shown or hidden on purpose, or (hidden undefined)
 * shown once it holds something. */
export type BuiltIn = { id: string; type: "pins" | "files" | "workflows"; hidden?: boolean };
export const BUILT_IN: BuiltIn["type"][] = ["pins", "workflows", "files"];
type RawTab = ConversationTab;
const builtIn = (raw: RawTab): raw is RawTab & { type: BuiltIn["type"] } => (BUILT_IN as string[]).includes(raw.type);

const fromRaw = (raw: RawTab & { type: Tab["type"] }): Tab => ({
  id: raw.id,
  type: raw.type,
  label: raw.label ?? "",
  file: raw.data?.file_id ?? "",
  title: raw.data?.title ?? "",
  empty: raw.data?.is_empty === true,
  postsUpdates: raw.post_updates !== false,
});

type Known = { channel: string; tabs: Tab[]; folders: FolderTab[]; links: LinkTab[]; builtIns: BuiltIn[]; order: string[]; ordered: boolean; own: string; hasFiles: boolean };
const NONE: Known = { channel: "", tabs: [], folders: [], links: [], builtIns: [], order: [], ordered: false, own: "", hasFiles: false };

/** A channel's tabs as their reader (me, their ID where the screen knows it) is told of them. */
export function useTabs(channel: string, me = "") {
  const [known, setKnown] = useState<Known>(NONE);
  const load = useCallback(async () => {
    const answer = await callMethod("conversations.tabs.list", { channel, folders: "true", links: "true" });
    if (!answer.ok) return false;
    const raws = answer.tabs ?? [];
    setKnown({
      channel,
      tabs: raws.filter((raw): raw is RawTab & { type: Tab["type"] } => raw.type === "canvas" || raw.type === "list" || raw.type === "file").map(fromRaw),
      folders: raws.filter((raw) => raw.type === "folder").map((raw) => ({ id: raw.id, folder: raw.data?.folder_id ?? "", title: raw.data?.title ?? "" })),
      // Another organization's server answers for a channel it keeps: an address no link may open is none (linkTarget).
      links: raws.flatMap((raw) => {
        const link = raw.type === "link" ? linkTarget(raw.data?.link ?? "") : "";
        return link ? [{ id: raw.id, link, label: raw.label ?? "", icon: raw.data?.icon ?? "" }] : [];
      }),
      builtIns: raws.filter(builtIn).map((raw) => ({ id: raw.id, type: raw.type, hidden: raw.is_hidden })),
      // Every kept tab's ID in its order, a built-in one's too.
      order: raws.map((raw) => raw.id),
      // An older server of a shared channel doesn't say it.
      ordered: answer.is_ordered === true,
      own: answer.canvas?.file_id ?? "",
      hasFiles: answer.has_files === true,
    });
    return true;
  }, [channel]);
  useEffect(() => {
    let alive = true;
    let again = 0;
    const read = () =>
      void load().then((went) => {
        if (!went && alive) again = window.setTimeout(read, 3000);
      });
    read();
    return () => {
      alive = false;
      window.clearTimeout(again);
    };
  }, [load]);
  useLive((event) => {
    // What comes is told as it comes; only what goes is asked about. A pin or
    // a file that brings its tab is read again: it stands where it came.
    if (event.type === "message" && event.channel === channel && event.files) {
      setKnown((now) => (now.hasFiles ? now : { ...now, hasFiles: true }));
      if (!known.builtIns.some((one) => one.type === "files")) void load();
    } else if (event.type === "pin_added" && event.channel_id === channel && !known.builtIns.some((one) => one.type === "pins")) void load();
    else if (event.type === "conversation_tabs_changed" && event.channel === channel) void load();
    // What they may open goes by the other channels they are in, or read, too.
    else if (/^(channel_left|group_left|channel_converted_to_p(rivate|ublic)|channel_deleted|group_deleted)$/.test(event.type) || (event.type === "member_joined_channel" && me && event.user === me)) void load();
    else if (event.type === "file_deleted" || (event.type === "message" && event.subtype === "message_deleted" && event.channel === channel)) {
      if (known.hasFiles || known.tabs.some((tab) => tab.file === event.file_id)) void load();
    } else if (event.type === "file_change") {
      const file = event.file as { id?: string; title?: string } | undefined;
      if (file?.title !== undefined) setKnown((now) => ({ ...now, tabs: now.tabs.map((tab) => (tab.file === file.id ? { ...tab, title: file.title ?? "", empty: false } : tab)) }));
    }
  });
  const { channel: of, ...told } = known, here = of === channel;
  return { ...(here ? told : NONE), known: here, load };
}
