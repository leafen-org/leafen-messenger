// A found message, a card: its sender, where it is and when, the first line of
// its words drawn as in the conversation with the searched ones lit (Folded.tsx),
// the files and reactions on it and how many answered it. Pressing it opens it
// beside the results — its thread, for one answered or a reply —; with the
// pointer on it, a message's tools and its ⋮ by the same rules as where it stands
// (FoundTools.tsx), what is done by them shown on the card at once. A link in it
// goes where it leads, and its sender's name opens who, or what, it is.
import { useContext, useLayoutEffect, useMemo, useState } from "react";

import { startOfDay } from "../Calendar";
import { AlikePlace, AT, ChannelWords, MarkOf } from "../channelMark";
import { conversationLine } from "../conversationLine";
import { openFile } from "../fileOpening";
import { SmallPicture } from "../FilePicture";
import type { Conversation } from "../Frame";
import * as I from "../icons";
import { KitPlaceContext } from "../kit/screen";
import type { MessageActions, ShownMessage } from "../Message";
import type { Change, InPlace } from "../messageActions";
import { menuAsked } from "../messageRows";
import { useRights } from "../messageRights";
import type { Asked } from "../MessageTools";
import { MrkdwnText, RichBlocks } from "../MessageText";
import { useNamesInLines } from "../mrkdwn";
import { clockShape } from "../myPrefs";
import { useHold } from "../phone";
import { shownOf, type RawMessage } from "../raw";
import { ReactedMark } from "../ReactedBy";
import type { RichBlock } from "../richtext";
import type { SearchMessageMatch } from "../searchWire.generated";
import { SenderName } from "../SenderName";
import { SentTime } from "../SentTime";
import { CoveredWords, mentionsMe, useCovered } from "../hidePeople";
import { namesTogether } from "../namesSaid";
import { useMessageEdit } from "../useMessageEdit";
import type { Words } from "../words";
import { WriterFace } from "../WriterFace";
import { Folded } from "./Folded";
import { FoundTools } from "./FoundTools";
import { calledIn, lit, useLit } from "./lit";

/** A message found, as search.messages answers it: the message, the conversation it is in, and what a match carries. */
export type Match = Omit<RawMessage, "channel"> & SearchMessageMatch;
/** The same as its conversation has it. What it says of its writer's name is the one an app wrote it under; a person's
 * is as the workspace shows them, where they are known. */
export const asWritten = (match: Match, names: Record<string, string>): Match => (match.bot_id || !names[match.user ?? ""] ? match : { ...match, username: undefined });
export type Shown = {
  t: Words;
  language: string;
  names: Record<string, string>;
  placeName: (channel: string) => string;
  // A group direct message's name its people gave it and their names, when the reader has it.
  groupOf?: (channel: string) => { name?: string; people: string[] } | undefined;
  goTo: (channel: string, ts: string, thread?: string) => void;
  // The conversation a found message is in, and what can be done with a message of one.
  placeOf: (channel: string) => Conversation | null;
  actionsIn: (place: Conversation, changed: Change, there?: InPlace) => MessageActions;
};

/** When a found message was said, as a card says it: "오늘, 오전 4:16", "어제, …", else its day
 * ("12월 14일, …", a year's past with its year). */
export function foundWhen(t: Words, language: string, ts: string): string {
  const at = new Date(Number(ts) * 1000);
  const days = Math.round((startOfDay(new Date()).getTime() - startOfDay(at).getTime()) / 86_400_000);
  const day = days === 0 ? t("today") : days === 1 ? t("yesterday") : new Intl.DateTimeFormat(language, { ...(at.getFullYear() === new Date().getFullYear() ? {} : { year: "numeric" }), month: "long", day: "numeric" }).format(at);
  return `${day}, ${new Intl.DateTimeFormat(language, clockShape()).format(at)}`;
}

/** Where a found message is, as a card names it: a channel by its name (archived, said so); a
 * direct message of two "나와 다이렉트 메시지" when said to the reader — or by them to themselves
 * —, else "‹name› 채널과의 다이렉트 메시지"; a group's by its name, else its people's names in the
 * screen's list ("leafen3 및 Tester B"). */
export function foundPlace(o: Pick<Shown, "t" | "language" | "names" | "placeName" | "groupOf"> & { me: string }, match: Match): { where: string; talk: boolean } {
  const { t, names, me } = o;
  const channel = match.channel;
  // One the reader's list doesn't have is never named by its ID.
  const named = o.placeName(channel.id), own = named === channel.id ? t("directMessage") : named;
  if (channel.is_im) return { where: match.user !== me || own === names[me] ? t("dmWithMe") : t("dmWith", { name: own }), talk: true };
  if (channel.is_mpim) {
    const group = o.groupOf?.(channel.id);
    if (!group || group.name) return { where: group?.name || own, talk: true };
    const people = [...group.people].sort((a, b) => a.localeCompare(b, o.language, { sensitivity: "base" }));
    return { where: namesTogether(people), talk: true };
  }
  return { where: channel.is_archived ? t("archivedName", { channel: channel.name }) : channel.name, talk: false };
}

