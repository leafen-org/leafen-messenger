// A new message: whom it goes to (people, or a channel, as chips, offered by
// where the reader was lately), what their conversation already holds — a group's only when it is there — a name for a
// group (optional), and the box to write in. Sending opens, or makes, the
// direct message or the group direct message of those people, posts there and
// then names the group.
import { useCallback, useContext, useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent } from "react";
import { randomUUID } from "@leafen/shared-web/browserCrypto";
import { fieldEnter, fieldGivesUp, imeComposing } from "@leafen/shared-web/fieldKeyBoundary";
import { nameHolds, soNamedFirst } from "@leafen/shared-web/soNamed";
import { useActsIn } from "./adminPlaces";
import { OutsideDM } from "./OutsideDM";

import { act } from "./act";
import { caretToEnd } from "./boxWords";
import { callMethod, failure } from "./api";
import { useCallable } from "./callable";
import { starConversation } from "./channelDrawn";
import { MarkOf, useChannelLocked } from "./channelMark";
import { useChannelMay } from "./accountMay";
import { PARTED, useChannelRules } from "./channelRules";
import { FRESH, stepped, type Chosen } from "./chosenRow";
import { Composer } from "./Composer";
import { toDay } from "./dayJump";
import { NEW_MESSAGE } from "./deviceDrafts";
import { ReadFailed, whyWords } from "./FailedLine";
import { GroupWelcome } from "./GroupName";
import type { Channel, Conversation, Group, Person } from "./Frame";
import { useChipPick } from "./chipPick";
import { Namesake } from "./Namesake";
import * as I from "./icons";
import { JoinCard } from "./JoinCard";
import { broadcast } from "./liveBus";
import type { Jump } from "./listPlaces";
import type { MessageActions } from "./Message";
import { MessageList } from "./MessageList";
import { useNewMessageKept } from "./newMessageKept";
import { useLookedAtLive } from "./newMessageLive";
import { useNarrow } from "./phone";
import { PresenceMark } from "./Presence";
import { readRecent } from "./QuickSearch";
import { shownOf, type RawChannel, type RawMessage } from "./raw";
import { scheduleAt, type Said, type WaitingAt } from "./scheduled";
import { sendFiles, type SentFile } from "./sendFiles";
import { shutBar } from "./shutBar";
import type { SlashBox } from "./slash";
import { peopleNames } from "./sidebar";
import { SavedWhen, ToEnd } from "./ToLine";
import { Avatar, IconButton } from "./ui";
import type { WaitingFile } from "./useAttachments";
import type { Draft } from "./useDrafts";
import { useHistory } from "./useHistory";
import { useWhoIsIn } from "./useMembers";
import { PeopleContext } from "./usePeople";
import { useFrontline, useGuest } from "./guest";
import { Welcome } from "./Welcome";
import type { Words } from "./words";
import { sought } from "./nameMatch";
import { allNames, calledBy } from "./peopleNames";
import { noted } from "./namesSaid";
import "./newMessage.css";

const quiet: MessageActions = { me: "", onReact: () => undefined, onEdit: () => undefined, onDelete: () => undefined, onPin: () => undefined, onSave: () => undefined };

// How many places are offered at a time; the rest are found by name.
const MOST_OFFERED = 50;
type Offered = { channel: Channel } | { group: Group } | { person: Person };
const idOf = (row: Offered) => ("channel" in row ? row.channel.id : "group" in row ? row.group.id : row.person.id);
const latestOf = (row: Offered) => ("channel" in row ? row.channel.latest : "group" in row ? row.group.latest : row.person.latest) ?? 0;

