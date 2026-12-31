// The rail's tabs as one: Home, DMs, Activity, Files, To-dos and Agents and
// tools — which is on, what stands in the sidebar's place and how wide, the
// badges, and moving between them (Home comes back to where it was before
// To-dos came on). The toast says something for a while (a reminder set: with
// the way to the to-dos).
import { useEffect, useRef, useState, type ReactNode } from "react";

import { whyWords } from "./FailedLine";
import { keep, kept, keptJSON } from "./kept";
import { useLive } from "./liveBus";
import type { useActivityTab } from "./ActivityTab";
import type { useDmsTab } from "./DmsTab";
import type { useFilesTab } from "./FilesTab";
import type { Conversation } from "./Frame";
import { backAtList, goToList, staying } from "./phone";
import type { RailTab } from "./Rail";
import type { useTodosTab } from "./TodosTab";
import { keptPage, type PageState } from "./Pages";
import type { useWorkflowsTab } from "./workflow/WorkflowsTab";
import type { SectionNotice } from "./useSections";
import type { Todo } from "./useTodos";
import type { Words } from "./words";

/** What other parts say to the reader at the corner: something asked of the
 * server that it refused, or that couldn't be done (act.ts), a VIP put on or
 * taken off. */
export function useTold(t: Words, names: Record<string, string>, say: Say, failed: (text: string, again?: () => void) => void) {
  useLive((event) => {
    if (event.type === "vip_changed" && typeof event.user === "string") say(t(event.on ? "vipAddedToast" : "vipRemovedToast", { name: names[event.user] ?? String(event.name ?? event.user) }));
    const more: ToastMore = typeof event.undo === "function" ? { undo: event.undo as () => void } : { gone: event.gone === true, erased: event.erased === true };
    if (event.type === "done") say(String(event.words), event.todo === true, event.todo === true, more);
    if (event.type === "refused") failed(typeof event.words === "string" ? event.words : whyWords(t, String(event.why ?? "network"), String(event.detail ?? "")),
      typeof event.again === "function" ? (event.again as () => void) : undefined);
  });
}

// What else the corner's words come with: a way to take back what was
// done ("실행 취소"), the notice gone with it; the eraser of a to-do cleared in
// place of the check. What is gone for good says so in a notice at the window's
// top corner, with a bin. What was kept for later has its mark, and the way to
// what is kept. What couldn't be done may be tried again. What the reader has
// to go on from elsewhere stays until they close it, with the way there where
// they may (stays).
export type ToastMore = { undo?: () => void; again?: () => void; erased?: boolean; gone?: boolean; saved?: boolean; stays?: { words: string; address: string } | true };
/** Says something at the corner: view, with the way to the to-dos; done, a
 * to-do's, marked as what was done rather than what is to come. */
export type Say = (text: string, view?: boolean, done?: boolean, more?: ToastMore) => void;
// What the corner says: its words, and what it offers beside them; the
// sidebar's own (of) — what moved, was deleted or muted — under a title or bold.
export type Shown = { text: ReactNode; title?: string; bold?: boolean; view?: boolean; done?: boolean; failed?: boolean; of?: "sidebar" } & ToastMore;

export function useToast() {
  const [toast, setToast] = useState<Shown | null>(null);
  const timer = useRef(0);
  const show = (next: Shown, lasts = 6000) => {
    setToast(next);
    window.clearTimeout(timer.current);
    if (!next.stays) timer.current = window.setTimeout(() => setToast(null), lasts);
  };
  return {
    toast,
    say: ((text, view = false, done = false, more = {}) => show({ text, view, done, ...more })) as Say,
    // What couldn't be done, with no mark of something done.
    sayFailed: (text: string, again?: () => void) => show({ text, failed: true, again }),
    // The sidebar's, or its own taken away.
    tell: (next: SectionNotice | null) => (next ? show({ ...next, of: "sidebar" }, 8000) : setToast((now) => (now?.of ? null : now))),
    clear: () => setToast(null),
  };
}

