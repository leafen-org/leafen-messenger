// The messenger's sidebar: its own rows (threads, huddles, drafts and sent,
// saved, directories), then the reader's sections — starred, temporary, their
// own, channels, direct messages — each row with what waits there, each section
// arranged and folded as the reader set it; all of it one tree for the keys
// (SidebarTree.tsx).
import { Boxes } from "@leafen/shared-web/boxFault";
import { fieldGivesUp } from "@leafen/shared-web/fieldKeyBoundary";
import { ScreenBoundary } from "./ScreenBoundary";
import { useIncomingInvites } from "./ConnectWindows";
import { useCallback, useContext, useMemo, useRef, useState, type ReactNode } from "react";

import { EmojiFace } from "./EmojiFace";
import type { Channel, Conversation, FrameProps, Group, Person } from "./Frame";
import { SectionDialogs } from "./SectionDialogs";
import { SectionBlock, takesInto } from "./SectionBlock";
import { StarredHint } from "./StarredHint";
import { sectionsStand, stepsOf } from "./sectionOrder";
import { SectionHead, type SectionDoes, type SectionLine } from "./SectionHead";
import { type HiddenRow } from "./SectionHidden";
import { conversationInWords, deletedWords, fillWords } from "./SectionNotice";
import { arrange, folded, standing, type Pickable, type SectionItem } from "./Sections";
import { SidebarLeads } from "./SidebarLeads";
import { sectionSaid } from "./search/query";
import { useShowing } from "./seen";
import { onTreeKey, useOpenInSight, useTreeEntry } from "./SidebarTree";
import { useStarMoves } from "./useStarMoves";
import { Face } from "./Presence";
import { SidebarGear } from "./SidebarGear";
import { BulkBar } from "./BulkManage";
import { broadcast, useLive } from "./liveBus";
import { inOrder } from "./MenuParts";
import { HiddenFace, useNamed } from "./hidePeople";
import { nameOrder } from "./nameOrder";
import { toldApart } from "./peopleNames";
import { MarkOf } from "./channelMark";
import * as I from "./icons";
import { Under } from "./Under";
import { useVips } from "./vips";
import { everySection, type Section, type SectionFilter, type SectionSort } from "./useSections";
import { CodeRow } from "./CodeRow";
import { CodeSection, useCodeSection } from "./CodeSection";
import { ChannelRow, GroupRow, PersonRow } from "./SidebarRows";
import { useRowMenu } from "./SidebarMenu";
import { SidebarResizer } from "./Resizer";
import { SetupCard } from "./SetupCard";
import { IconButton } from "./ui";
import { PeopleContext } from "./usePeople";
import { useMakesChannels, useFrontline, useGuest } from "./guest";
import { leaveConversation } from "./channelDrawn";
import { channelPicks, waitsIn } from "./sidebar";
import { PlaceBanner, WorkspaceMenu } from "./WorkspaceMenu";
import { setMyPref, useMyPref } from "./myPrefs";
import { useHidesMuted } from "./useNotifyPrefs";
import { useActiveIds } from "./usePresence";
import { noted } from "./namesSaid";
import { useNarrow } from "./phone";
import { HOME, useRules } from "./workspaceRules";

// What a section's window lists first: groups, then channels, then apps and people.
const PICKED_AFTER = { group: 0, channel: 1, person: 2 } as const;

export function Sidebar(props: FrameProps) {
  return <ScreenBoundary t={props.t}><Places {...props} /></ScreenBoundary>;
}

