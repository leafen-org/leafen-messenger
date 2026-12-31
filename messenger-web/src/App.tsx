import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";

import { Boxes, BoxFaultSaid } from "@leafen/shared-web/boxFault";
import { acted, sayAloud } from "./act";
import { ToldAloud } from "./SaidAloud";
import { callMethod } from "./api";
import { whyWords } from "./FailedLine";
import { focusBox, focusOpened, lightMessage } from "./focusPlaces";
import { threadOf } from "./messageLinks";
import { Frame, type Conversation, type Person, type View } from "./Frame";
import { onLiveEvent, useThreadMarks } from "./events";
import { messageActions, type Change, type InPlace } from "./messageActions";
import type { LiveEvent } from "./live";
import { openedAgain, useAboutDrawn } from "./channelDrawn";
import { channelMaking } from "./channelMaking";
import { useAdmin } from "./admin/useAdmin";
import { AppsHere } from "./kit/AppsHere";
import { useOffers } from "./kit/useOffers";
import { OwnEmoji } from "./OwnEmoji";
import { ConversationWindows } from "./ConversationWindows";
import { RoleChanged } from "./RoleChanged";
import { RecentMatches, useSearch } from "./useSearch";
import { useSearchHere } from "./search/useSearchHere";
import { useJump } from "./tabPlace";
import { adminWord, pageWord, useTabTitle } from "./useTabTitle";
import { PeopleHere, useCalledAs, usePeople } from "./usePeople";
import { useProfile } from "./useProfile";
import { useCaughtUp } from "./useCaughtUp";
import { useLiveLine } from "./useLiveLine";
import { levelHere, useNotifyPrefs } from "./useNotifyPrefs";
import { sayKept, useTold, useToast } from "./useRail";
import { LinkGuard } from "./LinkGuard";
import { useRailTabs } from "./useRailTabs";
import { useGoing, useOpening } from "./useGoing";
import { backAtList, goIn, goToList, inItsPlace, staying } from "./phone";
import { useReading } from "./useReading";
import { useReadStart } from "./useReadStart";
import { useRedone } from "./useRedone";
import { useAllRead } from "./AllRead";
import { Page, type PageState } from "./Pages";
import { placeSeen, sidebarOf } from "./sidebar";
import { Start, Unmade } from "./Start";
import { useGivenFiles } from "./useGivenFiles";
import { useLeftSends } from "./leftSends";
import { useDrafts } from "./useDrafts";
import { useHistory } from "./useHistory";
import { useMessageChange } from "./useMessageChange";
import { Notice } from "./Notice";
import { useMarks } from "./useMarks";
import { useMembers } from "./useMembers";
import { useNamedPlaces } from "./useNamedPlaces";
import { useSending } from "./useSending";
import { useForward } from "./Forward";
import { useScheduledEdit } from "./useScheduledEdit";
import { ShortcutsPane } from "./ShortcutsPane";
import { useSteadyActions } from "./steadyActions";
import { useAppShortcuts } from "./useAppShortcuts";
import { useWarmPages } from "./warmPages";
import { useWorkspace } from "./useWorkspace";
import { ServerBand, useServerBand } from "./ServerBand";
import { asItStands, firstPlace, lastPlace, useRecentPlaces, wayOn } from "./opensAt";
import { QuickBox } from "./QuickBox";
import { quickGoer } from "./quickGoer";
import { closeBeside } from "./paneKeys";
import { landing } from "./landing";
import { useOpeners } from "./useOpeners";
import { threadElsewhere, useGivesWay, useThreadOpen } from "./useThreadOpen";
import { useThreadsWait } from "./useThreadsWait";
import { threadSeen } from "./unreadMarks";
import { useUnsend } from "./Unsend";
import { useUsergroupPane } from "./useUsergroupPane";
import { useSections } from "./useSections";
import { teamHere, type Address } from "./address";
import { ReminderNew } from "./ReminderNew";
import { reminderWords, useTodos } from "./useTodos";
import { loadEmojiNames } from "./emoji";
import { shownOf, type RawMessage, type Thread } from "./raw";
import { drawnBy, useRenumbered } from "./renumbered";
import { words } from "./words";
import { useAccountLanguage } from "./useAccountLanguage";
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { Invites } from "./InviteDialog";
import { orgShown, usePlaceView } from "./usePlaceView";
import { askedAgain, useBesidePane, useTurn } from "./besidePane";
import { usePaneAgain } from "./usePaneAgain";
import { useSignedIn } from "./useSignedIn";
import { useSplit } from "./useSplit";
import { useSplitView } from "./splitView";
import { useSlash } from "./useSlash";
import { Runs } from "./workflow/Runs";
import { knowOutside } from "./askShare";
import { copiers } from "./copy";

