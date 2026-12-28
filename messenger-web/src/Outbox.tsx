// The page of drafts and sent: what the reader left unsent, what waits to be
// sent at a time, and the newest of what they sent, one a conversation or
// thread — each row's tools to act on it, and drafts picked to delete together
// (✎ Edit).
import { useEffect, useRef, useState, type ReactNode } from "react";

import { randomUUID } from "@leafen/shared-web/browserCrypto";

import { sayWhy } from "./act";
import { callMethod, nextCursor } from "./api";
import { AlikePlace, AT, ChannelWordsOf, MarkOf } from "./channelMark";
import { Confirm } from "./Confirm";
import { whyWords } from "./FailedLine";
import { letGo as letGoHeld } from "./deviceDrafts";
import { ForwardNamed } from "./ForwardsInBox";
import { OutboxFiles } from "./OutboxFiles";
import { ScheduledCommentRow } from "./ScheduledCommentRow";
import { useScheduledComments, whenOf } from "./scheduledComments";
import { itsTime, scheduleAnew, scheduleAt, sendScheduledNow, unschedule, type Scheduled } from "./scheduled";
import { sendFiles } from "./sendFiles";
import * as I from "./icons";
import { dayLabel } from "./Message";
import type { MessageHeld } from "./clientWire.generated";
import { heldWords } from "./messageHeld";
import { Faces, lineText, useNamesInLines, withEmoji } from "./mrkdwn";
import type { RawMessage } from "./raw";
import { ReadEnd } from "./ReadEnd";
import { useRead } from "./useRead";
import { useRetold } from "./useRetold";
import { wordsSaid } from "./wordsSaid";
import { CustomTime } from "./CustomTime";
import { whenLabel } from "./schedule";
import { Catch } from "./Under";
import { clearBox } from "./useAttachments";
import { isHere, keptAt, type Draft } from "./useDrafts";
import { goingFiles, partsOf, saidWithGiven, sharesFiles, type WaitingFile } from "./waitingFiles";
import { namedPlaces } from "./particles";
import type { Words } from "./words";
import { keep, useKept } from "./kept";
import { clockShape } from "./myPrefs";
import { mayCallAll } from "./askCall";
import { mayShare } from "./askShare";
import { HiddenFace, useCovered } from "./hidePeople";
import { Avatar } from "./ui";
import { useGivenTitle } from "./useTabTitle";

type Sent = { ts: string; channel: string; said: string; thread?: string };
type Tab = "drafts" | "scheduled" | "sent";

const CARD = "outbox-card";

