// What menus anywhere on the screen ask to open, opened by the App: a new
// message or channel, a place of late, another day, the search at some
// words.
import { useRef } from "react";

import type { Address } from "./address";
import { standsIn, toDay, type Day } from "./dayJump";
import type { Conversation } from "./Frame";
import { useLive } from "./liveBus";
import type { PageState } from "./Pages";
import type { Recent } from "./QuickSearch";
import type { useHistory } from "./useHistory";

export function useOpeners(o: {
  current: () => Conversation | null;
  history: ReturnType<typeof useHistory>;
  placeOf: (id: string) => Conversation | null;
  open: (conversation: Conversation) => void;
  setPage: (page: PageState) => void;
  newChannel: () => void;
  shortcuts: () => void;
  search: (words: string) => void;
  goTo: (channel: string, ts: string, day?: boolean) => void;
  go: (address: Address) => void;
}) {
  const latest = useRef(o);
  latest.current = o;
  // A conversation just made or joined opens once this page knows of it (its
  // event may come after the answer that made it), unless another was opened
  // meanwhile.
  const openKnown = (channel: string, from = o.current()?.id, tries = 50) => {
    const now = latest.current;
    const conversation = now.placeOf(channel);
    if (conversation) return now.open(conversation);
    if (now.current()?.id !== from) return;
    if (tries > 0) window.setTimeout(() => openKnown(channel, from, tries - 1), 100);
    // Not heard of still: one the reader can't see.
    else now.go({ kind: "conversation", id: channel });
  };
  // The open conversation at another day; the split view brings its own there (SplitPane.tsx), and one shown nowhere,
  // whose details are open over another, opens at it.
  const openDay = (channel: string, day: Day) => {
    const from = latest.current.current()?.id, here = from === channel;
    if (!here && standsIn(".m-split-conversation", channel)) return;
    return toDay(channel, day, {
      within: ".m-view",
      stays: () => latest.current.current()?.id === from,
      newest: () => (here ? latest.current.history.newest(channel) : openKnown(channel)),
      go: (ts, under) => (here ? latest.current.goTo(channel, ts, under) : latest.current.go({ kind: "message", channel, ts })),
    });
  };
  useLive((event) => {
    if (event.type === "open_compose") o.setPage({ kind: "compose" });
    else if (event.type === "open_saved") o.setPage({ kind: "saved" });
    else if (event.type === "open_scheduled") o.go({ kind: "page", page: { kind: "outbox", tab: "scheduled" } });
    else if (event.type === "open_sessions") o.setPage({ kind: "sessions", ...(event.kind === "code" ? { only: "code" } : {}) });
    else if (event.type === "new_channel") o.newChannel();
    else if (event.type === "open_shortcuts") o.shortcuts();
    else if (event.type === "open_directory") o.setPage({ kind: "directory", tab: event.tab === "channels" || event.tab === "outside" ? event.tab : "people" });
    else if (event.type === "open_day") void openDay(String(event.channel), event.day as Day);
    else if (event.type === "open_search") o.search(String(event.words ?? ""));
    else if (event.type === "open_message") {
      if (!event.ts) return openKnown(String(event.channel));
      o.go({ kind: "message", channel: String(event.channel), ts: String(event.ts), thread: String(event.thread ?? "") || undefined });
    } else if (event.type === "open_recent") {
      const place = event.place as Recent;
      if (place.kind === "page") return o.setPage(place.page === "directory" ? { kind: "directory", tab: "people" } : { kind: place.page });
      const conversation = o.placeOf(place.id);
      if (conversation) o.open(conversation);
    }
  });
}