/** Says of a message that it was kept for later or made a to-do — one kept moved there —, or that its to-do is done or gone. */
export const sayKept = (t: Words, say: Say, what: "added" | "moved" | "done" | "cleared" | "saved") =>
  what === "saved" ? say(t("savedAdded"), false, false, { saved: true })
  : what === "cleared" ? say(t("todoCleared"), false, false, { erased: true })
  : say(t(({ added: "todoAdded", moved: "todoMoved", done: "todoMarkedDone" } as const)[what]), true, true);

// Where Home and the DMs were left, to come back to: kept in this browser, so a reload comes back there too.
const HOME_AT = "home-at";
const DMS_AT = "dms-at";

export function useRail(o: {
  dms: ReturnType<typeof useDmsTab>;
  activity: ReturnType<typeof useActivityTab>;
  files: ReturnType<typeof useFilesTab>;
  todos: ReturnType<typeof useTodosTab>;
  tools: ReturnType<typeof useWorkflowsTab>;
  todoList: Todo[];
  current: () => Conversation | null;
  open: (conversation: Conversation) => void;
  placeOf: (id: string) => Conversation | null;
  // Whether the conversations are read.
  read: boolean;
  // The page in the conversation's place, and putting one there.
  page: PageState | null;
  setPage: (page: PageState | null) => void;
  // The thread open beside the conversation, and having the one there was again, or none.
  thread: { at: () => string | undefined; again: (ts?: string) => void };
  // What covers the whole client gives way to the tab pressed.
  uncover: () => void;
  // Opens the general channel, where none is open yet: the messenger was
  // opened at a page of its own (the to-dos, the admin pages).
  openSome: () => void;
  // What is beside a list over the whole width closes (useSplit.ts).
  alone: () => void;
  // The direct message with the newest word in it.
  newest: () => Conversation | null;
}) {
  const { dms, activity, files, todos, tools } = o;
  const tab: RailTab = todos.on ? "todos" : tools.on ? "tools" : files.on ? "files" : activity.on ? "activity" : dms.on ? "dms" : "home";
  const clearPage = () => o.setPage(null);
  // Where Home was when another tab came on: its conversation, the thread
  // beside it and the page over it — nothing yet as the messenger opens at
  // that tab.
  const leaveHome = () => {
    if (tab === "home" && (o.current() || o.page)) keep(HOME_AT, JSON.stringify({ at: o.current()?.id, thread: o.thread.at(), page: keptPage(o.page) }));
  };
  // To-dos, Files or the tools: its list in the sidebar's place, its own view beside.
  const views = { todos, files, tools };
  const hideViews = () => Object.values(views).forEach((view) => view.hide());
  // A tab shows its list, on a phone too: what it opens beside it by itself stays behind.
  const showView = (tab: keyof typeof views) => {
    goToList();
    leaveHome();
    dms.hide();
    activity.hide();
    clearPage();
    hideViews();
    staying(() => views[tab].show());
  };
  const showTodos = () => showView("todos");
  // A canvas or a list opens beside the list that led to it (beside: the
  // activity's, a search's), over a tab of its own, and from a conversation
  // among the Files, where its address leads too; one just made always there
  // (amongFiles). Deleted there, the reader goes back to where they were.
  const madeAway = useRef(false);
  const toGiven = (amongFiles?: boolean, beside?: boolean) => {
    const goes = amongFiles || (!beside && (tab === "home" || tab === "dms"));
    madeAway.current = Boolean(goes) && !files.on;
    if (goes) showView("files");
    else if (!files.on) hideViews();
  };
  // The canvas or the list open among the files stays with them.
  const leave = () => {
    o.uncover();
    if (files.on) clearPage();
    hideViews();
  };
  // DMs: its list in the sidebar's place, beside it the conversation it was
  // left at — across visits —, else the newest, or a new message before any.
  const showDms = (at: Conversation | null, page?: PageState) => {
    goToList();
    leaveHome();
    leave();
    activity.hide();
    dms.show();
    staying(() => {
      if (at && at.id !== o.current()?.id) o.open(at);
      if (page || at) o.setPage(page ?? null);
      // Which there are isn't known yet: once it is, they are shown again (useGoing.ts).
      else if (!o.read) return;
      else if (!o.current() || o.current()?.kind === "channel") o.setPage({ kind: "compose" });
    });
  };
  const showDmsLeft = () => {
    const left = kept(DMS_AT);
    showDms((left ? o.placeOf(left) : null) ?? o.newest());
  };
  // The activity over the whole width, alone until something in it is opened beside.
  const showList = (tab: "dms" | "activity") => {
    if (tab === "dms") return dms.on ? (goToList(), leave()) : showDmsLeft();
    goToList();
    leaveHome();
    leave();
    dms.hide();
    activity.show();
    clearPage();
    o.alone();
  };
  useEffect(() => {
    const at = o.current();
    if (dms.on && at && at.kind !== "channel" && !o.page) keep(DMS_AT, at.id);
  }, [dms.on, o.current()?.id, o.page]);
  // A tab asked for from elsewhere (a "/" line: all your DMs, mentions, files, apps).
  useLive((event) => {
    if (event.type === "given_gone" && madeAway.current) (madeAway.current = false), showHome();
    if (event.type !== "open_rail") return;
    // going: what is opened there comes next, in place of where Home was.
    if (event.tab === "home") event.going ? (leave(), atHome(), clearPage()) : showHome();
    else if (event.tab === "dms" || event.tab === "activity") showList(event.tab);
    else if (event.tab === "files" || event.tab === "tools") showView(event.tab);
  });
  // Home's own list in the sidebar's place, whatever is beside it.
  const atHome = () => {
    hideViews();
    dms.hide();
    activity.hide();
    keep(HOME_AT, null);
  };
  // A conversation gone to by its name (⌘K) is Home's; one's direct messages stay beside their list.
  const homeFor = (kind: string) => {
    if (kind === "channel" || (!dms.on && (kind === "person" || kind === "dm" || kind === "group"))) atHome();
  };
  // A page gone to by its name is Home's too; a new message is written beside the list there is — one's direct messages,
  // the activity —, and in the place of a tab that has a view of its own.
  const showPage = (page: PageState) => {
    if (page.kind === "compose") hideViews();
    else atHome();
    o.setPage(page);
  };
  // The thread Home was left with, or none, once its conversation is there again; where one thing shows at a time, its list is.
  const [again, setAgain] = useState<{ at: string; thread?: string } | null>(null);
  const here = o.current()?.id;
  useEffect(() => {
    if (!again || again.at !== here) return;
    setAgain(null);
    if (!backAtList()) o.thread.again(again.thread);
  }, [again, here]);
  const showHome = () => {
    const back = tab === "home" ? null : keptJSON<{ at?: string; thread?: string; page?: PageState } | null>(HOME_AT, null);
    const at = back?.at ? o.placeOf(back.at) : null;
    goToList();
    leave();
    atHome();
    staying(() => {
      if (at && at.id !== o.current()?.id) o.open(at);
      else if (!o.current()) o.openSome();
      if (back) o.setPage(back.page ?? null);
      setAgain(at ? { at: at.id, thread: back?.thread } : null);
    });
  };
  const due = o.todoList.filter((one) => !one.done && one.due && one.due * 1000 <= Date.now()).length;
  // What the frame takes of the rail.
  const frame = {
    tab,
    onTodos: showTodos,
    onHome: showHome,
    onDms: () => showList("dms"),
    onActivity: () => showList("activity"),
    onFiles: () => showView("files"),
    onTools: () => showView("tools"),
    badges: { activity: activity.unread, todos: due },
    list: todos.list ?? tools.list ?? files.list ?? activity.list ?? dms.list,
    listWidth: dms.on ? 520 : files.on || tools.on ? ("sidebar" as const) : todos.width,
    onListWidth: todos.setWidth,
    onCloseView: todos.on ? todos.close : undefined,
    listAlone: todos.alone,
  };
  return { showTodos, showDms, showDmsLeft, showList, showView, showHome, homeFor, showPage, atHome, hideViews, toGiven, frame };
}