function Places(props: FrameProps) {
  const { users } = useContext(PeopleContext);
  // A guest joins no channel — theirs are what they browse — and invites
  // nobody, and makes a private one at most; a frontline member makes, browses and joins none
  // and adds no app (guest.ts).
  const guest = useGuest();
  const frontline = useFrontline();
  const making = useMakesChannels()();
  const rules = useRules(HOME);
  const { t, workspace, talks: people, current } = props;
  // Those the reader took off their list stay out of it, wherever they were in it.
  const channels = useMemo(() => (props.channels.some((one) => one.hidden) ? props.channels.filter((one) => !one.hidden) : props.channels), [props.channels]);
  // The way to open a row, the same one however often the app around is
  // drawn, so a row isn't for that.
  const opener = useRef(props.onOpen);
  opener.current = props.onOpen;
  const onOpen = useCallback((place: Conversation) => opener.current?.(place), []);
  // A row's own menu (a right-click on it).
  const rowMenu = useRowMenu(props);
  const onMenu = rowMenu.onMenu;
  const [temporaryOpen, setTemporaryOpen] = useState(true);
  const [externalOpen, setExternalOpen] = useState(true);
  // "대화 찾기...": while it holds words, only the rows whose names hold them.
  const [find, setFind] = useState("");
  const wanted = find.trim().toLowerCase();
  const shows = (name: string) => !wanted || name.toLowerCase().includes(wanted);
  const [adding, setAdding] = useState(false);
  // Channel invitations other organizations sent the reader by name.
  const invitations = useIncomingInvites(Boolean(workspace));
  // The gear's "대화 일괄 관리": the rows ticked while it lasts (null: not on).
  const [bulk, setBulk] = useState<string[] | null>(null);
  const onPick = useCallback((id: string) => setBulk((now) => now && (now.includes(id) ? now.filter((one) => one !== id) : [...now, id])), []);
  // "모든 섹션 편집", in a row's own menu: the same managing.
  useLive((event) => void (event.type === "manage_sidebar" && setBulk([])));
  // A channel or a group muted for good from the sidebar is said (SidebarMenu), its
  // undo hearing of it again; a direct message with one person isn't.
  useLive((event) => {
    if (event.type !== "conversation_muted") return;
    const channel = channels.find((one) => one.id === event.channel);
    const id = channel?.id ?? props.groups.find((one) => one.id === event.channel)?.id;
    const sx = props.sections;
    if (!id || !sx) return;
    const text = channel ? fillWords(t, "channelMutedNotice", { name: conversationInWords(channel.name, "channel", Boolean(channel.isPrivate), channel.id) }) : t("conversationMutedNotice");
    sx.say({ text, bold: true, undo: () => (sx.say(null), void props.notify?.set(id, "muted", "false")) });
  });
  const pick = (id: string | undefined) => (bulk && id ? { picked: bulk.includes(id), onPick } : {});
  // 환경설정 › 홈: a muted conversation, a channel or a direct message, is put away till the reader opens it or is
  // called on by name in it (its words alone don't bring a direct message back), or stays, dimmed and last.
  const hidesMuted = useHidesMuted();
  const isMuted = (id: string | undefined) => Boolean(id && props.muted?.has(id));
  const away = (id: string | undefined, open: boolean, mentions = 0) => hidesMuted && isMuted(id) && !open && mentions === 0;
  // A row of each kind, the same in the Starred section and in its own.
  const movable = Boolean(props.sections);
  // The open conversation's, "away" while its messages are not on the screen; none on a phone, where the list is all there is.
  const showing = useShowing(current?.id ?? "");
  const stands = !useNarrow() && (showing || "away");
  const channelRow = (channel: Channel) => {
    const Row = channel.agent ? CodeRow : ChannelRow;
    return (
      <Row key={channel.id} t={t} channel={channel} open={!props.pageRow && current?.kind === "channel" && current.id === channel.id && stands}
        muted={isMuted(channel.id)} movable={movable} onOpen={onOpen} onMenu={onMenu} {...pick(channel.temporary ? undefined : channel.id)} />
    );
  };
  const groupRow = (group: Group) => (
    <GroupRow key={group.id} t={t} language={props.language} group={group} muted={isMuted(group.id)} open={!props.pageRow && current?.id === group.id && stands}
      movable={movable} onOpen={onOpen} onMenu={onMenu} {...pick(group.id)} />
  );
  const personRow = (person: Person) => (
    <PersonRow key={person.id} t={t} language={props.language} person={person} apart={toldApart(person.id)} muted={isMuted(person.conversation)}
      open={!props.pageRow && current?.kind === "dm" && current.person.id === person.id && stands}
      photos={dmPhotos} movable={movable} onOpen={onOpen} onMenu={onMenu} {...pick(person.conversation ?? person.id)} />
  );
  // 환경설정 › 홈: private channels apart, people online first in the direct
  // messages (the rows at the top: SidebarLeads).
  const externalApart = useMyPref("sidebar_external_section") !== "false";
  const hiddenPeople = new Set(useMyPref("hidden_users").split(",").filter(Boolean));
  // A group's names, as its row says them: one the reader hid unnamed (hidePeople.tsx).
  const named = useNamed(t, props.language);
  const groups = props.groups.filter((one) => !one.hidden);
  const splitPrivate = useMyPref("sidebar_split_private") === "true";
  // 환경설정 › 홈: what calls on the reader first in each section (on unless
  // turned off), and a section's direct messages and apps after its channels.
  const mentionsTop = useMyPref("sidebar_mentions_top") !== "false";
  const splitDirect = useMyPref("sidebar_split_direct") === "true";
  // One muted stands last, whoever calls in it.
  const calling = (item: SectionItem) => item.badge > 0 && !item.muted;
  const firsts = (rows: SectionItem[]) => (mentionsTop ? [...rows].sort((a, b) => Number(calling(b)) - Number(calling(a))) : rows);
  const onlineFirst = useMyPref("sidebar_online_first") === "true";
  const dmPhotos = useMyPref("sidebar_dm_photos") !== "false";
  const active = useActiveIds(onlineFirst);
  // "VIP 읽지 않은 항목": the reader's VIPs whose direct messages wait unread,
  // moved there out of their own section; one opened from it stays there while
  // it is read, and goes back once the reader is elsewhere.
  const vips = useVips();
  const openPerson = !props.pageRow && current?.kind === "dm" ? current.person.id : "";
  const vipShown = useRef({ ids: new Set<string>(), held: "" });
  if (vipShown.current.held !== openPerson) vipShown.current.held = vipShown.current.ids.has(openPerson) ? openPerson : "";
  const vipUnread = vips.section
    ? people.filter((one) => vips.ids.includes(one.id) && ((one.unread ?? 0) > 0 || one.id === vipShown.current.held)
      && !away(one.conversation, one.id === openPerson, one.mentions) && shows(one.name)) : [];
  const inVip = (vipShown.current.ids = new Set(vipUnread.map((one) => one.id)));
  // The reader's sections: their own, and how the built-in ones arrange
  // and fold (as they come before the reader changes them).
  const sx = props.sections;
  const list = sx?.sections ?? [];
  const own = list.filter((one) => one.type === "standard");
  const builtIn = (type: "channels" | "direct_messages" | "stars" | "recent_apps"): Section =>
    list.find((one) => one.type === type) ?? { id: type, type, name: "", emoji: "", sort: type === "direct_messages" ? "recent" : "alphabetical", filter: "active", collapsed: false, ids: [] };
  const inOwn = new Set(own.flatMap((one) => one.ids));
  // Starred as the sections say once read (moved at once, as the reader
  // stars), as each conversation's own star says before.
  const starsSection = builtIn("stars");
  const isStarred = (id: string | undefined, flag?: boolean) => (sx?.loaded ? Boolean(id && starsSection.ids.includes(id)) : Boolean(flag));
  const isOpen = (id: string) => !props.pageRow && current?.id === id;
  const openWith = (person: string) => !props.pageRow && current?.kind === "dm" && current.person.id === person;
  const channelItem = (channel: Channel): SectionItem => ({
    key: channel.id, name: channel.name, unread: Math.max(channel.unread ?? 0, channel.mentions ?? 0), mentions: channel.mentions ?? 0, badge: channel.badge ?? 0, latest: channel.latest ?? 0,
    open: isOpen(channel.id), draft: Boolean(channel.draft), direct: false, muted: isMuted(channel.id), away: away(channel.id, isOpen(channel.id), channel.mentions),
    isPrivate: channel.isPrivate, node: channelRow(channel),
    mark: channel.agent ? <I.Code size={15} /> : <MarkOf id={channel.id} known={channel.isPrivate} size={15} />, go: () => onOpen({ kind: "channel", id: channel.id, name: channel.name, members: 0 }),
  });
  const groupItem = (group: Group): SectionItem => ({
    key: group.id, name: group.name || named.group(group.people), unread: group.unread ?? 0, mentions: isMuted(group.id) ? (group.mentions ?? 0) : 0, badge: group.unread ?? 0, latest: group.latest ?? 0,
    open: isOpen(group.id), draft: Boolean(group.draft), direct: true, muted: isMuted(group.id), away: away(group.id, isOpen(group.id), group.mentions), node: groupRow(group),
    mark: <span className="m-group-avatar">{group.people.length}</span>, go: () => onOpen({ kind: "group", id: group.id, people: group.people, name: group.name }),
  });
  const personItem = (person: Person): SectionItem => ({
    key: person.conversation ?? person.id, name: named.name(person), apart: named.covered(person.id) && !person.me ? "" : toldApart(person.id),
    unread: person.unread ?? 0, mentions: isMuted(person.conversation) ? (person.mentions ?? 0) : 0,
    badge: person.unread ?? 0, latest: person.latest ?? 0,
    open: openWith(person.id), draft: Boolean(person.draft), direct: true,
    muted: isMuted(person.conversation), away: away(person.conversation, openWith(person.id), person.mentions), online: active.has(person.id), node: personRow(person),
    mark: named.covered(person.id) && !person.me ? <HiddenFace size={20} /> : <Face t={t} name={person.name} size={20} id={person.id} />, go: () => onOpen({ kind: "dm", id: person.id, person }),
  });
  // The rows of the reader's own sections, by conversation.
  const ownItems = [
    ...channels.filter((one) => inOwn.has(one.id)).map(channelItem), ...groups.filter((one) => inOwn.has(one.id)).map(groupItem),
    ...people.filter((one) => one.conversation && inOwn.has(one.conversation)).map(personItem),
  ];
  const pickables = useMemo(
    (): Pickable[] => [
      ...channels.filter((one) => !one.temporary).map((one) => ({ id: one.id, kind: "channel" as const, name: one.name, isPrivate: one.isPrivate })),
      ...props.groups.filter((one) => !one.hidden).map((one) => ({ id: one.id, kind: "group" as const, name: one.name || named.group(one.people), count: one.people.length })),
      // Every person and app the sidebar shows, a direct message or not yet.
      ...people.filter((one) => !one.hidden && !hiddenPeople.has(one.id))
        .map((one) => ({ id: one.conversation ?? one.id, kind: "person" as const, name: one.me ? noted(one.name, t("you")) : one.name, apart: toldApart(one.id) })),
    ].sort((a, b) => PICKED_AFTER[a.kind] - PICKED_AFTER[b.kind] || nameOrder(props.language)(a.name, b.name)),
    [channels, props.groups, people, props.language, [...hiddenPeople].join()],
  );
  const channelsSection = builtIn("channels");
  // A section and its rows, where a dragged row may be let go.
  const block = (section: Section, inside: ReactNode, above?: ReactNode) => (
    <SectionBlock id={section.id} takes={takesInto({ t, sections: sx, pickables, people, section })} above={above}>{inside}</SectionBlock>
  );
  // Starring and unstarring from anywhere, as the sidebar shows and says it.
  useStarMoves(t, sx, pickables);
  const tree = useRef<HTMLDivElement>(null);
  useTreeEntry(tree, [current?.id, props.pageRow, wanted, sx?.sections, Boolean(bulk)]);
  useOpenInSight(tree);
  const directSection = builtIn("direct_messages");
  const found = (items: SectionItem[]) => items.filter((item) => shows(item.name));
  const plainChannels = channels.filter((one) => !isStarred(one.id, one.starred) && !one.temporary && !(externalApart && one.shared) && !inOwn.has(one.id));
  const channelRows = found(arrange(plainChannels.filter((one) => !one.agent).map(channelItem), channelsSection.sort, channelsSection.filter, props.language));
  // Agents' code channels, apart (CodeSection.tsx).
  const codeChannels = plainChannels.filter((one) => one.agent && shows(one.name));
  const { fold: foldCode } = useCodeSection();
  // 환경설정 › 홈: private channels after the public ones, when the reader keeps them apart.
  if (splitPrivate) channelRows.sort((a, b) => Number(Boolean(a.isPrivate)) - Number(Boolean(b.isPrivate)));
  if (mentionsTop) channelRows.sort((a, b) => Number(calling(b)) - Number(calling(a)));
  // Direct messages by recent activity (or alphabetically, the groups first),
  // every person shown while "active", and the reader always last.
  const directItems = [
    ...groups.filter((one) => !isStarred(one.id, one.starred) && !inOwn.has(one.id)).map(groupItem),
    // One the reader hid stays only while their conversation is open.
    ...people.filter((one) => !one.bot && !isStarred(one.conversation, one.starred) && !one.hidden && (!hiddenPeople.has(one.id) || openWith(one.id)) && !inOwn.has(one.conversation ?? "")
      && !inVip.has(one.id)).map(personItem),
  ];
  // The bots' conversations ("앱"), by name.
  // Both show every row of theirs until the reader filters them, as the direct messages do.
  const appsSection = builtIn("recent_apps");
  const kept = (items: SectionItem[], one: Section) => arrange(items, one.sort, one.filter === "active" ? "all" : one.filter, props.language);
  const apps = kept(people.filter((one) => one.bot && !one.hidden && !isStarred(one.conversation, one.starred) && !inOwn.has(one.conversation ?? "") && !inVip.has(one.id) && shows(one.name))
    .map(personItem), appsSection);
  const self = people.find((one) => one.me);
  const selfKey = self?.conversation ?? self?.id;
  const directRows = found(
    directSection.sort === "alphabetical" && (directSection.filter === "active" || directSection.filter === "all")
      ? standing(directItems)
      : arrange(directItems, directSection.sort, directSection.filter === "active" ? "all" : directSection.filter, props.language),
  ).sort((a, b) => Number(a.key === selfKey) - Number(b.key === selfKey) || (mentionsTop ? Number(calling(b)) - Number(calling(a)) : 0) || Number(Boolean(a.muted)) - Number(Boolean(b.muted)) ||
    Number(Boolean(b.online)) - Number(Boolean(a.online)));
  const ownRows = (section: Section) => {
    const rows = found(arrange(ownItems.filter((item) => section.ids.includes(item.key)), section.sort, section.filter, props.language));
    return firsts(splitDirect ? [...rows].sort((a, b) => Number(a.direct) - Number(b.direct)) : rows);
  };
  // The temporary channels, arranged as the reader set their section (kept with their preferences).
  const temporary = { sort: (useMyPref("temporary_section_sort") || "alphabetical") as SectionSort, filter: (useMyPref("temporary_section_filter") || "active") as SectionFilter };
  const temporaryOnes = arrange(channels.filter((one) => one.temporary && shows(one.name)).map(channelItem), temporary.sort, temporary.filter, props.language);
  // 환경설정 › 홈 "외부 대화를 외부 연결 섹션으로 구성하세요.": those shared with other organizations, apart.
  const externalOnes = externalApart
    ? standing(channels.filter((one) => one.shared && !isStarred(one.id, one.starred) && !one.temporary && !inOwn.has(one.id) && shows(one.name)).map(channelItem)) : [];
  const starred = [
    ...channels.filter((one) => isStarred(one.id, one.starred) && shows(one.name)).map(channelItem),
    ...groups.filter((one) => isStarred(one.id, one.starred) && shows(one.name || named.group(one.people))).map(groupItem),
    ...people.filter((one) => isStarred(one.conversation, one.starred) && shows(one.name)).map(personItem),
  ];
  const starredItems = kept(starred, starsSection);
  // Starred stands once the reader first stars something, empty too (its
  // hint to drop there), until they delete it; its head alone while its filter hides what is in it.
  const starredShown = starredItems.length > 0 || (!wanted && Boolean(sx?.loaded) && starsSection.id !== "stars");
  const some = starredItems.length + temporaryOnes.length + channelRows.length + codeChannels.length + directRows.length + apps.length;
  const nothing = wanted !== "" && some === 0 && own.every((one) => ownRows(one).length === 0);
  // A folded section shows only the conversation open in it; what it hides is
  // said on its head.
  const shown = (rows: SectionItem[], collapsed: boolean) => (!collapsed || wanted ? rows : rows.filter((item) => item.open));
  const waitingIn = (rows: SectionItem[], collapsed: boolean) => folded(collapsed && !wanted ? rows.filter((item) => !item.open) : []);
  // What a folded section hides and has been read ("더 많은 대화").
  const hiddenOf = (rows: SectionItem[]): HiddenRow[] =>
    rows.filter((item) => !item.open && item.unread === 0).map((item) => ({ key: item.key, name: item.name, apart: item.apart, mark: item.mark, go: () => item.go?.() }));
  // ⌥ and a head pressed: every section folded, or every one unfolded, as that one goes.
  const foldAll = (collapsed: boolean) => {
    for (const one of everySection([...own, starsSection, channelsSection, directSection, appsSection])) if (one.collapsed !== collapsed) void sx?.update(one, { collapsed });
    for (const set of [setExternalOpen, setTemporaryOpen]) set(!collapsed);
    foldCode(collapsed);
  };
  const fold = (all: boolean, collapsed: boolean, one: () => void) => (all ? foldAll(!collapsed) : one());
  // One of the sidebar's own sections (external, temporary), folded here.
  const plainHead = (label: string, mark: ReactNode, open: boolean, set: (open: boolean) => void, rows: SectionItem[], does?: SectionDoes) => (
    <SectionHead t={t} collapsed={!open} label={label} mark={mark} waiting={waitingIn(rows, !open)} onFold={(all) => fold(all, !open, () => set(!open))} does={does} />
  );
  // The temporary channels' menu: a new section, how it is arranged, all of
  // them muted, or all of them left.
  const temporaryIds = channels.filter((one) => one.temporary).map((one) => one.id);
  const temporaryMuted = temporaryIds.length > 0 && temporaryIds.every((id) => props.muted?.has(id));
  const temporaryDoes: SectionDoes | undefined = sx && {
    section: temporary,
    lines: [],
    onNewSection: () => sx.setDialog({ kind: "new" }),
    muted: temporaryMuted,
    onMute: props.notify && (() => temporaryIds.forEach((id) => props.notify?.set(id, "muted", String(!temporaryMuted)))),
    onChange: (change) => {
      if (change.sort) void setMyPref("temporary_section_sort", change.sort === "alphabetical" ? "" : change.sort);
      if (change.filter) void setMyPref("temporary_section_filter", change.filter === "active" ? "" : change.filter);
    },
    // At once, saying so in its notice.
    onLeaveAll: () => {
      temporaryIds.forEach((id) => (isOpen(id) ? props.onLeave?.() : void leaveConversation(id)));
      const count = temporaryIds.length;
      sx.say({ title: t("leftTemporaryTitle"), text: t("leftTemporary", { count }) });
    },
  };
  // The sections shown, as they stand: moved among them but while words are searched for or rows are ticked in bulk.
  const placed = list.filter((one) => (one.type === "stars" ? starredShown : one.type !== "recent_apps" || apps.length > 0)).map((one) => one.id);
  const head = (section: Section, label: string, mark: ReactNode, lines: SectionLine[], rows: SectionItem[], plus?: { label: string; run: () => void }) => {
    const mine = section.type === "standard";
    const stars = section.type === "stars";
    // Starred as its windows and notices name it.
    const named = stars ? { ...section, name: label } : section;
    const muted = section.ids.length > 0 && section.ids.every((id) => props.muted?.has(id));
    return sx && (
      <SectionHead
        t={t}
        collapsed={section.collapsed}
        label={label}
        mark={mark}
        waiting={waitingIn(rows, section.collapsed)}
        plus={plus}
        hidden={section.collapsed && !wanted ? hiddenOf(rows) : undefined}
        onFold={(all) => fold(all, section.collapsed, () => void sx.update(section, { collapsed: !section.collapsed }))}
        does={{
          section,
          lines: mine || (stars && section.ids.length > 0) ? [...lines, { line: "search", word: "sectionSearch", icon: I.Search, run: () => broadcast({ type: "open_search", words: `in:${sectionSaid(section.id)} ` }), dots: true }] : lines,
          onNewSection: () => sx.setDialog({ kind: "new" }),
          onRename: mine ? () => sx.setDialog({ kind: "rename", section }) : undefined,
          ...(mine && !guest && !frontline && section.ids.some((id) => channels.some((one) => one.id === id)) && {
            onShare: () => broadcast({ type: "share_section", section }), onCopyLink: () => broadcast({ type: "copy_section_link", section }),
          }),
          onManage: mine || stars ? () => sx.setDialog({ kind: "pick", section: named, step: false }) : undefined,
          muted,
          // One holding nothing has nothing to mute.
          onMute: mine && props.notify && section.ids.length > 0 ? () => section.ids.forEach((id) => props.notify?.set(id, "muted", String(!muted))) : undefined,
          onChange: (change) => void sx.update(section, change),
          ...(!wanted && !bulk && placed.length > 1 && {
            ...stepsOf(placed, section.id, (...to) => void sx.place(...to)), onPlace: (beside: string, after: boolean) => void sx.place(section.id, beside, after),
          }),
          // One holding nothing goes at once, its notice with the undo (Starred's with none).
          onDelete: !mine && !stars ? undefined : () => (section.ids.length === 0 ? void sx.remove(named, deletedWords(t, named))
            : sx.setDialog({ kind: "delete", section: named })),
        }}
      />
    );
  };
  const newChannel: SectionLine[] = making ? [{ line: "channel", word: "createChannel", icon: I.Hash, run: props.onNewChannel }] : [];
  const appsUnread = people.filter((one) => one.bot && one.conversation && (one.unread ?? 0) > 0).map((one) => one.conversation!);
  // Whether some conversation of the sidebar's is muted while those are put away: the gear has them shown again.
  const mutedAway = hidesMuted && ([...channels, ...groups].some((one) => isMuted(one.id)) || people.some((one) => !one.hidden && isMuted(one.conversation)));
  const menuItem = (label: string, close: () => void, run?: () => void) => (
    <button type="button" role="menuitem" onClick={() => (close(), run?.())}>
      <span>{label}</span>
    </button>
  );
  return (
    <aside className="m-sidebar">
      <div className="m-sidebar-head" role="toolbar" aria-label={t("toolsSidebar")}>
        <Boxes>
          <WorkspaceMenu
            t={t}
            workspace={workspace}
            admin={Boolean(users[props.me?.id ?? ""]?.is_admin)}
            guest={Boolean(guest)}
            analytics={Boolean(users[props.me?.id ?? ""]?.is_admin) || (!rules.statsAdminsOnly && !users[props.me?.id ?? ""]?.is_restricted)}
            org={props.org}
            places={props.places}
            view={props.placeView}
            onView={props.onPlaceView}
            allPlaces={props.allPlaces}
            onShown={props.onPlacesShown}
            waits={(place) => waitsIn(channelPicks(), (one) => Boolean(one.places?.includes(place)), props.muted)}
          />
        </Boxes>
        <div className="m-sidebar-tools">
          <Boxes>{sx && <SidebarGear t={t} sections={sx} mutedAway={mutedAway} onBulk={() => setBulk([])} />}</Boxes>
          <IconButton label={t("newMessage")} onClick={props.onCompose}><I.Compose size={18} /></IconButton>
        </div>
      </div>
      {props.placeView && (
        <PlaceBanner t={t} onAll={() => props.onPlaceView?.("")} waits={waitsIn(channelPicks(), (one) => Boolean(one.places?.length) && !one.places?.includes(props.placeView ?? ""), props.muted)} />
      )}
      <label className="m-sidebar-find">
        <I.Search size={16} />
        <input value={find} placeholder={t("findConversations")} onChange={(event) => setFind(event.target.value)} onKeyDown={(event) => fieldGivesUp(event) && find && (event.preventDefault(), setFind(""))} />
        {find && (
          <button type="button" aria-label={t("clearFind")} onClick={() => setFind("")}>
            <I.Close size={14} />
          </button>
        )}
      </label>
      <div className="m-sidebar-list" role="tree" aria-label={t("conversationsTree")} ref={tree} onKeyDown={onTreeKey}>
        {nothing && (
          <div className="m-sidebar-nothing">
            <p>{t("noConversationsToShow")}</p>
            <button type="button" className="m-outline" onClick={props.onSearch}>{t("searchWorkspace", { workspace })}</button>
          </div>
        )}
        {!wanted && <SidebarLeads {...props} bulk={Boolean(bulk)} />}
        {inOrder(sectionsStand(list), {
          vip: vipUnread.length > 0 && (
            <>
              <div className="m-section">
                <span className="m-section-icon"><I.Vip size={14} /></span>
                <span>{t("vipUnread")}</span>
              </div>
              {vipUnread.map(personRow)}
            </>
          ),
          stars: starredShown && block(starsSection, (
            <>
              {head(starsSection, t("starredSection"), <I.Star size={14} />, newChannel, starredItems)}
              {shown(starredItems, starsSection.collapsed).map((item) => item.node)}
              {starred.length === 0 && !starsSection.collapsed && <StarredHint t={t} />}
            </>
          )),
          ...Object.fromEntries(own
            .filter((section) => !wanted || ownRows(section).length > 0)
            .map((section) => [section.id, block(section, (
              <>
                {head(section, section.name, section.emoji ? <EmojiFace name={section.emoji} /> : <I.BulletList size={14} />, newChannel, ownRows(section))}
                {shown(ownRows(section), section.collapsed).map((item) => item.node)}
              </>
            ))])),
          channels: block(channelsSection, (
            <>
              {(!wanted || channelRows.length > 0) &&
                head(channelsSection, t("channels"), <I.Hash size={14} />,
                  [...newChannel, ...(making ? [{ line: "browse", word: "browseChannels", icon: I.Search, run: () => props.onDirectory?.("channels") } as const] : [])], channelRows,
                  making && props.onNewChannel ? { label: t("createChannel"), run: props.onNewChannel } : undefined)}
              {shown(channelRows, channelsSection.collapsed).map((item) => item.node)}
              {!channelsSection.collapsed && !wanted && making && !bulk && (
                <div>
                  <button type="button" className="m-row" role="treeitem" aria-level={2} tabIndex={-1} aria-expanded={adding} onClick={() => setAdding(!adding)}>
                    <span className="m-row-icon"><I.Plus size={15} /></span>
                    <span className="m-row-name">{t("addChannels")}</span>
                  </button>
                  {adding && (
                    <Under label={t("addChannels")} role="menu" onClose={() => setAdding(false)}>
                      {menuItem(t("newChannel"), () => setAdding(false), props.onNewChannel)}
                      {menuItem(t("browseChannels"), () => setAdding(false), () => props.onDirectory?.("channels"))}
                      {!guest && menuItem(t("connectTakeTitle"), () => setAdding(false), () => broadcast({ type: "open_connect_accept" }))}
                    </Under>
                  )}
                </div>
              )}
              {/* A guest of one channel, who adds none, has the way to look at them where others have the one to add. */}
              {!channelsSection.collapsed && !wanted && guest === "one" && !bulk && (
                <button type="button" className="m-row" role="treeitem" aria-level={2} tabIndex={-1} onClick={() => props.onDirectory?.("channels")}>
                  <span className="m-row-icon"><I.Search size={15} /></span>
                  <span className="m-row-name">{t("browseAllChannels")}</span>
                </button>
              )}
              {!channelsSection.collapsed && !wanted && making && !bulk && invitations > 0 && (
                <button type="button" className="m-row" role="treeitem" aria-level={2} tabIndex={-1} onClick={() => broadcast({ type: "open_connect_invites" })}>
                  <span className="m-row-icon"><I.Send size={15} /></span>
                  <span className="m-row-name">{t("connectIncomingRow", { count: invitations })}</span>
                </button>
              )}
            </>
          ), (
            <CodeSection t={t} language={props.language} channels={codeChannels} item={channelItem} wanted={wanted !== ""} bulk={Boolean(bulk)} onFold={fold}
              onNewSection={sx && (() => sx.setDialog({ kind: "new" }))} onReadTo={props.onReadTo} />
          )),
          direct: block(directSection, (
            <>
              {(!wanted || directRows.length > 0) &&
                head(directSection, t("directMessages"), <I.Bubbles size={14} />, [
                  { line: "message", word: "startDirectMessage", icon: I.Bubbles, run: props.onCompose },
                  { line: "recent", word: "recentDms", icon: I.Clock, run: () => broadcast({ type: "open_rail", tab: "dms" }), dots: true },
                ], directRows, props.onCompose && { label: t("newMessage"), run: props.onCompose })}
              {shown(directRows, directSection.collapsed).map((item) => item.node)}
              {!directSection.collapsed && !wanted && !guest && !bulk && (
                <button type="button" className="m-row" role="treeitem" aria-level={2} tabIndex={-1} onClick={() => broadcast({ type: "open_invite" })}>
                  <span className="m-row-icon"><I.Plus size={15} /></span>
                  <span className="m-row-name">{t("invitePeople")}</span>
                </button>
              )}
            </>
          )),
          external: externalOnes.length > 0 && (
            <>
              {plainHead(t("externalSection"), <I.External size={14} />, externalOpen, setExternalOpen, externalOnes)}
              {shown(externalOnes, !externalOpen).map((item) => item.node)}
            </>
          ),
          temporary: temporaryOnes.length > 0 && (
            <>
              {plainHead(t("temporarySection"), <I.Hourglass size={14} />, temporaryOpen, setTemporaryOpen, temporaryOnes, temporaryDoes)}
              {shown(temporaryOnes, !temporaryOpen).map((item) => item.node)}
            </>
          ),
          apps: apps.length > 0 && block(appsSection, (
            <>
              {head(appsSection, t("appsWord"), <I.Apps size={14} />, [
                ...(appsUnread.length > 0 ? [{ line: "mark", word: "sectionMarkRead", icon: I.CheckBox, run: () => appsUnread.forEach((id) => props.onReadTo?.(id)) } as const] : []),
                ...(guest ? [] : [{ line: "browse", word: "slashBrowseApps", icon: I.Apps, run: () => broadcast({ type: "open_tools", open: "apps" }) } as const]),
              ], apps)}
              {shown(apps, appsSection.collapsed).map((item) => item.node)}
              {!appsSection.collapsed && !wanted && !guest && !frontline && !bulk && (
                <button type="button" className="m-row" role="treeitem" aria-level={2} tabIndex={-1} onClick={() => broadcast({ type: "open_tools", open: "apps" })}>
                  <span className="m-row-icon"><I.Plus size={15} /></span>
                  <span className="m-row-name">{t("sectionAddApps")}</span>
                </button>
              )}
            </>
          )),
          // Over the list's foot, where the managing's buttons are.
          setup: !bulk && <SetupCard t={t} me={props.me?.id} workspace={workspace} />,
        })}
      </div>
      {sx && bulk && (
        <BulkBar t={t} sections={sx} chosen={bulk} kept={(id) => Boolean(channels.find((one) => one.id === id)?.archived)} notify={props.notify} onClear={() => setBulk([])} onDone={() => setBulk(null)} />
      )}
      {sx && <SectionDialogs t={t} sections={sx} pickables={pickables} />}
      {rowMenu.menu}
      <SidebarResizer label={t("sidebarWidth")} />
    </aside>
  );
}