// How many of a message's files its card shows.
const FILES = 3;

type CardProps = Shown & {
  match: Match;
  words: string[];
  me: string;
  // Open beside the results now.
  open: boolean;
  onOpen: (match: Match, home: boolean) => void;
  // Its message was deleted from here, or stands after all, for what counts those found (useFoundIn.ts).
  onTaken: (match: Match, gone: boolean) => void;
  // Found in the conversation open beside: where it is goes unsaid, but that it is a reply.
  within?: boolean;
};

// What a card's own parts take a press on it for: what it opens is the card's to do anywhere else.
const PARTS = "a, button, .m-edit, .m-menu, .m-menu-catch";

/** One found; a hidden person's covered until asked for, as their message is. */
export function SearchCard(props: CardProps) {
  const { t, match, names } = props;
  const covered = useCovered(props.me);
  const [seen, setSeen] = useState(false);
  const hides = Boolean(match.user && covered(match.user));
  const unnamed = useMemo(() => (hides ? { match: { ...match, username: t("hiddenPerson") }, names: { ...names, [match.user!]: t("hiddenPerson") } } : null), [hides, match, names]);
  // What is done with it is done where it stands (its conversation's rules, its channel's shortcuts).
  const kit = useContext(KitPlaceContext);
  const place = useMemo(() => kit && { ...kit, channel: match.channel.id }, [kit, match.channel.id]);
  if (!unnamed || seen) return <KitPlaceContext.Provider value={place}><WholeCard {...props} {...unnamed} unnamed={hides} /></KitPlaceContext.Provider>;
  // On a card: when, its clock alone; one that mentions the reader says so, with no way to see it from here.
  const mentions = mentionsMe(match.text, props.me);
  const when = new Intl.DateTimeFormat(props.language, clockShape()).format(new Date(Number(match.ts) * 1000));
  return (
    <div className="m-search-card m-covered">
      <CoveredWords t={t} when={when} mentions={mentions} onShow={mentions ? undefined : () => setSeen(true)} />
    </div>
  );
}

/** A found message as it is now, and what can be done with it: what is done from its card shows there until it is
 * found anew; null once it is deleted. */
function useFound(o: CardProps): [ShownMessage | null, MessageActions] {
  const { match, names } = o;
  const [done, setDone] = useState<{ to: Match; message: ShownMessage | null } | null>(null);
  const found = () => shownOf(asWritten(match, names), names);
  const change: Change = (ts, how) => ts === match.ts && setDone((now) => {
    const was = now?.to === match ? now.message : found();
    return { to: match, message: was && how(was) };
  });
  const { id, name, is_archived: archived } = match.channel;
  const place: Conversation = o.placeOf(id) ?? { kind: "channel", id, name, members: 0, archived };
  const actions = o.actionsIn(place, change, { putBack: (message) => setDone({ to: match, message }) });
  return [done?.to === match ? done.message : found(), actions];
}