export function Outbox(props: {
  t: Words;
  language: string;
  drafts: Draft[];
  // Until they are read, none is said to be there or not.
  draftsRead: boolean;
  scheduled: Scheduled[];
  // A place's name; a direct message's person, a group's count of people. gone: one the reader sees no more, which has none.
  placeName: (channel: string) => { name: string; isChannel: boolean; person?: { id: string; name: string }; count?: number; gone?: boolean };
  onOpen: (channel: string) => void;
  removeDraft: (id: string) => Promise<void>;
  // A message left here that wasn't sent, sent again (leftSends.ts).
  onSendAgain: (id: string) => void;
  // A scheduled message made a draft instead, in one step (useDrafts.ts).
  toDraft: (item: Scheduled) => Promise<{ ok: boolean; error?: string }>;
  reloadScheduled: () => Promise<void>;
  // A scheduled message opened to edit, in the "new message" view.
  onEditScheduled: (item: Scheduled) => void;
  // A new message started (from the empty scheduled tab).
  onCompose?: () => void;
  tab?: Tab;
  names: Record<string, string>;
}) {
  const { t, language } = props;
  const blocksOf = (draft: Draft) => (Array.isArray(draft.blocks) && draft.blocks.length > 0 ? JSON.stringify(draft.blocks) : undefined);
  // Why a row's move failed, shown under it; what was written stays where it was.
  const [failedRow, setFailedRow] = useState<{ id: string; why: string } | null>(null);
  // A move puts what was written in its new place first and lets the old
  // one go only once the server has it there: a refusal (too long, a
  // channel left, the line down) leaves it where it was, saying why.
  // Should letting the old place go be refused, both stay, the row saying why.
  type Answer = { ok: boolean; error?: string };
  const move = async (id: string, to: () => Promise<Answer>, letGo: () => Promise<Answer | void>) => {
    setFailedRow(null);
    const answer = await to();
    if (!answer.ok) {
      setFailedRow({ id, why: answer.error ?? "network" });
      return;
    }
    const gone = await letGo();
    await props.reloadScheduled();
    if (gone && !gone.ok) setFailedRow({ id, why: gone.error ?? "network" });
  };
  // A sent draft goes from the server's drafts as it is sent there, and is in its box no more, wherever that opens.
  const sendDraft = async (draft: Draft) => {
    const files = goingFiles(draft.files), said = saidWithGiven(draft.text, blocksOf(draft), draft.files), thread = draft.thread || undefined;
    if (sharesFiles(draft.files) && !(await mayShare("file", { channels: [draft.channel] }))) return;
    if (!(await mayCallAll(draft.text, draft.channel))) return;
    const pressed = Date.now();
    void move(
      draft.id,
      async () => {
        if (files.length === 0) return callMethod("chat.postMessage", { channel: draft.channel, ...said, ...(thread ? { thread_ts: thread } : {}), client_msg_id: randomUUID() });
        const why = await sendFiles(draft.channel, thread, said.text, said.blocks, files);
        return why ? { ok: false, error: why } : { ok: true };
      },
      // Its words kept on this device go with it: they are no draft again as the server is next told of those.
      async () => (clearBox(keptAt(draft)), void letGoHeld(keptAt(draft), pressed), isHere(draft.id) ? props.removeDraft(draft.id) : undefined),
    );
  };
  const scheduleDraft = async (draft: Draft, when: Date) => {
    if (sharesFiles(draft.files) && !(await mayShare("file", { channels: [draft.channel] }))) return;
    if (!(await mayCallAll(draft.text, draft.channel, true))) return;
    const to = { channel: draft.channel, thread: draft.thread || undefined };
    void move(draft.id, () => scheduleAt(to, { text: draft.text, blocks: blocksOf(draft), files: draft.files }, when), () => props.removeDraft(draft.id));
  };
  const sendScheduled = (item: Scheduled) =>
    itsTime(item) ? void props.reloadScheduled() : void move(item.id, () => sendScheduledNow(item).then((why) => (why ? { ok: false, error: why } : { ok: true })), async () => {});
  const reschedule = (item: Scheduled, when: Date) => void move(item.id, () => scheduleAnew(item, undefined, when), async () => {});
  // Off the list as it is pressed; one that couldn't be let go of is there again, saying why — at the corner to one who looks elsewhere by then.
  const [letGo, setLetGo] = useState<string[]>([]);
  const scheduled = props.scheduled.filter((item) => !letGo.includes(item.id));
  const cancel = async (item: Scheduled, toDraft: boolean) => {
    setFailedRow(null);
    setLetGo((now) => [...now, item.id]);
    const answer: Answer = await (toDraft ? props.toDraft(item) : unschedule(item)), error = answer.error ?? "network";
    if (answer.ok) return void props.reloadScheduled();
    // It went out meanwhile, or was let go of on another device: none to put back.
    const gone = error === "invalid_scheduled_message_id" || error === "already_sent";
    if (gone && itsTime(item)) sayWhy("already_sent");
    if (gone) return void props.reloadScheduled();
    setLetGo((now) => now.filter((id) => id !== item.id));
    if (listShown.current) setFailedRow({ id: item.id, why: error });
    else sayWhy(error);
    void props.reloadScheduled();
  };
  const [tab, setTab] = useState<Tab>(props.tab ?? "drafts");
  const listShown = useRef(false);
  useEffect(() => ((listShown.current = tab === "scheduled"), () => void (listShown.current = false)), [tab]);
  const comments = useScheduledComments();
  const waiting = scheduled.length + comments.length;
  const card = useKept(CARD) !== "closed";
  const [menu, setMenu] = useState("");
  // Drafts being picked to delete together, and asking before they go.
  const [picking, setPicking] = useState(false);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [asking, setAsking] = useState(false);
  // A draft's or a scheduled message's own delete, asked first.
  const [askDelete, setAskDelete] = useState<{ draft: Draft } | { item: Scheduled } | null>(null);
  // A draft's time to be sent picked, or a scheduled message's anew, in a window.
  const [timeFor, setTimeFor] = useState<{ draft: Draft } | { item: Scheduled } | null>(null);
  // The tab's title says the tab: drafts the page's own.
  useGivenTitle(tab === "scheduled" ? t("tabScheduled") : tab === "sent" ? t("sentTitle") : undefined);
  const pickOne = (id: string) =>
    setPicked((now) => {
      const next = new Set(now);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  const endPicking = () => {
    setPicking(false);
    setPicked(new Set());
  };
  const clock = new Intl.DateTimeFormat(language, clockShape());

  // A sent message's first words; of one without any, its file's name or the words it forwards, else what it holds.
  const sentLine = (item: Pick<RawMessage, "text" | "blocks" | "attachments">) => {
    const card = Array.isArray(item.attachments) ? (item.attachments as Record<string, unknown>[]).find((one) => one?.is_share === true) : undefined;
    const { held } = item as { held?: MessageHeld };
    const words = (one: { text?: string; blocks?: unknown }) => withEmoji(wordsSaid(one, props.names).trim().split("\n")[0]!);
    return words(item) || (typeof card?.text === "string" && words({ text: card.text })) || (held?.kind === "file" && held.count === 1 && held.name) || heldWords(t, held);
  };

  // What was sent, a page at a time to the last as the list reaches its
  // bottom, read from the first time its tab is opened: again as that comes
  // up, and as one on it is edited or deleted elsewhere.
  const openedSent = useRef(false);
  openedSent.current ||= tab === "sent";
  const sent = useRead<Sent>(openedSent.current ? "sent" : "", async (cursor) => {
    const answer = await callMethod("chat.sentMessages.list", cursor ? { cursor } : {});
    if (!answer.ok) return { why: answer.error };
    const items = answer.messages.map((item) => ({
      ts: item.ts,
      // Each comes with its conversation.
      channel: item.channel ?? "",
      said: sentLine(item),
      thread: item.thread_ts && item.thread_ts !== item.ts ? item.thread_ts : undefined,
    }));
    return { items, next: nextCursor(answer) };
  });
  useEffect(() => {
    if (tab === "sent" && sent.known) sent.reload();
  }, [tab]);
  useRetold((channel, ts) => sent.items.some((one) => one.channel === channel && one.ts === ts), () => sent.known && sent.reload());

  const when = (at: Date) => (at.toDateString() === new Date().toDateString() ? clock.format(at) : dayLabel(t, language, at));
  // As the box's line says it: today, tomorrow, or the day.
  const sendsAt = (at: Date) => t("sendAtLabel", { when: whenLabel(t, language, at) });

  useNamesInLines();
  const firstLine = (text: string) => lineText(text, props.names);
  const covered = useCovered();
  // A row's place (its icon — a channel's mark, a private one's lock
  // (channelMark.tsx), a person's face, a group's count — and name, a thread's
  // as its channel's) and the first line of its words under it.
  const place = (channel: string, words: string, thread?: string, files: WaitingFile[] = [], line = "") => {
    const { files: put, forwards } = partsOf(files);
    // What it forwards follows its words, or is named in their place.
    const text = words.trim() ? (forwards.length > 0 ? `${words}…` : words) : put.length > 0 ? t("filesInDraft", { count: put.length }) : words;
    const forward = !words.trim() && files.find((one) => one.forward);
    const where = props.placeName(channel);
    const said = thread && !where.gone ? t("threadOf", { channel: AT }) : AT;
    const face = where.person ? (covered(where.person.id) ? <HiddenFace size={36} /> : <Avatar name={where.person.name} size={36} id={where.person.id} />)
      : where.count ? <span className="m-group-avatar m-dms-avatar">{where.count}</span> : null;
    return (
      <>
        {face ?? <span className="m-outbox-icon">{where.isChannel ? <MarkOf id={channel} size={15} /> : where.gone ? <I.Compose size={16} /> : <I.Person size={16} />}</span>}
        <span className="m-outbox-text">
          <strong>
            {!where.isChannel ? said.replace(AT, where.name)
              : <><ChannelWordsOf id={channel} said={said} name={where.name} marking="always" hashIcon size={15} /><AlikePlace id={channel} /></>}
          </strong>
          <span>{forward ? <ForwardNamed t={t} card={forward.forward?.card} /> : <Faces text={line || firstLine(text)} />}</span>
          <OutboxFiles files={put} />
        </span>
      </>
    );
  };
  const tool = (label: string, icon: ReactNode, run: () => void) => (
    <button type="button" className="m-icon-button" aria-label={label} title={label} onClick={(event) => { event.stopPropagation(); run(); }}>
      {icon}
    </button>
  );
  return (
    <div className="m-outbox">
      <div className="m-header">
        <span className="m-title">{t("draftsSent")}</span>
        <div className="m-header-end">
          {picking ? (
            <>
              <button type="button" className={picked.size ? "m-red m-small-red" : "m-quiet-button"} disabled={!picked.size} onClick={() => setAsking(true)}>
                {t("delete")}
              </button>
              <button type="button" className="m-plain" onClick={endPicking}>{t("doneWord")}</button>
            </>
          ) : (
            tab === "drafts" &&
            props.drafts.length > 0 && (
              <button type="button" className="m-plain m-small" onClick={() => setPicking(true)}>
                <I.Compose size={14} />
                {t("edit")}
              </button>
            )
          )}
        </div>
      </div>
      {picking ? (
        <label className="m-pick-all">
          <input
            type="checkbox"
            checked={picked.size > 0}
            onChange={() => setPicked(picked.size === props.drafts.length ? new Set() : new Set(props.drafts.map((draft) => draft.id)))}
          />
          {picked.size ? t("selectedCount", { count: picked.size }) : t("selectAll")}
        </label>
      ) : (
      <div className="m-tabs" role="tablist">
        {([["drafts", t("tabDrafts"), props.drafts.length], ["scheduled", t("tabScheduled"), waiting], ["sent", t("tabSent"), 0]] as const).map(
          ([key, label, count]) => (
            <button key={key} type="button" role="tab" aria-selected={tab === key} className="m-tab" onClick={() => setTab(key)}>
              {label}
              {count > 0 && <span className="m-tab-count">{count}</span>}
            </button>
          ),
        )}
      </div>
      )}
      <div className="m-outbox-body">
        {card && (
          <div className="m-outbox-card">
            <div>
              <h2>{t("outboxTitle")}</h2>
              <p>{t("outboxText")}</p>
            </div>
            <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => keep(CARD, "closed")}>
              <I.Close size={18} />
            </button>
          </div>
        )}
        {tab === "drafts" && props.draftsRead && props.drafts.length === 0 && (
          <div className="m-outbox-empty">
            <span className="m-outbox-empty-art" aria-hidden="true">
              <I.Compose size={96} />
            </span>
            <h3>{t("draftsEmptyTitle")}</h3>
            <p>{t("draftsEmptyText")}</p>
            <button type="button" className="m-outline" onClick={props.onCompose}>{t("startNewMessage")}</button>
          </div>
        )}
        {tab === "drafts" && props.drafts.length > 0 && (
          <div className="m-channel-list" role="list">
            {props.drafts.map((draft) => (
              <div key={draft.id} className={picking ? "m-outbox-picking" : undefined}>
              {picking && <input type="checkbox" aria-label={firstLine(draft.text)} checked={picked.has(draft.id)} onChange={() => pickOne(draft.id)} />}
              <div role="listitem" className="m-channel-item" onClick={() => (picking ? pickOne(draft.id) : props.onOpen(draft.channel))}>
                {place(draft.channel, draft.text, draft.thread, draft.files)}
                {failedRow?.id === draft.id && <span className="m-outbox-failed" role="alert">{whyWords(t, failedRow.why)}</span>}
                {draft.left && <span className={draft.left === "not" ? "m-outbox-failed" : "m-outbox-waits"}>{t(draft.left === "not" ? "leftNotSent" : "leftSending")}</span>}
                <span className="m-outbox-when">{when(new Date(draft.updated * 1000))}</span>
                {!picking && draft.left === "not" && <span className="m-outbox-tools m-pick">
                  {tool(t("delete"), <I.Trash size={16} />, () => void props.removeDraft(draft.id))}
                  {tool(t("leftSendAgain"), <I.Send size={16} />, () => props.onSendAgain(draft.id))}
                </span>}
                {!picking && !draft.left && <span className="m-outbox-tools m-pick">
                  {tool(t("deleteDraft"), <I.Trash size={16} />, () => setAskDelete({ draft }))}
                  {tool(t("editDraft"), <I.Compose size={16} />, () => props.onOpen(draft.channel))}
                  {tool(t("scheduleMessage"), <I.Clock size={16} />, () => setTimeFor({ draft }))}
                  {tool(t("sendMessage"), <I.Send size={16} />, () => sendDraft(draft))}
                </span>}
              </div>
              </div>
            ))}
          </div>
        )}
        {tab === "scheduled" && waiting === 0 && (
          <div className="m-outbox-empty">
            <span className="m-outbox-empty-art" aria-hidden="true">
              <I.Clock size={96} />
            </span>
            <h3>{t("scheduledEmptyTitle")}</h3>
            <p>{t("scheduledEmptyText")}</p>
            <button type="button" className="m-outline" onClick={props.onCompose}>{t("startNewMessage")}</button>
          </div>
        )}
        {tab === "scheduled" && waiting > 0 && (
          <div className="m-channel-list" role="list">
            {[...comments.map((one) => ({ at: whenOf(one), row: <ScheduledCommentRow key={one.id} t={t} language={language} one={one} words={<Faces text={firstLine(one.text)} />} /> })),
              ...scheduled.map((item) => ({ at: item.at, row: (
              <div key={item.id} role="listitem" className="m-channel-item" onClick={() => props.onEditScheduled(item)}>
                {place(item.channel, item.text, item.thread, item.files)}
                {failedRow?.id === item.id && <span className="m-outbox-failed" role="alert">{whyWords(t, failedRow.why)}</span>}
                <span className="m-outbox-when">{sendsAt(item.at)}</span>
                <span className="m-outbox-tools m-pick">
                  {tool(t("editMessage"), <I.Compose size={16} />, () => props.onEditScheduled(item))}
                  {tool(t("reschedule"), <I.Clock size={16} />, () => setTimeFor({ item }))}
                  {tool(t("sendMessage"), <I.Send size={16} />, () => sendScheduled(item))}
                  {tool(t("moreActions"), <I.Kebab size={16} />, () => setMenu(menu === `more-${item.id}` ? "" : `more-${item.id}`))}
                  {menu === `more-${item.id}` && <Catch onClose={() => setMenu("")} />}
                  {menu === `more-${item.id}` && (
                    <div className="m-menu m-pick-menu m-pick-right" role="menu">
                      <button type="button" role="menuitem" onClick={(event) => { event.stopPropagation(); setMenu(""); void cancel(item, true); }}>
                        <span>{t("cancelToDraft")}</span>
                      </button>
                      <button type="button" role="menuitem" className="m-danger-item" onClick={(event) => { event.stopPropagation(); setMenu(""); setAskDelete({ item }); }}>
                        <span>{t("deleteMessagePlain")}</span>
                      </button>
                    </div>
                  )}
                </span>
              </div>
              ) }))].sort((one, other) => one.at.getTime() - other.at.getTime()).map(({ row }) => row)}
          </div>
        )}
        {tab === "sent" && (
          <div>
            {byDay(sent.items).map(({ day, items }) => (
              <section key={day.toDateString()}>
                <h3 className="m-outbox-day">{dayLabel(t, language, day)}</h3>
                <div role="list" className="m-outbox-sent">
                  {items.map((item) => (
                    <div key={`${item.channel}-${item.ts}`} role="listitem" className="m-channel-item" onClick={() => props.onOpen(item.channel)}>
                      {place(item.channel, "", item.thread, [], item.said)}
                      <span className="m-outbox-when">{clock.format(new Date(Number(item.ts) * 1000))}</span>
                    </div>
                  ))}
                </div>
              </section>
            ))}
            <ReadEnd t={t} read={sent} words={t("listFailed")} />
          </div>
        )}
      </div>
      {timeFor && <CustomTime t={t} language={language} maxDays={120} start={"item" in timeFor ? timeFor.item.at : undefined} onClose={() => setTimeFor(null)}
        onPick={(when) => (setTimeFor(null), "draft" in timeFor ? void scheduleDraft(timeFor.draft, when) : reschedule(timeFor.item, when))} />}
      {askDelete && <AskDelete t={t} ask={askDelete} placeName={props.placeName} onClose={() => setAskDelete(null)}
        onDelete={() => ("draft" in askDelete ? void props.removeDraft(askDelete.draft.id) : void cancel(askDelete.item, false))}
        onToDraft={"item" in askDelete ? () => void cancel(askDelete.item, true) : undefined} />}
      {asking && (
        <Confirm
          t={t}
          title={t("deleteDraftsTitle", { count: picked.size })}
          help={t("deleteDraftsHelp", { count: picked.size })}
          yes={t("delete")}
          danger
          onClose={() => setAsking(false)}
          onYes={() => {
            setAsking(false);
            for (const id of picked) void props.removeDraft(id);
            endPicking();
          }}
        />
      )}
    </div>
  );
}

// What was sent, a day at a time.
function byDay(sent: Sent[]): { day: Date; items: Sent[] }[] {
  const days: { day: Date; items: Sent[] }[] = [];
  for (const item of sent) {
    const day = new Date(Number(item.ts) * 1000);
    if (days.at(-1)?.day.toDateString() === day.toDateString()) days.at(-1)!.items.push(item);
    else days.push({ day, items: [item] });
  }
  return days;
}

// Asking before a draft or a scheduled message goes: where it was for, in bold;
// a scheduled one may be kept as a draft instead.
function AskDelete(props: {
  t: Words;
  ask: { draft: Draft } | { item: Scheduled };
  placeName: (channel: string) => { name: string; isChannel: boolean };
  onClose: () => void;
  onDelete: () => void;
  onToDraft?: () => void;
}) {
  const { t, ask, onClose } = props;
  const draft = "draft" in ask;
  const where = props.placeName(draft ? ask.draft.channel : ask.item.channel);
  const toDraft = props.onToDraft;
  return (
    <Confirm t={t} title={t(draft ? "deleteDraftTitle" : "deleteScheduledTitle")} yes={t(draft ? "deleteDraftButton" : "delete")} danger onClose={onClose}
      aside={toDraft && { label: t("saveAsDraftButton"), onClick: () => (onClose(), toDraft()) }} onYes={() => (onClose(), props.onDelete())}>
      <p>{namedPlaces({
        place: <strong>{where.isChannel ? <ChannelWordsOf id={draft ? ask.draft.channel : ask.item.channel} said={`# ${AT}`} name={where.name} /> : where.name}</strong>,
      }, (at) => t(draft ? "deleteDraftHelp" : "deleteScheduledHelp", at))}</p>
    </Confirm>
  );
}