// The messenger's screen: who is signed in (auth.test) and their workspace
// (team.info) — or, on a server with none yet, the screen that makes one —
// then the frame with the workspace's channels, people and messages, kept
// current by the live line.
export function App() {
  // The person's chosen language, followed as it changes (signing in as
  // another loads the page anew — main.tsx).
  const [userId] = useState(() => loadSession()?.user.id ?? "");
  const language = useAccountLanguage(userId);
  // The emoji's names in the screen's language, where it has them.
  useEffect(() => void loadEmojiNames(language), [language]);
  const t = useMemo(() => words(language), [language]);
  const [me, setMe] = useState<Person | null>(null);
  const opening = useOpening();
  const goRef = useRef<(address: Address) => void>(() => undefined);
  // A reply's thread to open once its conversation is at it (a message's link).
  const pendingThread = useRef("");
  // The tab the conversation an address names opens at, if not its messages.
  const pendingTab = useRef<{ id?: string; tab?: string }>({});
  // The workspace; once read, the rest is read and the screen opens where
  // the address says, else where the reader was last (useGoing.ts).
  const ws = useWorkspace({
    language,
    onRead: () => {
      void loadSaved();
      void sends.run();
      void drafts.load();
      void todos.load();
      void loadScheduled(true);
    },
  });
  const { phase, setPhase, workspace, teamID, channels, channelsRef, names, gone, unread, mentioned, counts, refresh } = ws;
  // The workspace the sidebar keeps to ("" for all), kept on this device across reloads.
  const places = usePlaceView(ws.places);
  const owner = orgShown(workspace, ws.org, ws.places.length);
  const placeView = places.view;
  const loadWorkspace = ws.load;
  // The server's standing (moved, paused, a standby), followed from here.
  const serverBand = useServerBand();
  const [current, setCurrent] = useState<Conversation | null>(null);
  const threads = useRedone<Thread | null>(null);
  const { now: thread, set: setThread } = threads;
  // What a list over the whole width opened beside it.
  const split = useSplit(current?.id);
  const [making, setMaking] = useState(false);
  const [view, setView] = useState<View>("messages");
  // A page in place of the conversation.
  const [page, showPage] = useState<PageState | null>(null);
  // What covers the whole client — the admin pages, a search's results —
  // gives way to anything else that is opened.
  const uncover = useRef(() => {});
  const setPage = useCallback((next: PageState | null) => {
    uncover.current();
    if (next) (goIn(), split.show());
    showPage(next);
  }, []);
  // What an earlier page left on its way, shown and sent from here.
  const sends = useLeftSends();
  const drafts = useDrafts(sends);
  // The reader's sidebar sections, read again when the server says so.
  const { toast, say, sayFailed, tell, clear: clearToast } = useToast();
  const sections = useSections(phase === "ready", tell);
  const sectionsRef = useRef(sections.load);
  sectionsRef.current = sections.load;
  const activityRef = useRef<{ onEvent: (event: LiveEvent) => void; load: () => void } | null>(null);
  const prefsRef = useRef<(event: LiveEvent) => void>(() => undefined);
  const notify = useNotifyPrefs();
  const todos = useTodos();
  useTold(t, names, say, sayFailed);
  const reading = useReading({ counts, setRead: refresh.read });
  // A message to bring into view as its conversation opens (or now, when
  // it is open), numbered so going to it again goes again.
  const { jump, setJump, pendingJump } = useJump();
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  // ⌘K's box over the top bar.
  const [quick, setQuick] = useState(false);
  const [quickStart, setQuickStart] = useState<string | null>(null);
  const threadsWait = useThreadsWait();
  // ⌘Z: the reader's last message sent here unsent, its words back in the box.
  const unsender = useUnsend({
    t, me, language, names,
    open: () => currentRef.current?.id,
    failed: (why) => sayFailed(whyWords(t, why)),
    removed: (ts) => change(ts, () => null),
    putBack: (channel, text, blocks, files) => void drafts.save(channel, "", text, blocks, true, files),
  });
  const openBefore = useRecentPlaces(current, page);
  const [details, setDetails] = useState<"about" | "members" | "apps" | "automation" | "tabs" | "settings" | null>(null);
  const [namingGroup, setNamingGroup] = useState(false);
  useAboutDrawn(refresh.patch, setCurrent);
  const currentRef = useRef<Conversation | null>(null);
  currentRef.current = current;
  const threadRef = useRef<Thread | null>(null);
  threadRef.current = thread;

  const shown = useCallback((raw: RawMessage) => shownOf(raw, names), [names]);

  const openID = useCallback(() => currentRef.current?.id, []);
  const history = useHistory(shown, openID);
  useWarmPages({ ready: phase === "ready", channels, unread, shown, openID });
  const allRead = useAllRead(t, () => say(t("allReadDone"), false, false, { undo: reading.all() }));
  const readStart = useReadStart({ history, raw: (id) => channels.find((one) => one.id === id), waiting: (id) => unread[id] ?? 0, openID, setJump, ...reading });
  const marks = useMarks(shown, openID);
  const { change, putBack } = useMessageChange(history.change, threads.change, marks);
  const { pinned, saved, savedTotal, savedRead, scheduledAll, scheduledIn, loadPins, loadScheduled, loadSaved } = marks;

  // What the live line missed, before it was up and while it was down.
  const caughtUp = useCaughtUp({
    current: currentRef,
    thread: threadRef,
    readThread: ({ parent }) => void openThread(parent.ts, "", true),
    messages: history.catchUp, pins: loadPins, workspace: loadWorkspace, counts: ws.recount, saved: loadSaved, sections: sections.load, drafts: drafts.load, todos: todos.load,
    activity: () => activityRef.current?.load(),
  });

  useRenumbered(refresh.patch, setCurrent, drafts.move, caughtUp.all);
  useSignedIn({ setMe, setPhase, loadWorkspace });

  // The open conversation's messages, oldest first, read up to its newest —
  // asked for before anything else of it: a browser has six requests out at a
  // time, and what stands around the messages would take them all.
  const drawn = useRef("");
  useLayoutEffect(() => {
    // The one that was open, by another ID now, has its thread and tab stay (renumbered.ts).
    const other = drawn.current !== (drawn.current = current ? drawnBy(current.id) : "");
    if (!current) return;
    let alive = true;
    if (other) {
      setThread(null);
      setView((pendingTab.current.id === current.id && (pendingTab.current.tab as View)) || "messages");
    }
    pendingTab.current = {};
    reading.opened(current.id);
    const at = pendingJump.current;
    pendingJump.current = "";
    // Where the tab was read at last (tabPlace.ts) isn't asked for by the reader: gone, nothing is said of it.
    const asked = !(jump?.top && jump.ts === at);
    if (at) void history.around(current.id, at).then((found) => void (alive && landed(at, found, asked)));
    else void readStart.open(current.id);
    void loadPins(current.id);
    void loadScheduled(true);
    return () => {
      alive = false;
    };
    // Names arriving later must not reload the history.
  }, [current?.id]);

  const onEvent = useCallback(
    (event: LiveEvent) =>
      onLiveEvent(event, {
        current: () => currentRef.current,
        known: (channel) => channelsRef.current.some((known) => known.id === channel),
        me,
        shown,
        change,
        setCurrent,
        setThread: threads.change,
        setMessages: history.change,
        append: history.append,
        counts, recount: ws.recountSoon, readTo: (id) => channelsRef.current.find((one) => one.id === id)?.last_read,
        touchChannel: refresh.touch,
        patchChannel: refresh.patch,
        historyChanged: (id) => void history.changed(id),
        setRead: refresh.read,
        loadPins,
        loadSaved,
        drafts: drafts.onEvent,
        todos: todos.onEvent,
        sections: () => void sectionsRef.current(),
        reload: caughtUp.all,
        activity: (event) => activityRef.current?.onEvent(event),
        prefs: (event) => prefsRef.current(event),
        holds: (id) => readStart.holds(id) || reading.waits(id), marked: readStart.told,
      }),
    [shown, change, me, refresh.touch, refresh.patch],
  );
  useThreadMarks(currentRef, change);
  const connecting = useLiveLine({ ready: phase === "ready", onEvent, onFirst: caughtUp.first, onBack: caughtUp.all });

  // However the reader came to it, here alone it is given the focus; taken: they were taken on there.
  async function open(conversation: Conversation, taken = false) {
    focusOpened({ jumps: Boolean(pendingJump.current), listed: split.keeping(), begins: Boolean(opening.current), taken });
    goIn();
    setPage(null);
    split.show();
    scheduledEdit.clear();
    // A bot's conversation is there since it wrote, or an app was opened.
    if (conversation.kind === "dm" && conversation.person.bot && conversation.person.conversation) return setCurrent({ ...conversation, id: conversation.person.conversation });
    if (conversation.kind === "dm") {
      // Known already, it opens at once; the server is told it is open after.
      const known = conversation.person.conversation;
      if (known) setCurrent({ ...conversation, id: known });
      const from = known ?? currentRef.current?.id;
      const answer = await acted("conversations.open", known ? { channel: known } : { users: conversation.person.id });
      const channel = answer.ok ? answer.channel : undefined;
      // The reader went on to another meanwhile.
      if (!channel?.id || channel.id === known || currentRef.current?.id !== from) return;
      setCurrent({ kind: "dm", id: channel.id, person: conversation.person });
      return;
    }
    if (conversation.kind === "group") {
      setCurrent(conversation);
      return;
    }
    setCurrent(asItStands(conversation, openedAgain(channels.find((channel) => channel.id === conversation.id))));
  }

  // The workspace the messenger opens in: the one the sidebar keeps to, or the address names; "" for all of them.
  const placeOpened = () => placeView || (teamHere() === teamID ? "" : teamHere());
  // The conversation the messenger opens at, and the one behind a list its own address opened; whether there is one.
  function openFirst(id = ""): boolean {
    if (currentRef.current) return true;
    const first = firstPlace(channels, teamID, placeOpened()), place = standing(id) ?? (first ? standing(first.id) : null);
    if (place) setCurrent(place);
    return place !== null;
  }

  // After leaving the open channel, the one open before it shows (opensAt.ts); behind what the reader looks at in its place, that stays.
  function left() {
    setDetails(null);
    const to = wayOn(openBefore.current, currentRef.current?.id, sidebar);
    if (to) covered ? setCurrent(standing(to.id) ?? to) : staying(() => void open(to, true));
    return to?.id;
  }

  const members = useMembers({
    current,
    currentRef,
    setCurrent,
    counted: channels.find((one) => one.id === current?.id)?.num_members, inside: channels.find((one) => one.id === current?.id)?.is_member,
    reload: loadWorkspace, gone, touch: refresh.touch,
    draw: refresh.draw,
    onLeft: () => left(),
    failed: (why) => sayFailed(whyWords(t, why)),
  });
  const sending = useSending({ me, current, currentRef, thread, threadRef, setThread: threads.change, history, shown, unsender, loadScheduled, sends, drafts });

  // The thread a message's link named, once its conversation is at the reply.
  const openThread = useThreadOpen({
    currentRef, threadRef, thread: threads, shown,
    inList: (ts) => history.messages.find((one) => one.ts === ts),
    opened: () => (setShortcutsOpen(false), given.file.close(), profile.close(), usergroup.close()),
    failed: (why) => sayFailed(whyWords(t, why)),
  });
  const landed = landing({
    thread: pendingThread, open: openThread, opened: () => split.threadFrom(""),
    threadOf: async (ts) => {
      const channel = currentRef.current?.id ?? "", thread = await threadOf(channel, ts);
      return currentRef.current?.id === channel ? thread : null;
    },
    near: () => setJump((now) => now && { ...now, near: currentRef.current?.id }), gone: () => sayFailed(t("messageNotShown")),
  });

  const actionsOf = (open: () => Conversation | null, change: Change, there?: InPlace) => messageActions({
    me,
    open,
    change,
    putBack: there?.putBack,
    openThread: there?.openThread ?? ((ts) => (split.threadFrom("conversation"), void openThread(ts), focusBox("thread"))),
    loadSaved,
    todos,
    onReminded: (due) => say(reminderWords(t, language, due), true),
    onTodo: (what) => sayKept(t, say, what),
    told: (what) => sayAloud(t(what)),
    openTodos: () => showTodos(),
    forward: (message) => {
      const from = open();
      if (from) forwarder.start(message, from);
    },
    threadDraftAt: (ts) => Boolean(open() && drafts.listed[`${open()?.id}|${ts}`]), threadScheduledAt: (ts) => scheduledIn[`${open()?.id}|${ts}`],
    failed: (why) => sayFailed(whyWords(t, why)),
    unreadFrom: there?.unreadFrom ?? readStart.mark,
    copyLink: (channel, ts) => void copyMessageLink(channel, ts),
    left: { again: (client) => void drafts.sendAgain(client), drop: (client) => void drafts.remove(client) },
  });
  const actions = useSteadyActions(actionsOf(() => currentRef.current, change, { putBack }), todos.at, drafts.listed, scheduledIn);
  // What can be done with a message of another conversation, as the threads show them.
  const actionsIn = (place: Conversation, changed: Change, there?: InPlace) => actionsOf(() => place, changed, there);

  const { copyAndSay, copyMessageLink } = copiers(t, say, sayFailed);

  const newChannel = channelMaking({
    t, workspace, draw: refresh.draw, open: (one) => void open(one), load: loadWorkspace, making: setMaking,
  });

  const drafted = useMemo(
    () => new Set(Object.values(drafts.listed).filter((draft) => !draft.thread).map((draft) => draft.channel)),
    [drafts.listed],
  );
  // Sorted again only when what it shows changed.
  const sidebar = useMemo(() => sidebarOf({ channels, names, gone, unread, mentioned, badged: notify.badged, me, language, current, drafted, marked: readStart.marked,
      places: places.shown, everyPlace: ws.places.length, view: placeView }),
    [channels, names, gone, unread, mentioned, notify.badged, me, language, current, drafted, readStart.marked, places.shown, ws.places.length, placeView],
  );
  const { shownCurrent, placeOf, standing, placeName, groupOf, everyone, writers } = useNamedPlaces({ current, me, channels, names, gone, groups: sidebar.groups, language });
  const leaves = useGivesWay(jump, thread, { pending: pendingThread, close: () => setThread(null) });
  // A conversation opened at a message: its messages brought into view now
  // when it is open, whichever of its tabs shows, else as it opens.
  const goTo = (channel: string, ts: string, day = false) => {
    const place = placeOf(channel);
    if (!place) return;
    goIn();
    split.show();
    setJump((now) => ({ ts, n: (now?.n ?? 0) + 1, day }));
    (setPage(null), setView("messages"));
    readStart.goesTo();
    const thread = pendingThread.current;
    if (!day) lightMessage(ts, thread);
    if (currentRef.current?.id === channel) {
      // On the screen already, or in the thread that is, nothing is read anew.
      if (!day && history.messages.some((one) => one.ts === ts)) void landed(ts, true);
      else if (thread && threadRef.current?.parent.ts === thread) void landed(ts, false);
      // One gone on from to another meanwhile leaves that one its thread.
      else void history.around(channel, ts).then((found) => found === null && pendingThread.current !== thread ? undefined : landed(ts, found));
    } else {
      pendingJump.current = ts;
      void open(place);
    }
  };
  const scheduledEdit = useScheduledEdit({
    open,
    placeOf, openThread: (channel, ts) => ((pendingThread.current = ts), goTo(channel, ts)),
    reload: () => loadScheduled(), toList: () => setPage({ kind: "outbox", tab: "scheduled" }),
    toDraft: drafts.instead, saveDraft: (channel, thread, text, blocks, files) => drafts.save(channel, thread, text, blocks, true, files),
  });
  const forwarder = useForward({
    t,
    language,
    me,
    names,
    channels: sidebar.picks,
    groups: sidebar.groups,
    people: sidebar.people,
    isPrivate: (id) => {
      const raw = channels.find((channel) => channel.id === id);
      return Boolean(raw && (raw.is_private || raw.is_im || raw.is_mpim));
    },
    goTo, placeOf,
    copyLink: (ts, channel) => void copyMessageLink(channel, ts),
    current: () => current,
    scheduled: (channel) => {
      const place = placeOf(channel);
      if (place) void open(place);
      void loadScheduled();
    },
  });
  const offers = useOffers(phase === "ready");
  // Opened from a list, a conversation takes the place of a pane beside it.
  const closePanes = () => (found.close(), profile.close(), usergroup.close(), given.file.close(), setShortcutsOpen(false));
  // Closed, a canvas opened beside a list goes with that half, not to stand on Home later.
  const hide = () => closeBeside(() => (closePanes(), halved && showPage((now) => (now?.kind === "given" ? null : now)), split.hide()));
  // What is pressed in the list takes the place of all that was beside it, a thread too; closed, that goes the same.
  const aside = { ...split, beside: (run: () => void) => split.beside(() => (closePanes(), setThread(null), setView("messages"), run())), hide, close: () => (setThread(null), hide()) };
  const tabs = useRailTabs({
    offers,
    t,
    language,
    me,
    names,
    everyone,
    sidebar,
    todos,
    shown: shownCurrent,
    current: () => currentRef.current,
    placeName, place: owner, team: teamID, places: ws.places, read: phase === "ready",
    open: (one) => void open(one),
    go: (address) => goRef.current(address),
    goTo,
    placeOf, page, setPage,
    thread: { at: () => threadRef.current?.parent.ts, elsewhere: (ts) => threadElsewhere(threadRef.current, ts), close: () => setThread(null),
      again: (ts) => (!ts ? setThread(null) : void (threadRef.current?.parent.ts !== ts && openThread(ts))) },
    uncover: () => uncover.current(),
    split: aside,
    forward: forwarder.from,
    mute: (channel) => void notify.toggleMuted(channel),
    unread: ws.unread, mentioned: ws.mentioned, putBack: ws.putBack, sections: sections.sections,
    hears: (id) => levelHere(notify.prefs[id], notify.global) === "everything" && !notify.muted.has(id) && channels.some((one) => one.id === id && !one.is_im && !one.is_mpim),
    loadSaved,
    say,
  });
  const { rail } = tabs, { showTodos } = rail;
  // The tools are gone to for themselves: what stood beside a conversation stays with it, not over an app's settings.
  useLayoutEffect(() => void (tabs.tools.on && closePanes()), [tabs.tools.on]);
  activityRef.current = tabs.activity;
  prefsRef.current = (event) => (notify.onEvent(event), tabs.activity.onEvent(event));
  const searchShown = {
    t, language, names, placeName, placeOf, actionsIn, groupOf,
    goTo: (channel: string, ts: string, thread?: string) => goRef.current({ kind: "message", channel, ts, thread, beside: split.keeping() }),
  };
  const people = usePeople({ read: ws.people, home: teamID, rename: ws.rename, channels });
  // Known before what it draws asks (askShare.ts, callable.ts).
  useMemo(() => knowOutside(channels, people.users), [channels, people.users]);
  // The workspace before the reader, and the one people are shown as in.
  const seen = placeSeen({ view: placeView, places: ws.places, inChannel: current?.kind === "channel", channel: channels.find((one) => one.id === current?.id), page: Boolean(page) });
  useCalledAs(seen.shownAs, people.users, ws.renamed);
  const profile = useProfile({
    t,
    language,
    me: me?.id ?? "",
    users: people.users, channels, workspace, place: seen.shownAs,
    reload: () => void people.reload(),
    onMessage: (id) => goToPlace({ kind: "person", person: sidebar.talks.find((one) => one.id === id) ?? { id, name: names[id] ?? id, bot: people.users[id]?.is_bot } }),
    onOpen: (id) => goRef.current({ kind: "conversation", id }),
    onFiles: (id) => searchFor(`from:<@${id}>`, "files"),
    onCopy: copyAndSay,
    say,
  });
  const usergroup = useUsergroupPane({
    t, me: me?.id ?? "",
    names, channels: sidebar.channels,
    onOpen: profile.close,
    onOpenChannel: (id) => goRef.current({ kind: "conversation", id }),
    onCopy: copyAndSay,
    say,
  });
  const search = useSearch({
    ...searchShown,
    me: me?.id ?? "",
    writers,
    users: people.users,
    openPerson: (id) => (usergroup.close(), profile.open(id)),
    channels: sidebar.channels,
    org: ws.org,
    places: ws.places,
    split: aside,
    openMessage: searchShown.goTo,
    openChannel: (channel) => void open({ kind: "channel", ...channel }),
    onChanged: () => void loadWorkspace(),
  });
  function searchFor(line: string, what?: "files") {
    goToList();
    if (!search.on) uncover.current();
    search.submit(line, what);
  }
  const goToPlace = quickGoer({ open: (one) => void open(one), todos: () => showTodos(), search: (text) => searchFor(text), here: (words) => found.search(words), setPage: rail.showPage, names });
  useOpeners({
    current: () => currentRef.current,
    history,
    placeOf,
    open: (conversation) => (rail.homeFor(conversation.kind), void open(conversation)),
    setPage: rail.showPage,
    newChannel: () => setMaking(true),
    shortcuts: () => (setShortcutsOpen(true), askedAgain("keys")),
    search: (words) => (setQuickStart(words), setQuick(true)),
    goTo,
    go: (address) => goRef.current(address),
  });
  const admin = useAdmin({ t, language, workspace, owner, ws, view: placeView, me, self: people.users[me?.id ?? ""], names, people: everyone, channels: sidebar.picks, say, go: goRef });
  uncover.current = () => (given.file.uncover(), void (split.keeping() || (admin.show(""), search.close())));
  useTabTitle({
    t, language,
    workspace: admin.heading,
    current: shownCurrent,
    page: search.on && !(split.on && !thread) ? t("quickSearch")
      : adminWord(t, admin.part) ?? (tabs.activity.on && !search.on ? t("activity") : tabs.todos.on ? t("todos") : tabs.files.on ? t("files") : tabs.tools.on ? t("agentsAndTools") : pageWord(t, page)),
    waiting: tabs.activity.unread,
  });
  const go = useGoing({
    admin,
    ready: phase === "ready",
    team: teamID,
    opening,
    channels,
    tabs,
    page,
    setPage,
    current,
    now: () => currentRef.current,
    placeOf,
    view,
    open: (one, taken, tab) => ((pendingTab.current = { id: one.id, tab }), void open(one, taken)),
    goTo,
    leaves, thread: (ts) => ((pendingThread.current = ts), split.threadFrom(ts ? "list" : "")),
    endSearch: () => void (split.keeping() || search.close()),
    searching: search.on,
    searchAgain: search.again,
    settle: openFirst, last: () => lastPlace(placeOpened()),
    go: goRef,
  });
  const slash = useSlash({
    offers,
    ready: phase === "ready",
    t,
    current,
    channels: sidebar.channels,
    open: (id) => go({ kind: "conversation", id }),
    openPerson: async (id) => {
      const answer = await callMethod("conversations.open", { users: id });
      if (!answer.ok || !answer.channel) return { why: answer.ok ? "channel_not_found" : answer.error };
      (setPage(null), setCurrent({ kind: "dm", id: answer.channel.id, person: { id, name: names[id] ?? id, bot: people.users[id]?.is_bot } }));
      return { channel: answer.channel.id };
    },
    left: () => void left(),
    reload: () => void loadWorkspace(),
    details: setDetails,
    search: searchFor,
    shortcuts: () => (setShortcutsOpen(true), askedAgain("keys")),
    mute: notify.toggleMuted,
    star: () => void members.star(true),
    say,
    alone: onEvent,
  });

  const halved = search.on || rail.frame.tab === "activity";
  const covered = Boolean(page || tabs.todos.on || tabs.files.on || tabs.tools.on || admin.part || (halved && !split.on)); // something else stands where the open conversation does
  useAppShortcuts({ t, page: page?.kind, setPage, setThread, closePanes: hide, beside: () => halved && (split.on || covers), setQuick,
    shortcuts: () => (before?.name === "keys" ? setShortcutsOpen(false) : (setShortcutsOpen(true), askedAgain("keys"))),
    paneAgain: () => paneAgain(), home: rail.atHome, compose: () => rail.showDms(null, { kind: "compose" }), sidebar, current,
    currentRef, placeOf, open, allRead, channels, history, reading, readStart, language, names, unread, mentioned, activity: () => rail.frame.badges.activity });
  const given = useGivenFiles({
    t, language, team: teamID, workspace,
    onFileOpen: () => (profile.close(), usergroup.close(), askedAgain("file")),
    me: me?.id ?? "", here: current?.id ?? "",
    names,
    channels: sidebar.channels,
    go,
    channelName: (id) => channels.find((channel) => channel.id === id)?.name ?? (placeOf(id) ? placeName(id) : undefined),
    openPerson: (id) => profile.open(id),
    openChannel: (id, ts) => {
      if (ts) return goTo(id, ts);
      const place = placeOf(id);
      if (place) void open(place);
    },
    openCanvas: (id, section, amongFiles, alone) => (staying(() => rail.toGiven(amongFiles, halved)), setPage({ kind: "given", view: `canvas:${id}`, part: section, thread: alone })),
    openList: (id, item, amongFiles) => (staying(() => rail.toGiven(amongFiles, halved)), setPage({ kind: "given", view: `list:${id}`, part: item })),
    say,
  });
  const found = useSearchHere({ ...searchShown, me: me?.id ?? "", current: page || halved ? null : current, thread, setThread, onWhole: searchFor });
  const keys = shortcutsOpen && <ShortcutsPane t={t} onClose={() => setShortcutsOpen(false)}
    onRun={(what) => (what === "jump" ? setQuick(true) : setPage(what === "compose" ? { kind: "compose" } : { kind: "directory", tab: what === "browse" ? "channels" : "people" }))} />;
  // Those beside the conversation, over its thread; the one asked for last is before the others (besidePane.ts).
  useTurn("thread", thread && !page ? thread.parent.ts : undefined);
  const before = useBesidePane([
    { name: "found", ...found }, { name: "file", ...given.file }, { name: "group", ...usergroup, at: usergroup.at ?? undefined }, { name: "profile", ...profile, at: profile.at ?? undefined },
    { name: "keys", pane: keys, close: () => setShortcutsOpen(false), again: () => setShortcutsOpen(true) },
  ]);
  const paneAgain = usePaneAgain(halved ? undefined : `${page?.kind ?? current?.id} ${view}`, before?.again ?? (thread && !page ? () => (void openThread(thread.parent.ts), focusBox("thread")) : undefined));
  // Opened from the thread beside a file opened large — who wrote there, a group named —, it would stand behind it: the file gives way.
  const covers = Boolean(before && before.name !== "keys");
  useLayoutEffect(() => void (covers && given.file.uncover()), [covers]);
  // The split view beside what is open; what stood in its place gives way as it opens.
  const splitView = useSplitView(() => closePanes(), (id) => Boolean(placeOf(id)));
  const splitTools = splitView.view && { ...splitView, view: splitView.view, placeOf, shown, reading, given: given.pane, actionsIn,
    steady: { todoAt: todos.at, drafts: drafts.listed, scheduled: scheduledIn }, raw: (id: string) => channels.find((one) => one.id === id), waiting: (id: string) => unread[id] ?? 0 };
  const readTo = (id: string, upTo?: string) => {
    const newest = upTo ?? channels.find((one) => one.id === id)?.latest_ts;
    if (newest) reading.toEnd(id, newest);
  };
  const pageView = page ? (
    <Page
      workspace={workspace}
      page={page} dms={tabs.dms.on}
      t={t}
      language={language}
      org={ws.org}
      places={ws.places}
      me={me}
      names={names}
      sidebar={sidebar} muted={notify.muted}
      drafts={drafts}
      scheduled={scheduledAll}
      placeOf={placeOf}
      onPage={setPage}
      onOpen={(conversation) => void open(conversation)}
      onNewChannel={() => setMaking(true)}
      onChanged={() => void loadWorkspace()}
      rawOf={(id) => channels.find((one) => one.id === id)} onCopy={copyAndSay} slash={slash}
      onSent={(conversation) => (inItsPlace(), setPage(null), setCurrent(conversation), focusBox(), void loadWorkspace())}
      onSendIn={(conversation, text, blocks) => (inItsPlace(), setPage(null), setCurrent(conversation), focusBox(), void sending.sendIn(conversation.id, text, blocks).then(() => loadWorkspace()))}
      reloadScheduled={() => loadScheduled()}
      onEditScheduled={(item) => void scheduledEdit.start(item)}
      given={given.pane}
      actionsIn={actionsIn}
      lastRead={(id) => channels.find((one) => one.id === id)?.last_read ?? ""}
      onRead={readTo}
      onAllRead={() => reading.all()}
      marked={{ saved, channelName: (id) => channels.find((one) => one.id === id)?.name, actionsIn: (place) => actionsIn(place, change), placeOf, load: loadSaved, read: savedRead }}
    />
  ) : undefined;
  // Below every hook: which of them run must not change as a workspace is made.
  if (phase === "start") return <Start t={t} domain={ws.ownDomain} onMade={() => void loadWorkspace()} />;
  if (phase === "unmade") return <Unmade t={t} onLook={() => void loadWorkspace()} />;

  return (
    <PeopleHere users={people.users} photos={people.photos} icon={ws.icon} open={(id) => (usergroup.close(), profile.open(id))} hover={profile.hover}>
    <AppsHere t={t} language={language} names={names} me={me} people={everyone} channels={sidebar.channels} channel={current?.id} placeOf={placeOf}
      conversations={channels} huddleThread={{ me, people: sidebar.people, drafts, actionsIn }} offers={offers} failed={(why) => sayFailed(whyWords(t, why))}>
    <Boxes><RoleChanged t={t} workspace={workspace} />
    <ConversationWindows
      t={t} language={language}
      workspace={workspace}
      org={ws.org}
      places={ws.places}
      place={seen.place}
      me={me}
      current={shownCurrent}
      names={names}
      everyone={everyone}
      channels={sidebar.channels} rawOf={(id) => channels.find((one) => one.id === id)}
      details={details}
      onDetails={setDetails}
      head={{ lists: sidebar, onStar: (add) => void members.star(add), onJoin: (until) => void members.join(until), notify, sections }}
      namingGroup={namingGroup}
      onNamingGroup={setNamingGroup}
      making={making}
      onMakingClosed={newChannel.closed}
      onChanged={() => void loadWorkspace()}
      onLeft={() => (void loadWorkspace(), left())} onLeave={() => void members.leave()}
      onMade={newChannel.made} onAdded={newChannel.filled}
    /></Boxes>
    <Frame
      t={t} language={language} workspace={workspace} org={ws.org} {...places.frame} me={me}
      band={serverBand && <ServerBand t={t} band={serverBand} />}
      channels={sidebar.channels} people={sidebar.people} talks={sidebar.talks} groups={sidebar.groups}
      start={history.start} readFailure={history.failure}
      onRetryThread={() => thread && void openThread(thread.parent.ts)}
      onOlder={history.loadOlder}
      connecting={connecting}
      page={tabs.todos.on ? tabs.todos.page(given.pane) : tabs.tools.page ?? (page?.kind === "given" ? pageView : tabs.files.page ?? pageView)}
      pageRow={tabs.todos.on || tabs.files.on || tabs.tools.on || page?.kind === "given" ? undefined : page?.kind}
      onDirectory={(tab) => setPage({ kind: "directory", tab })}
      onSearch={() => (setQuickStart(search.boxed ?? ""), setQuick(true))}
      whole={admin.page}
      searching={search.query ?? undefined}
      onEndSearch={search.end}
      onStar={(add) => void members.star(add)}
      onCopy={copyAndSay}
      onLeave={() => void members.leave()}
      onUndoSend={unsender.undo}
      onCompose={() => setPage({ kind: "compose" })}
      onOutbox={(tab) => setPage({ kind: "outbox", tab })}
      onThreads={() => setPage({ kind: "threads" })}
      onUnreads={() => setPage({ kind: "unreads" })}
      onHuddles={() => setPage({ kind: "huddles" })}
      threadsWait={threadsWait}
      {...rail.frame}
      {...(search.page && { list: search.page, tab: "search" })}
      split={halved ? split.frame(search.on ? undefined : tabs.activity.head, Boolean(before), () => setThread(null), hide) : undefined} splitTools={splitTools || undefined}
      notify={notify}
      muted={notify.muted}
      jump={jump}
      behind={history.behind}
      onNewer={history.loadNewer}
      onSeen={(ts) => current && !readStart.holds(current.id) && reading.seen(current.id, ts)} onShown={(on) => current && readStart.shown(current.id, on)}
      newLine={readStart.lineIn(current?.id)} openedAt={readStart.openedAt(current?.id)}
      onLineSeen={() => current && readStart.lineSeen(current.id)}
      onSeenThread={(thread, ts) => current && threadSeen(current.id, thread, ts)}
      outboxCounts={{ drafts: Object.keys(drafts.listed).length, scheduled: scheduledAll.length }}
      drafts={drafts.drafts}
      draftsKnown={drafts.known}
      onDraft={(channel, thread, text, blocks, files) => drafts.save(channel, thread, text, blocks, false, files)}
      onDetails={(tab) => setDetails(tab)}
      onNameGroup={() => setNamingGroup(true)}
      sections={sections}
      outsiders={members.outsiders}
      memberIDs={members.ids}
      onJoin={(until) => void members.join(until)}
      onKeep={() => void members.keep()}
      onUnarchive={() => void members.unarchive()}
      current={shownCurrent}
      slash={slash}
      messages={sending.messages}
      names={names}
      actions={actions}
      thread={sending.thread}
      status={phase === "loading" ? t("signingIn") : phase === "down" ? t("apiDown") : undefined}
      onOpen={(conversation) => void open(conversation)}
      onSend={sending.send}
      onReply={sending.reply}
      onCloseThread={() => (setThread(null), scheduledEdit.closed(), found.close())} onBack={found.back} onClosePane={() => before?.close()}
      onNewChannel={() => setMaking(true)}
      scheduled={scheduledIn}
      editingScheduled={scheduledEdit.frame}
      shortcuts={before?.pane}
      onSchedule={sending.schedule} keysPane={before?.name === "keys"}
      view={view}
      given={(view) => given.pane(view, () => setView("messages"))}
      pinned={pinned}
      savedCount={savedTotal}
      onSaved={() => setPage({ kind: "saved" })} onReadTo={readTo}
      onView={setView}
    />
    <Boxes>{forwarder.dialog}
    <LinkGuard t={t} />
    <ReminderNew t={t} language={language} people={everyone} names={names} add={todos.add} say={say} />
    <Invites t={t} me={me?.id ?? ""} workspace={workspace} home={teamID} seen={seen.place ?? ""} places={ws.places} picks={sidebar.picks} every={channels}
      admin={Boolean(people.users[me?.id ?? ""]?.is_admin)} domain={people.users[me?.id ?? ""]?.profile?.email?.split("@")[1]} say={say} />
    <OwnEmoji t={t} ready={phase === "ready"} names={names} />
    <Runs t={t} ready={phase === "ready"} people={everyone} names={names} channels={sidebar.channels} current={current?.id} />
    {unsender.window}
    {allRead.window}
    {quick && (
      <QuickBox key={quickStart} t={t} language={language} names={names} writers={writers} placeName={placeName} sidebar={sidebar} apps={offers.apps} todos={todos.todos}
        workflows={slash.workflows} current={current} start={quickStart} beside={Boolean(current && !covered && !halved && !backAtList())}
        below={(typed) => <RecentMatches {...searchShown} me={me?.id ?? ""} typed={typed} onOpened={() => setQuick(false)} />}
        onClose={() => (setQuick(false), setQuickStart(null))}
        onOpen={(place) => (setQuick(false), setQuickStart(null), rail.homeFor(place.kind), goToPlace(place))}
      />
    )}
    <ToldAloud />{toast && <Notice t={t} shown={toast} onView={toast.view ? showTodos : undefined} onClose={clearToast} />}
    {profile.layer}
    {usergroup.layer}{given.file.layer}</Boxes><BoxFaultSaid part="Messenger" className="m-toast" />
    </AppsHere>
    </PeopleHere>
  );
}
