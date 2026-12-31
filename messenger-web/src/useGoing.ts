// Going where an address leads — opened at, a link or a notification
// pressed, the browser's back and forward — and the address following what
// is open.
import { useEffect, useLayoutEffect, useRef, useState } from "react";

import { addressPath, adminPath, canvasPath, homePath, listPath, readAddress, spotNow, toolsPath, useAddress, useNoticeAddress, type Address, type Spot } from "./address";
import { callMethod } from "./api";
import { focusMessage, hasKeys, standsIn } from "./focusPlaces";
import type { Conversation, View } from "./Frame";
import type { useAdmin } from "./admin/useAdmin";
import { broadcast, useLive } from "./liveBus";
import { useLastPlace, type lastPlace } from "./opensAt";
import { keptPage, type PageState } from "./Pages";
import type { RawChannel } from "./raw";
import { goIn, loadedAnew, staying } from "./phone";
import { askView } from "./list/defaultView";
import { useOwnLinks } from "./useOwnLinks";
import type { useRailTabs } from "./useRailTabs";

/** What the address opened at, until the workspace is read to open it. */
export function useOpening() {
  const at = useRef<Address | null | undefined>(undefined);
  if (at.current === undefined) {
    const read = readAddress(window.location, spotNow());
    at.current = read.kind === "none" ? null : read;
  }
  return at as { current: Address | null };
}

// What asks something over whatever is open.
const asksOver = new Set<Address["kind"]>(["allow", "connect", "shortcut", "section"]);