export function NewMessage(props: {
  t: Words;
  language: string;
  workspace: string;
  me: Person;
  people: Person[];
  channels: Channel[];
  groups: Group[];
  names: Record<string, string>;
  onOpen: (conversation: Conversation) => void;
  // A channel as the workspace has it, and that read again.
  rawOf: (id: string) => RawChannel | undefined;
  onChanged: () => void;
  onCopy: (text: string, said: string) => void;
  // The reader's drafts, once they are read.
  drafts?: Record<string, Draft>;
  // Which asking for it this is: each comes to its field, with what it offers.
  asked: object;
  // Closing it, where it stands beside the direct messages' list: its ✕, and Esc with its list closed.
  onClose?: () => void;
  onSent: (conversation: Conversation) => void;
  onSendIn: (conversation: Conversation, text: string, blocks?: string) => void;
  // What the reader has waiting to be sent in each conversation, reading that again, and the page of all of it.
  later: { scheduled: WaitingAt; onScheduled: () => unknown; onSeeScheduled: () => void };
  // What "/" lists and runs.
  slash: SlashBox;
  // Words left here unsent, kept as a draft where they were going.
  saveDraft: (channel: string, thread: string, text: string, blocks: string, files: WaitingFile[]) => Promise<boolean>;
}) {
  const { t, language, names } = props;
  const phone = useNarrow();
  const [chosen, setChosen] = useState<Person[]>([]);
  // The channel it goes to, alone, as it stands now; gone from the reader (deleted, or taken out of a private one), it is no place to write to.
  const [channelID, setChannelID] = useState("");
  const raw = channelID ? props.rawOf(channelID) : undefined;
  const channel = raw ? {
    kind: "channel" as const, id: raw.id, name: raw.name ?? "", members: raw.num_members ?? 0, member: Boolean(raw.is_member), topic: raw.topic?.value, archived: raw.is_archived, frozen: raw.is_frozen,
  } : null;
  useEffect(() => {
    if (channelID && !raw) setChannelID("");
  }, [channelID, !raw]);
  const brings = useChannelMay(useActsIn(channelID));
  const nobody = chosen.length === 0 && !channel;
  const cameBack = useRef(false);
  const kept = useNewMessageKept({
    chosen, channel: channelID, people: props.people, isChannel: (id) => Boolean(props.rawOf(id)), drafts: props.drafts, saveDraft: props.saveDraft,
    // Whom it was going to as it was left: the reader is still at the field.
    comeBack: (people, back) => (setChosen(people), setChannelID(back), (cameBack.current = back !== "")),
    begun: () => query !== "" || Boolean(view.current?.querySelector(".m-editor")?.textContent?.replace(/\u200b/g, "")),
  });
  const [groupName, setGroupName] = useState("");
  const [query, setQuery] = useState("");
  const [listing, setListing] = useState(true);
  const [chosenRow, setChosenRow] = useState<Chosen>(FRESH);
  const lit = (index: number) => () => setChosenRow((now) => (now.at === index && now.lit ? now : { at: index, lit: true }));
  // The conversation shown below, read the one way a conversation is read
  // (newest page, then older ones scrolling up; its beginning only at its
  // first message).
  const [previewID, setPreviewID] = useState<string | null>(null);
  const previewRef = useRef<string | null>(null);
  const [jump, setJump] = useState<Jump>();
  const shown = useCallback((raw: RawMessage) => shownOf(raw, names), [names]);
  const preview = useHistory(
    shown,
    useCallback(() => previewRef.current ?? undefined, []),
  );
  useLookedAtLive(preview, previewRef, props.me, shown);

  const { wanted, sign, written } = sought(query);
  const profiles = useContext(PeopleContext);
  // Matched by name, or by their whole email.
  const people = sign === "#" ? [] : props.people.filter((person) =>
    calledBy(person, wanted) || (profiles.users[person.id]?.profile?.email ?? "").toLowerCase() === wanted);
  const channels = chosen.length > 0 || sign === "@" ? [] : props.channels.filter((one) => one.id !== channelID && nameHolds(one.name, wanted));
  const groups = chosen.length > 0 || sign === "@" ? [] : props.groups.filter((group) => !group.hidden && nameHolds(group.name || peopleNames(group.people), wanted));
  // Where the reader was last first, then where something was said last.
  const [lately] = useState(() => readRecent().flatMap((one) => (one.kind === "conversation" ? [one.id] : [])));
  const when = (row: Offered) => (lately.includes(idOf(row)) ? lately.indexOf(idOf(row)) : lately.length);
  const all = [...people.map((person): Offered => ({ person })), ...groups.map((group): Offered => ({ group })), ...channels.map((channel): Offered => ({ channel }))]
    // Of those found by name, a group comes after its people.
    .sort((a, b) => (wanted ? Number("group" in a) - Number("group" in b) : 0) || when(a) - when(b) || latestOf(b) - latestOf(a));
  const rows = soNamedFirst(all, written, (row) => ("person" in row ? allNames(row.person) : "group" in row ? row.group.name : row.channel.name)).slice(0, MOST_OFFERED);
  // An email no one here has: someone of another organization, asked to
  // direct messages, or a coworker, invited to the workspace.
  const email = rows.length === 0 && /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(query.trim()) ? query.trim() : "";
  const [outsider, setOutsider] = useState("");
  // Someone with it found — here, or of a connected organization who lets
  // people find them by email — comes first.
  // One who has it nowhere is no one found; a look that failed is said, with
  // a try again, where who has it would be.
  const [byEmail, setByEmail] = useState<{ email: string; person?: Person; why?: string } | null>(null);
  const [lookAgain, setLookAgain] = useState(0);
  // Typed, it is looked for once typing pauses; asked again, at once.
  const atOnce = useRef(false);
  useEffect(() => {
    if (!email) return;
    let alive = true;
    const wait = atOnce.current ? 0 : 400;
    atOnce.current = false;
    const timer = window.setTimeout(() => void callMethod("users.lookupByEmail", { email }).then((answer) => {
      if (!alive) return;
      if (!answer.ok) return setByEmail(answer.error === "users_not_found" ? null : { email, why: answer.error });
      const user = answer.user;
      setByEmail({ email, person: { id: user.id, name: user.profile?.display_name || user.real_name || user.name || email } });
    }), wait);
    return () => {
      alive = false;
      window.clearTimeout(timer);
    };
  }, [email, lookAgain]);
  const foundByEmail = byEmail && byEmail.email === email ? byEmail.person ?? null : null;
  const lookFailed = byEmail && byEmail.email === email ? byEmail.why ?? "" : "";
  // A guest neither invites nor starts a conversation with another organization, a frontline member no conversation
  // across either (guest.ts).
  const guest = useGuest();
  const frontline = useFrontline();
  const emailRows = foundByEmail
    ? [() => choose({ person: foundByEmail })]
    : guest || frontline ? [] : [() => setOutsider(email), () => broadcast({ type: "open_invite", emails: email })];

  // Their conversation so far, shown below: one person's, or the group's when
  // it is there (asked without making it).
  const only = chosen.length === 1 ? chosen[0] : null;
  const chosenKey = chosen.map((person) => person.id).join(",");
  const targetKey = channelID || chosenKey;
  // Why their conversation couldn't be asked about ("" for nothing wrong),
  // said where it would be, with a try again.
  const [previewFailed, setPreviewFailed] = useState("");
  // It may only stay to be read: parted by a barrier, or their organization disconnected.
  // One that goes on as it is opened to be written in is only that.
  const rules = useChannelRules(previewID ?? undefined), stays = rules.mayReopen ? "" : rules.stays;
  const [askAgain, setAskAgain] = useState(0);
  useEffect(() => {
    previewRef.current = null;
    setPreviewID(null);
    setPreviewFailed("");
    if (channelID) {
      previewRef.current = channelID;
      setPreviewID(channelID);
      return void preview.first(channelID);
    }
    if (!chosenKey) return;
    let alive = true;
    void callMethod("conversations.open", { users: chosenKey, ...(chosen.length > 1 ? { prevent_creation: "true" } : {}) }).then((opened) => {
      if (!alive) return;
      if (!opened.ok) return setPreviewFailed(opened.error);
      // A group not there yet has nothing to show but its welcome.
      const id = opened.channel?.id;
      if (!id) return;
      previewRef.current = id;
      setPreviewID(id);
      void preview.first(id);
    });
    return () => {
      alive = false;
    };
  }, [targetKey, askAgain]);

  // The box as it is gone on to from the field: after what is written there.
  const view = useRef<HTMLDivElement>(null);
  const toBox = () => {
    const box = view.current?.querySelector<HTMLElement>(".m-editor");
    box?.focus();
    if (box?.textContent) caretToEnd(box);
  };
  function choose(row: Offered) {
    // A group there already opens.
    if ("group" in row) return props.onOpen({ kind: "group", id: row.group.id, people: row.group.people, name: row.group.name });
    // A channel is all it goes to, in place of what was chosen; the message is written next.
    if ("channel" in row) (setChannelID(row.channel.id), setListing(false));
    else (setChannelID(""), setChosen((now) => (now.some((person) => person.id === row.person.id) ? now : [...now, row.person])));
    setQuery("");
    setChosenRow(FRESH);
  }
  useEffect(() => {
    if (channelID && !cameBack.current) toBox();
    cameBack.current = false;
  }, [channelID]);

  // The field's keys: ↑↓ through what it offers, Enter — or Tab, on to what is written next — picks it.
  const offers = listing && (email ? emailRows.length : query || nobody ? rows.length : 0);
  const pickRow = () => (rows.length ? choose(rows[Math.min(chosenRow.at, rows.length - 1)]!) : emailRows[Math.min(chosenRow.at, emailRows.length - 1)]?.());
  const chips = useChipPick(channel ? 1 : chosen.length, (at) => (channel ? setChannelID("") : setChosen((now) => now.filter((_, other) => other !== at))));
  const onKey = (event: KeyboardEvent<HTMLInputElement>) => {
    if (chips.keys(event) || imeComposing(event)) return;
    const plain = !event.shiftKey && !event.metaKey && !event.ctrlKey && !event.altKey;
    if (event.key === "ArrowDown" && offers) setChosenRow((now) => stepped(now, 1, offers));
    else if (event.key === "ArrowUp" && offers) setChosenRow((now) => stepped(now, -1, offers));
    else if ((fieldEnter(event) || (event.key === "Tab" && plain)) && offers) (pickRow(), setListing(false));
    else if (event.key === "Tab" && plain && !nobody) toBox();
    else if (event.key === "Escape" && offers) setListing(false);
    else if (fieldGivesUp(event) && props.onClose) props.onClose();
    else return;
    event.preventDefault();
  };
  const field = useRef<HTMLInputElement>(null);
  useEffect(() => (setListing(true), field.current?.focus()), [props.asked]);
  // The line chosen by the arrows stays in sight.
  const list = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (chosenRow.lit) list.current?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: "nearest" });
  }, [chosenRow]);

  async function send(text: string, blocks?: string, files: SentFile[] = []): Promise<string | null> {
    if (nobody) return "no_recipient";
    // Its conversation known already, the reader is in it at once, the message there (outgoing.ts).
    const known = previewRef.current;
    if (known && files.length === 0 && !(chosen.length > 1 && groupName.trim())) {
      kept.sent();
      props.onSendIn(channel ?? (chosen.length === 1 ? { kind: "dm", id: known, person: chosen[0] } : { kind: "group", id: known, people: chosen }), text, blocks);
      return null;
    }
    const { id, why: shut } = await opened();
    if (!id) return shut;
    if (files.length > 0) {
      const why = await sendFiles(id, undefined, text, blocks, files, undefined, false, true);
      if (why) return why;
    } else {
      const posted = await callMethod("chat.postMessage", { channel: id, text, ...(blocks ? { blocks } : {}), client_msg_id: randomUUID(), keep_draft: "true" });
      if (!posted.ok) return posted.error;
    }
    return await went(id);
  }

  // The conversation with them, there already or begun; the channel is.
  async function opened(): Promise<{ id: string; why: string }> {
    if (channel) return { id: channel.id, why: "" };
    const answer = await callMethod("conversations.open", { users: chosen.map((person) => person.id).join(",") });
    const id = answer.ok ? answer.channel?.id ?? "" : "";
    return { id, why: id ? "" : answer.ok ? "channel_not_found" : answer.error };
  }

  // Sent, now or later, the reader is in the conversation, named as it was here.
  async function went(id: string): Promise<null> {
    kept.sent();
    const name = chosen.length > 1 ? groupName.trim() : "";
    if (name) await act("conversations.rename", { channel: id, name });
    props.onSent(channel ?? (chosen.length === 1 ? { kind: "dm", id, person: chosen[0] } : { kind: "group", id, people: chosen, name: name || undefined }));
    return null;
  }

  async function schedule(said: Said, at: Date): Promise<string | null> {
    if (nobody) return "no_recipient";
    const { id, why: shut } = await opened();
    if (!id) return shut;
    const why = failure(await scheduleAt({ channel: id }, said, at));
    if (why) return why;
    void props.later.onScheduled();
    return await went(id);
  }

  const rowClass = (index: number) => (index === chosenRow.at && chosenRow.lit ? "m-suggest-row m-suggest-lit" : "m-suggest-row");
  const enter = (index: number) => index === chosenRow.at && !chosenRow.lit && <span className="m-suggest-enter">{t("enterKey")}</span>;
  const inside = useWhoIsIn(channel), locked = useChannelLocked(channelID);
  const waiting = Boolean(channel && !channel.archived && props.channels.some((one) => one.id === channel.id && one.waits));
  // Its beginning, but for a template: one is put up on the channel's own screen.
  const welcome = channel ? (
    <Welcome t={t} language={language} current={channel} me={props.me.id} names={names} app="" posts={false} waiting={waiting} />
  ) : only ? (
    <div className="m-welcome m-dm-welcome">
      <Avatar name={only.name} size={72} id={only.id} />
      <h2>{only.name}</h2>
      <p>{t("dmIntro", { name: `@${only.name}` })}</p>
      <button type="button" className="m-outline" onClick={() => profiles.open?.(only.id)}>{t("viewProfile")}</button>
    </div>
  ) : (
    <GroupWelcome t={t} language={language} people={chosen} />
  );
  const target: Conversation | null = channel ??
    (chosen.length === 0 ? null : chosen.length === 1
        ? { kind: "dm", id: previewID ?? "", person: chosen[0] }
        : // A group there already reads by its people in name order, as its own screen does.
          { kind: "group", id: previewID ?? "", people: previewID ? [...chosen].sort((a, b) => a.name.localeCompare(b.name, language)) : chosen });
  // Where nothing may be written — or not until it is joined — why, in the box's place; what is written waits behind it.
  const shut = channel
    ? shutBar({
        t, current: channel, rules, locked, waiting, archived: false, left: false, outside: !channel.member,
        onUnarchive: brings("unarchive_channel") ? () => void act("conversations.unarchive", { channel: channel.id }).then((done) => void (done && props.onChanged())) : undefined,
      }) ?? (channel.member ? null : (
        <JoinCard t={t} channel={channel.id} name={channel.name} outsiders={inside} names={names}
          onJoin={(until) => void act("conversations.join", { channel: channel.id, ...(until ? { until: String(until) } : {}) }).then((done) => void (done && props.onChanged()))} />
      ))
    : stays || previewFailed === PARTED ? <div className="m-archived-bar">{stays ? t(stays === "parted" ? "partedBar" : stays === "left" ? "deactivatedBar" : "endedBar") : whyWords(t, PARTED)}</div> : null;
  // Joined, or brought back, the box is there again to be written in.
  const closed = Boolean(shut);
  useEffect(() => {
    if (!closed && !nobody && document.activeElement === document.body) toBox();
  }, [closed]);
  const callable = useCallable(props.people, target);
  // "/" runs its commands on the conversation it goes to, the reader still here.
  const slash = target && previewID ? props.slash.in?.(target, {
    left: props.onChanged,
    star: () => void starConversation(previewID, true),
    details: (tab) => broadcast({ type: "open_details", conversation: target, tab }),
  }) : undefined;

  return (
    <div className="m-compose" ref={view}>
      <div className="m-header">
        <span className="m-title">{t("newMessage")}</span>
        {!nobody && <SavedWhen t={t} language={language} at={kept.savedAt} />}
        {props.onClose && <span className="m-header-end"><IconButton label={t("close")} onClick={props.onClose}><I.Close size={18} /></IconButton></span>}
      </div>
      {/* The list is the field's: gone as the keys go on to the message, and back with them. */}
      <div className="m-to" onBlur={(event) => document.hasFocus() && !event.currentTarget.contains(event.relatedTarget) && setListing(false)}>
        <span className="m-to-label">{t("to")}</span>
        {channel && (
          <span className="m-chip" {...chips.chip(0)}>
            <MarkOf id={channel.id} known={raw?.is_private} size={16} />
            <span className="m-chip-name" title={channel.name}>{channel.name}</span>
            <button type="button" aria-label={t("close")} onClick={() => (setChannelID(""), field.current?.focus())}>
              <I.Close size={14} />
            </button>
          </span>
        )}
        {chosen.map((person, index) => (
          <span key={person.id} className="m-chip" {...chips.chip(index)}>
            <Avatar name={person.name} size={20} id={person.id} />
            <span className="m-chip-name">{person.name}</span>
            <Namesake id={person.id} />
            <button
              type="button"
              aria-label={t("close")}
              onClick={() => setChosen((now) => now.filter((other) => other.id !== person.id))}
            >
              <I.Close size={14} />
            </button>
          </span>
        ))}
        <input
          ref={field}
          autoFocus
          value={query}
          placeholder={nobody ? t(phone ? "toPlaceholderShort" : "toPlaceholder") : ""}
          onFocus={() => setListing(true)}
          onChange={(event) => {
            setQuery(event.target.value);
            setListing(true);
            setChosenRow(FRESH);
          }}
          onClick={() => setListing(true)}
          {...chips.words}
          onKeyDown={onKey}
        />
        {target && previewID && <ToEnd t={t} current={target} me={props.me} names={names} inside={inside} onCopy={props.onCopy} />}
        {listing && email && (
          <div className="m-to-list" role="listbox">
            {foundByEmail ? (
              <button type="button" role="option" tabIndex={-1} aria-selected={chosenRow.at === 0} className={rowClass(0)} onMouseMove={lit(0)}
                onClick={() => choose({ person: foundByEmail })}>
                <Avatar name={foundByEmail.name} size={20} id={foundByEmail.id} />
                <strong>{foundByEmail.name}</strong>
                <span className="m-suggest-dim">{email}</span>
                {enter(0)}
              </button>
            ) : lookFailed ? (
              <ReadFailed t={t} why={lookFailed} words={t("emailLookupFailed", { email })} onRetry={() => ((atOnce.current = true), setLookAgain((now) => now + 1))} />
            ) : (
              <div className="m-suggest-head">{t("noMatchIn", { team: props.workspace, email })}</div>
            )}
            {!foundByEmail && !guest && ([
              { word: t("outsiderRow"), hint: t("outsiderRowHint"), icon: <I.LinkIcon size={18} /> },
              { word: t("coworkerRow"), hint: t("coworkerRowHint", { team: props.workspace }), icon: <I.PersonPlus size={18} /> },
            ]).map(({ word, hint, icon }, index) => {
              return (
              <button key={word} type="button" role="option" tabIndex={-1} aria-selected={index === chosenRow.at} className={`${rowClass(index)} m-suggest-two`}
                onMouseMove={lit(index)} onClick={() => emailRows[index]()}>
                {icon}
                <span><strong>{word}</strong><span className="m-suggest-dim">{hint}</span></span>
                {enter(index)}
              </button>
              );
            })}
          </div>
        )}
        {outsider && <OutsideDM t={t} email={outsider} onClose={() => (setOutsider(""), setQuery(""))} />}
        {listing && (query || nobody) && rows.length > 0 && (
          <div className="m-to-list" role="listbox" ref={list}>
            {rows.map((row, index) => (
              <button key={idOf(row)} type="button" role="option" tabIndex={-1} aria-selected={index === chosenRow.at} className={rowClass(index)}
                onMouseDown={(event) => event.preventDefault()} onMouseMove={lit(index)} onClick={() => choose(row)}>
                {"channel" in row ? <MarkOf id={row.channel.id} known={row.channel.isPrivate} size={16} />
                  : "group" in row ? <span className="m-group-avatar">{row.group.people.length}</span> : <Avatar name={row.person.name} size={20} id={row.person.id} />}
                <strong>{"channel" in row ? row.channel.name : "group" in row ? row.group.name || peopleNames(row.group.people) : row.person.name}</strong>
                {"person" in row && <Namesake id={row.person.id} />}
                {"person" in row && row.person.me && <span className="m-suggest-dim">{noted("", t("you"))}</span>}
                {"person" in row && !row.person.bot && <PresenceMark t={t} id={row.person.id} size={16} />}
                {enter(index)}
              </button>
            ))}
          </div>
        )}
      </div>
      {chosen.length > 1 && (
        <label className="m-to m-name-row">
          <span className="m-to-label">{t("nameLabel")}</span>
          <input value={groupName} maxLength={80} placeholder={t("namePlaceholder")} onChange={(event) => setGroupName(event.target.value)} />
        </label>
      )}
      {previewID ? (
        <MessageList
          t={t}
          language={language}
          channelName={channel ? channel.name : only ? only.name : peopleNames(chosen)}
          welcome={welcome}
          messages={preview.messages}
          start={preview.start}
          failure={preview.failure}
          onOlder={preview.loadOlder}
          behind={preview.behind}
          onNewer={preview.loadNewer}
          jump={jump}
          onDay={(day) => void toDay(previewID, day, {
            within: ".m-view", stays: () => previewRef.current === previewID, newest: () => preview.newest(previewID),
            go: (ts, under) => (setJump((now) => ({ ts, n: (now?.n ?? 0) + 1, day: under })), void preview.around(previewID, ts)),
          })}
          actions={quiet}
          names={names}
          scrollKey={previewID}
        />
      ) : previewFailed && previewFailed !== PARTED ? (
        <div className="m-messages">
          {welcome}
          <ReadFailed t={t} why={previewFailed} words={t("readFailed")} onRetry={() => setAskAgain((now) => now + 1)} />
        </div>
      ) : chosen.length > 1 || previewFailed ? (
        <div className="m-messages">{welcome}</div>
      ) : (
        <div className="m-compose-empty">
          <h2>💡 {t("composeTitle")}</h2>
          <p>
            {t("composeHelp")} <span className="m-link-text">{t("composeInvite")}</span>
          </p>
        </div>
      )}
      {shut}
      <div style={{ display: shut ? "none" : "contents" }}><Composer
        t={t}
        language={language}
        current={target ?? { kind: "group", id: "", people: [] }}
        people={callable}
        placeholder={target ? undefined : t("newMessagePlaceholder")}
        place={NEW_MESSAGE}
        draft={kept.left?.blocks ? JSON.parse(kept.left.blocks) : undefined}
        draftFiles={kept.left?.files}
        names={names}
        onDraft={kept.onDraft} onTyped={kept.onTyped}
        onSend={(text, _also, blocks) => send(text, blocks)}
        onSendFiles={(text, blocks, files) => send(text, blocks, files)}
        onSchedule={schedule}
        slash={slash}
        scheduled={previewID ? props.later.scheduled[`${previewID}|`] : undefined} onSeeScheduled={props.later.onSeeScheduled}
      /></div>
    </div>
  );
}