function WholeCard(props: CardProps & { unnamed?: boolean }) {
  const { t, language, names, match, words, me, unnamed, open: here, onOpen, onTaken, within } = props;
  const [message, actions] = useFound(props);
  const shown = message ?? shownOf(asWritten(match, names), names);
  const may = useRights(shown, actions);
  const { editing, edit, editor } = useMessageEdit({ t, language, message: shown, names, actions, to: may.toChannel && shown.subtype !== "thread_broadcast" ? may.channel : undefined,
    channel: match.channel.id, may: may.edit });
  // Its tools come with the pointer, a key or a finger held on it, and stay.
  const [near, setNear] = useState(false);
  const [asked, setAsked] = useState<Asked>(null);
  const ask = (what: Asked) => (setNear(true), setAsked(what));
  const held = useHold(() => ask("menu"));
  // The names of groups and channels, as they come.
  useNamesInLines();
  const text = useLit(words, calledIn(words, shown.text, names), `${editing} ${shown.text}`);
  const gone = !message || message.subtype === "tombstone";
  useLayoutEffect(() => onTaken(match, gone), [match, gone, onTaken]);
  if (gone) return null;
  const { where, talk } = foundPlace(props, match);
  // One archived as its sharing ended is found, and said, as one archived.
  const line = conversationLine(t, { ...match, frozen: undefined });
  const at = new Date(Number(match.ts) * 1000);
  const when = foundWhen(t, language, match.ts);
  const reply = Boolean(match.thread_ts && match.thread_ts !== match.ts);
  const open = () => onOpen(match, false);
  const files = shown.files ?? [];
  // Of more than its card has room for, those it was found by first.
  const byName = (file: (typeof files)[number]) => words.some((word) => (file.title || file.name).toLowerCase().includes(word.replace(/\*$/, "")));
  const first = files.length > FILES ? [...files].sort((a, b) => Number(byName(b)) - Number(byName(a))).slice(0, FILES) : files;
  const clipped = files.length + (shown.previews?.length ?? 0);
  const rich = Array.isArray(shown.blocks) && shown.blocks.length > 0 && shown.blocks.every((one: { type?: string }) => one.type === "rich_text");
  return (
    <div
      className={editing ? "m-search-card m-editing" : "m-search-card"}
      aria-current={here || undefined}
      onPointerEnter={() => setNear(true)}
      onFocus={() => setNear(true)}
      {...held}
      onContextMenu={(event) => {
        const pointer = editing ? null : menuAsked(event);
        if (pointer) ask(pointer);
      }}
      onClick={(event) => {
        if (editing || (event.target as HTMLElement).closest(PARTS) || String(window.getSelection() ?? "")) return;
        open();
      }}
    >
      <WriterFace name={shown.name || "?"} size={36} id={unnamed ? undefined : shown.user} bot={shown.bot} under={shown.under} />
      <span className="m-search-words">
        <span className="m-search-top">
          <strong><SenderName id={unnamed ? undefined : shown.user} bot={shown.bot} who={shown.name} /></strong>
          <span className="m-search-place">
            {within ? reply && t("searchHereReply") : reply ? (talk ? t("threadIn", { place: where }) : <ChannelWords said={t("threadIn", { place: `# ${AT}` })} name={where} locked={match.channel.is_private} />)
              : <>{!talk && (match.channel.is_archived ? <I.Archive size={12} /> : <MarkOf id={match.channel.id} known={match.channel.is_private} size={12} />)} {where}</>}
            {!within && !talk && <AlikePlace id={match.channel.id} />}
          </span>
          <span className="m-viewer-gap" />
          {near && !editing && (
            <FoundTools t={t} language={language} message={shown} actions={actions} asked={asked} onAsked={() => setAsked(null)} onEdit={edit} onHome={within ? undefined : () => onOpen(match, true)} />
          )}
          <SentTime t={t} language={language} at={at} to={{ channel: match.channel.id, ts: match.ts, thread: match.thread_ts }} className="m-search-when" onGo={open}>{when}</SentTime>
        </span>
        {editor ?? (
          <>
            <Folded t={t} text={text}>
              {line ?? (rich ? <RichBlocks blocks={shown.blocks as RichBlock[]} names={names} me={me} shares /> : <MrkdwnText text={shown.text} names={names} me={me} />)}
              {shown.edited && <span className="m-edited"> {t("edited")}</span>}
            </Folded>
            {first.map((file) => (
              <a key={file.id} className="m-search-file" href={file.download || file.url} download={file.away ? undefined : file.name} target={file.away ? "_blank" : undefined} rel="noreferrer"
                onClick={(event) => {
                  // Opened as its kind opens (fileOpening.ts); one kept elsewhere goes there.
                  if (file.away) return;
                  event.preventDefault();
                  openFile(file, names[file.user] ?? "", at);
                }}>
                {file.mimetype.startsWith("image/") && file.url ? <SmallPicture file={file} /> : <span className="m-file-mark">{(file.name.split(".").pop() ?? "F").slice(0, 1).toUpperCase()}</span>}
                <span className="m-attached-words">
                  <strong>{lit(file.title || file.name, words)}</strong>
                  <small>{t("searchSharedBy", { name: names[file.user] ?? "", day: new Intl.DateTimeFormat(language, { month: "long", day: "numeric" }).format(at) })}</small>
                </span>
              </a>
            ))}
          </>
        )}
        {((match.reply_count ?? 0) > 0 || (shown.reactions ?? []).length > 0 || clipped > 0) && (
          <span className="m-search-marks">
            {(match.reply_count ?? 0) > 0 && <span className="m-search-mark" title={t("thread")}><I.Thread size={13} /> {match.reply_count}</span>}
            {clipped > 0 && <span className="m-search-mark" title={t("searchHasFile")}><I.Files size={13} /> {clipped}</span>}
            {(shown.reactions ?? []).map((one) => <ReactedMark key={one.name} t={t} reaction={one} />)}
          </span>
        )}
      </span>
    </div>
  );
}

/** Cards where those a search finds will be, while it is waited for: that something is coming, not that there is nothing. */
export const WaitingCards = ({ t }: { t: Words }) => (
  <div role="status" aria-label={t("loadingWord")}>
    {[0, 1, 2, 3, 4].map((at) => (
      <div key={at} className="m-search-waits">
        <i />
        <span className="m-search-words"><i /><i /></span>
      </div>
    ))}
  </div>
);