export function useGoing(o: {
  ready: boolean;
  team: string;
  opening: { current: Address | null };
  channels: RawChannel[];
  tabs: ReturnType<typeof useRailTabs>;
  admin: ReturnType<typeof useAdmin>;
  page: PageState | null;
  setPage: (page: PageState | null) => void;
  current: Conversation | null;
  /** The tab open in it. */
  view: View;
  now: () => Conversation | null;
  placeOf: (id: string) => Conversation | null;
  /** taken: brought there by no doing of the reader's; tab: the one it opens at, not its messages. */
  open: (conversation: Conversation, taken?: boolean, tab?: string) => void;
  goTo: (channel: string, ts: string) => void;
  // The thread to open once its conversation is at the reply.
  thread: (ts: string) => void;
  /** A message gone to from one of a thread's: the thread that stands open gives way, unless it is that one's too. */
  leaves: (from: string, channel: string, ts: string) => void;
  endSearch: () => void;
  // Whether a search's results are shown, and showing again the one this tab had.
  searching: boolean;
  searchAgain: () => boolean;
  /** Opens a conversation where none is yet, the one named if the reader sees it; whether there is one. */
  settle: (id?: string) => boolean;
  /** Where the reader was last. */
  last: () => ReturnType<typeof lastPlace>;
  // Goes by what asks before this hook has run (the tabs).
  go: { current: (address: Address) => void };
}) {
  const { tabs, channels, page, team } = o;
  const { rail } = tabs;
  // An address asking something — an app to be let in, an invitation to be taken — stays the tab's while it is asked.
  const [asking, setAsking] = useState("");
  useLive((event) => {
    if (event.type === "asking_ended") setAsking("");
  });
  // What the reader went to while the workspace was still being read — a new message, a tab, a search, a notification
  // pressed — stands once it is read. Where the messenger was opened at is behind it, a step back.
  const pressed = useRef(false), left = useRef(false), began = useRef(false);
  if (!began.current && (page || rail.frame.tab !== "home" || o.searching || o.admin.part)) pressed.current = true;
  if (pressed.current && o.opening.current) left.current = true;
  // Where an address leads: its conversation, the to-dos, or a message in
  // its conversation (a reply's thread open too); where the reader can't see
  // it, that is said in its place (Unseen.tsx).
  // step says the browser's back or forward leads there, not something pressed in the list beside it; taken, that the
  // reader did nothing for it.
  function go(address: Address, step = false, taken = false) {
    // Home pressed before it is read: it opens at Home.
    if (!o.ready && address.kind === "none") pressed.current = true;
    // What covers the conversation gives way to where the address leads.
    if (!["none", "shortcut", "section", "allow", "connect"].includes(address.kind)) o.endSearch();
    if (address.kind === "admin") return o.admin.show(address.part, address.place);
    if (address.kind !== "none" && address.kind !== "allow" && address.kind !== "connect") o.admin.show("");
    // What asks something over what is open: read again while it asks, the tab's address asks again.
    if ((address.kind === "connect" || address.kind === "allow") && readAddress(window.location, {}).kind === address.kind) setAsking(window.location.pathname + window.location.search);
    if (address.kind === "connect") return (broadcast({ type: "connect_link", link: window.location.href }), void o.settle());
    if (address.kind === "todos") return rail.showTodos();
    if (address.kind === "files") return rail.frame.onFiles();
    // A page comes back over the conversation there was, or the workspace's first.
    if (address.kind === "page") return (rail.atHome(), o.setPage(address.page), void o.settle());
    if (address.kind === "dms") {
      // A channel is none of them: it was behind a new message, there being no one written with yet.
      const at = address.at ? o.placeOf(address.at) : null;
      return rail.showDms(at?.kind === "channel" ? null : at, address.page);
    }
    if (address.kind === "search" && o.searchAgain()) return void o.settle();
    // On a phone, what an address names fills the screen — a conversation, a
    // message, a canvas, a list, a workflow or the apps — its tab's list
    // behind it, a step back.
    if (["conversation", "message", "canvas", "list", "profile"].includes(address.kind) || (address.kind === "tools" && address.open)) goIn();
    // A workflow's link shows what it starts, over what is open — the canvas it was pressed in, if one is.
    if (address.kind === "shortcut") broadcast({ type: "open_workflow", link: address.link, origin: address.origin ?? "", canvas: o.page?.kind === "given" && o.page.view.startsWith("canvas:") ? o.page.view.slice(7) : "" });
    // A shared section's, what adds it, over what is open too.
    if (address.kind === "section") broadcast({ type: "open_shared_section", id: address.id });
    if (address.kind === "allow") broadcast({ type: "allow_app", search: address.search });
    if (address.kind === "tools") {
      // One of them open, the screen goes there and not by way of the tab's list.
      if (address.open) staying(rail.frame.onTools);
      else rail.frame.onTools();
      tabs.tools.show(address.open, address.log);
      return;
    }
    if (address.kind === "canvas" || address.kind === "list") {
      // Their addresses are among the files.
      staying(rail.frame.onFiles);
      if (address.kind === "list" && address.view) askView(address.id, address.view);
      o.setPage({ kind: "given", view: `${address.kind}:${address.id}`, part: address.kind === "canvas" ? address.section : address.item });
      return;
    }
    // The activity alone, until something in it is opened beside it.
    if (address.kind === "activity") return (rail.showList("activity"), void o.settle());
    // Back where a thread was left, its tab is there first.
    const over = address.kind === "message" && address.over && address.over.kind !== "conversation";
    if (over) go(address.over!, step);
    const id = address.kind === "message" || address.kind === "profile" ? (address.channel ?? "") : address.kind === "conversation" ? address.id : "";
    const place = id ? o.placeOf(id) : null;
    if (place) {
      if (!over) rail.hideViews();
      // A conversation's own address is Home's; one the activity's list opens stays beside it.
      if (!over && (step || tabs.dms.on)) rail.atHome();
      o.setPage(null);
      if (address.kind === "message") {
        o.thread(address.thread ?? "");
        if (address.from && !address.thread && place.id === o.now()?.id) o.leaves(address.from, address.channel, address.ts);
        o.goTo(address.channel, address.ts);
        if (!address.beside || !hasKeys()) focusMessage(address.ts, standsIn(address.ts, address.thread));
      } else if (place.id !== o.now()?.id) o.open(place, taken, address.kind === "conversation" && !step ? address.tab : undefined);
      if (address.kind === "profile") broadcast({ type: "open_profile", user: address.user });
      if (address.kind === "conversation" && address.huddle) broadcast({ type: "open_huddle", channel: place.id });
      return;
    }
    if (id && address.kind !== "profile") {
      rail.hideViews();
      if (step || tabs.dms.on) rail.atHome();
      return o.setPage({ kind: "unseen", id, ...(address.kind === "message" && { ts: address.ts, thread: address.thread }) });
    }
    // Over what is open, or where the reader was last.
    o.settle();
    if (address.kind === "profile") broadcast({ type: "open_profile", user: address.user });
  }
  o.go.current = go;
  // A conversation behind what the reader went to. Their direct messages, gone to before any was known, are at the one
  // they were left at.
  const settled = (id?: string) => (tabs.dms.on && !page ? (rail.showDmsLeft(), true) : o.settle(id));
  // With no address, where the reader was last, once there is somewhere to be.
  useLayoutEffect(() => {
    if (!o.ready || channels.length === 0 || o.opening.current || began.current) return;
    const { at, tab } = o.last();
    // On one of those tabs, as their own address opens them, just after.
    if (tab && !pressed.current) return void (o.opening.current = tab === "dms" ? { kind: "dms", at } : { kind: "activity" });
    began.current = settled();
  }, [o.ready, channels]);
  useLastPlace(channels.find((channel) => channel.id === o.current?.id), tabs.activity.on ? "activity" : tabs.dms.on ? "dms" : undefined);
  // The address opened at, once the workspace is read; then the address
  // follows what is open. On a phone loaded anew, it and its list stand as they did.
  const openAt = (over: boolean) => {
    const at = o.opening.current;
    if (!o.ready || channels.length === 0 || !at || asksOver.has(at.kind) !== over) return;
    began.current = true;
    if (pressed.current && !over) {
      o.opening.current = null;
      settled(at.kind === "conversation" ? at.id : at.kind === "message" ? at.channel : undefined);
      return;
    }
    // Opening still while it is gone to: no box takes the keys for it (focusPlaces.ts).
    if (loadedAnew) staying(() => go(at));
    else go(at);
    o.opening.current = null;
  };
  // As it is drawn, so that nothing is pressed in between that it would take away; what is asked over it, once whoever asks is there.
  useLayoutEffect(() => openAt(false), [o.ready, channels]);
  useEffect(() => openAt(true), [o.ready, channels]);
  // One the reader comes to see while it is said that they can't (added to it) opens where that is said, on a phone behind the
  // list they went back to.
  const seeUnseen = (at: Extract<PageState, { kind: "unseen" }>, id: string) =>
    staying(() => go(at.ts ? { kind: "message", channel: id, ts: at.ts, thread: at.thread } : { kind: "conversation", id }, false, true));
  useEffect(() => void (page?.kind === "unseen" && o.placeOf(page.id) && seeUnseen(page, page.id)), [page, channels]);
  // One that goes by another ID since the address was made (renumbered.ts) opens as that one.
  useEffect(() => {
    if (page?.kind !== "unseen") return;
    let alive = true;
    void callMethod("conversations.info", { channel: page.id }).then((answer) => {
      const id = answer.ok ? answer.channel.id : page.id;
      if (alive && id !== page.id && o.placeOf(id)) seeUnseen(page, id);
    });
    return () => void (alive = false);
  }, [page]);
  const kept = keptPage(page);
  const address = () => {
    if (!team) return null;
    if (asking) return asking;
    if (o.admin.part) return adminPath(o.admin.place || team, o.admin.part);
    if (o.searching) return addressPath(team, "search");
    if (tabs.todos.on) return addressPath(team, "todos");
    if (tabs.tools.on) return toolsPath(team, tabs.tools.open);
    if (tabs.activity.on) return addressPath(team, "activity");
    if (page?.kind === "given") return (page.view.startsWith("list:") ? listPath : canvasPath)(team, page.view.slice(page.view.indexOf(":") + 1));
    // The direct messages opened before any was known: once one is beside their list.
    if (tabs.dms.on) return o.current || page ? addressPath(team, "dms") : null;
    if (tabs.files.on) return addressPath(team, "files");
    if (kept) return homePath(team);
    if (page?.kind === "unseen") return addressPath(team, page.id);
    return o.current ? addressPath(team, o.current.id) : null;
  };
  const path = address();
  const beside = path === addressPath(team, "dms") && !kept;
  // An agent's page comes and goes with its work.
  const tab = o.current && path === addressPath(team, o.current.id) && o.view !== "messages" && !o.view.startsWith("agent:") ? o.view : undefined;
  const spot: Spot = { ...(kept && (path === homePath(team) || path === addressPath(team, "dms")) && { page: kept }), ...(beside && o.current && { at: o.current.id }), ...(tab && { tab }) };
  useAddress(path, spot, go, left);
  useNoticeAddress(go);
  useOwnLinks(go);
  return go;
}
