// Forwarding a message: the window it is forwarded from — where it goes (a
// channel or a person, picked from a list that narrows as one types, the
// places opened last first: forwardOrder.ts), a note of one's own, the message
// forwarded as a card (SharedCard.tsx). Forward's ▾ sends it later: tomorrow or
// Monday at 9, or a time picked. What someone else wrote where only its people
// read is asked about before it goes to a channel everyone reads.
import { fieldEnter, fieldGivesUp, imeComposing } from "@leafen/shared-web/fieldKeyBoundary";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useEffect, useMemo, useRef, useState, type KeyboardEvent, type MutableRefObject } from "react";

import { callMethod } from "./api";
import { useCallable } from "./callable";
import { MarkOf } from "./channelMark";
import { FRESH, stepped } from "./chosenRow";
import { Composer, type Taken } from "./Composer";
import { whyWords } from "./FailedLine";
import { focusBox } from "./focusPlaces";
import { forwardFound, forwardOrder, type Offer } from "./forwardOrder";
import { FileReach } from "./FileReach";
import type { ShownFile } from "./MessageFiles";
import { CustomTime } from "./CustomTime";
import { scheduleChoices } from "./schedule";
import type { Channel, Conversation, Group, Person } from "./Frame";
import { useChipPick } from "./chipPick";
import { Namesake } from "./Namesake";
import * as I from "./icons";
import { dayLabel, type SharedContact, type ShownMessage } from "./Message";
import { SharedCard } from "./SharedCard";
import { isReply } from "./sharedOriginals";
import { peopleNames } from "./sidebar";
import { Avatar } from "./ui";
import { sentences, type Words } from "./words";
import { clockShape } from "./myPrefs";
import { FileFace } from "./FileFace";
import { broadcast, useLive } from "./liveBus";
import { linkSaid } from "./sendLink";
import { copyCardLink, linkOfCard, serviceKind, type ServiceCard } from "./serviceCards";
import { ServiceMark } from "./ServiceMark";
import { KEPT, mayShare } from "./askShare";
import { ContactCard } from "./ContactCard";
import { noted } from "./namesSaid";
import { besideName } from "./peopleNames";
import { PausedStrip } from "./PausedBanner";
import { PresenceMark } from "./Presence";
import { Confirm } from "./Confirm";

/** Where a forwarded message goes: a channel, a person's direct message, or
 * a group's — one there already, or the people picked one after another
 * (their chips merge into one). */
export type ForwardTarget =
  | { kind: "channel"; id: string; name: string; place?: string }
  | { kind: "dm"; person: Person }
  | { kind: "group"; people: Person[]; id?: string; name?: string };

const madeWhen = (t: Words, language: string, at: Date) =>
  t("canvasMadeWhen", { day: dayLabel(t, language, at), time: new Intl.DateTimeFormat(language, clockShape()).format(at) });

export function ForwardDialog(props: {
  t: Words;
  language: string;
  // What goes: a message, or a file on its own with who sent it and when.
  message?: ShownMessage;
  file?: { file: ShownFile; sender: string; at?: Date };
  // Or someone's contact (a profile's ⋮ › "연락처 공유").
  contact?: SharedContact;
  // Or a link to another service's thing, by its card.
  link?: ServiceCard;
  // Where it is, offered first; none for a file from the Files tab.
  from?: Conversation;
  // Whether it is from a private channel, a direct message or a group's.
  privately: boolean;
  channels: Channel[];
  groups: Group[];
  people: Person[];
  me: Person;
  names: Record<string, string>;
  onClose: () => void;
  onForward: (target: ForwardTarget, text: string, blocks?: string, at?: Date) => Promise<string | null>;
  // Copying the message's link.
  onCopyLink: () => void;
}) {
  const { t, from, message } = props;
  const [query, setQuery] = useState("");
  const [listing, setListing] = useState(false);
  const [chosen, setChosen] = useState(FRESH);
  const [target, setTarget] = useState<ForwardTarget | null>(null);
  const [failed, setFailed] = useState("");
  // Forward's ▾ menu, and the window picking its own time.
  const [later, setLater] = useState(false);
  const [custom, setCustom] = useState(false);
  const take: MutableRefObject<(() => Taken) | null> = useRef(null);
  // One forward at a time: the button waits for the answer.
  const [going, setGoing] = useState(false);
  const field = useRef<HTMLInputElement>(null);
  useEffect(() => void field.current?.focus(), []);
  // Once a person is picked, only more people (their chips merge into a
  // group's), and nothing more after a channel.
  const picked = target?.kind === "dm" ? [target.person] : target?.kind === "group" ? target.people : [];
  const callable = useCallable(props.people, target);
  const everyone = props.people.map((person): Offer => ({ kind: "dm", person, conversation: person.conversation, latest: person.latest }));
  const all: Offer[] =
    target?.kind === "channel"
      ? []
      : target
        ? everyone.filter((one) => one.kind === "dm" && !picked.some((person) => person.id === one.person.id))
        : [
            ...everyone,
            ...props.channels.map((channel): Offer => ({ kind: "channel", id: channel.id, name: channel.name, place: channel.placeName, conversation: channel.id, latest: channel.latest })),
            ...props.groups.map((group): Offer => ({ kind: "group", id: group.id, people: group.people, name: group.name, conversation: group.id, latest: group.latest })),
          ];
  const ordered = useMemo(() => forwardOrder(all, from?.id), [target, props.people, props.channels, props.groups, from?.id]);
  const label = (one: ForwardTarget) => (one.kind === "channel" ? one.name : one.kind === "dm" ? one.person.name : one.name || peopleNames(one.people));
  const shown = forwardFound(ordered, label, query);
  const pick = (one: ForwardTarget) => {
    // A person picked after another makes a group of them.
    if (one.kind === "dm" && (target?.kind === "dm" || target?.kind === "group")) setTarget({ kind: "group", people: [...picked, one.person] });
    else setTarget(one);
    setQuery("");
    setChosen(FRESH);
    setListing(false);
  };
  const keyOf = (one: ForwardTarget) => (one.kind === "channel" ? one.id : one.kind === "dm" ? one.person.id : one.id ?? one.people.map((person) => person.id).join(","));
  const mark = (one: ForwardTarget, size: number, face: number) =>
    one.kind === "channel" ? <MarkOf id={one.id} size={size} /> : one.kind === "dm" ? <Avatar name={one.person.name} size={face} id={one.person.id} /> : <span className="m-group-avatar">{one.people.length}</span>;
  const chips = useChipPick(target ? 1 : 0, () => setTarget(null));
  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (chips.keys(event) || imeComposing(event)) return;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      setListing(true);
      setChosen((now) => stepped(now, event.key === "ArrowDown" ? 1 : -1, shown.length));
    } else if (fieldEnter(event) && shown[chosen.at]) {
      event.preventDefault();
      pick(shown[chosen.at]!);
    } else if (event.key === "Escape" && listing) {
      event.stopPropagation();
      setListing(false);
    }
  };
  // A channel everyone may read, for what someone else wrote where they don't: asked about first.
  const everyones = target?.kind === "channel" && props.privately && message && message.user !== props.me.id && !props.channels.find((one) => one.id === target.id)?.isPrivate ? target : null;
  const [asking, setAsking] = useState<{ members: number; answer: (yes: boolean) => void } | null>(null);
  const mayGo = async () => {
    if (!everyones) return true;
    // quiet: how many read it there is left out where it isn't known.
    const there = await callMethod("conversations.info", { channel: everyones.id, include_num_members: "true" });
    return new Promise<boolean>((done) => setAsking({ members: there.ok ? (there.channel.num_members ?? 0) : 0, answer: (yes) => (setAsking(null), done(yes)) }));
  };
  // Answers why it didn't go, null when it did: the note is then back in
  // its box — by the box when it sent it itself, else here.
  const forward = async (note?: { text: string; blocks?: string }, at?: Date): Promise<string | null> => {
    if (!target) return "no_recipient";
    if (going) return "going";
    // Its files go along.
    const to = target.kind === "dm" ? { people: [target.person.id] } : { channels: target.id ? [target.id] : [], people: target.kind === "group" ? target.people.map((one) => one.id) : [] };
    if ((props.file || props.message?.files?.length || props.message?.shared?.some((one) => one.files?.length)) && !(await mayShare("file", to))) return KEPT;
    if (!(await mayGo())) return KEPT;
    const taken = note ?? take.current?.() ?? "empty";
    if (taken === "refused") return null;
    setGoing(true);
    const written = taken === "empty" ? { text: "", blocks: undefined } : taken;
    const why = await props.onForward(target, written.text, written.blocks, at);
    setGoing(false);
    setFailed(why ?? "");
    if (why && typeof taken === "object" && "restore" in taken) (taken as Exclude<Taken, string>).restore(why);
    return why;
  };
  const title = props.contact ? t("shareContact") : props.link ? t("shareCardTitle") : props.file ? t("shareFileTitle") : props.privately ? t("forwardPrivateTitle") : t("forwardTitle");
  return (
    <div className="m-modal-back" role="presentation" onMouseDown={(event) => event.target === event.currentTarget && props.onClose()}>
      <div className="m-modal m-forward" role="dialog" aria-label={title} onKeyDown={(event) => fieldGivesUp(event) && !listing && props.onClose()}>
        <div className="m-dialog-head">
          <h2>{title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={props.onClose}>
            <I.Close size={20} />
          </button>
        </div>
        {props.contact && <p className="m-forward-why">{t("shareContactWhy", { name: props.contact.name })}</p>}
        <div className="m-forward-to">
          <div className={`m-forward-field${listing ? " m-forward-open" : ""}`} onClick={() => { field.current?.focus(); setListing(true); }}>
            {target && (
              <span className="m-chip" {...chips.chip(0)}>
                {mark(target, 12, 16)}
                {label(target)}
                {target.kind === "channel" && target.place && <small>{target.place}</small>}
                {target.kind === "dm" && <Namesake id={target.person.id} />}
                <button type="button" aria-label={t("removeRecipient", { name: label(target) })} onClick={(event) => { event.stopPropagation(); setTarget(null); }}>
                  <I.Close size={14} />
                </button>
              </span>
            )}
            <input
              ref={field}
              value={query}
              placeholder={target ? "" : t("forwardSearch")}
              aria-label={t("forwardSearch")}
              {...chips.words}
              onFocus={() => setListing(true)}
              onChange={(event) => {
                setQuery(event.target.value);
                setChosen(FRESH);
                setListing(true);
              }}
              onKeyDown={onKeyDown}
            />
          </div>
          {listing && (
            <div className="m-forward-list" role="listbox">
              {shown.length === 0 && <div className="m-forward-none">{t("noResults")}</div>}
              {shown.map((one, index) => (
                <button
                  key={keyOf(one)}
                  type="button"
                  role="option"
                  aria-selected={index === chosen.at}
                  className={index !== chosen.at ? "" : chosen.lit ? "m-forward-lit" : "m-forward-chosen"}
                  ref={index === chosen.at ? (row) => row?.scrollIntoView({ block: "nearest" }) : undefined}
                  onMouseMove={() => (index === chosen.at && chosen.lit) || setChosen({ at: index, lit: true })}
                  onMouseDown={(event) => event.preventDefault()}
                  onClick={() => pick(one)}
                >
                  {mark(one, 18, 20)}
                  <strong>{one.kind === "dm" && one.person.id === props.me.id ? noted(label(one), t("you")) : label(one)}</strong>
                  {one.kind === "channel" && one.place && <small className="m-forward-place">{one.place}</small>}
                  {one.kind === "dm" && <PresenceMark t={t} id={one.person.id} size={16} />}
                  {one.kind === "dm" && besideName(one.person) && <span>{besideName(one.person)}</span>}
                  {index === chosen.at && !chosen.lit && <kbd>Enter</kbd>}
                </button>
              ))}
            </div>
          )}
        </div>
        {target?.kind === "dm" && <PausedStrip t={t} user={target.person.id} name={target.person.name} />}
        <Composer
          t={t}
          language={props.language}
          people={callable}
          names={props.names}
          placeholder={t("forwardNote")}
          takeRef={take}
          onSend={(text, _also, blocks) => forward({ text, blocks })}
        />
        {props.file && (
          <div className="m-file-card m-file-shared">
            <FileFace file={props.file.file} />
            <span className="m-attached-words">
              <strong>{props.file.file.title || props.file.file.name}</strong>
              <small>{[props.file.sender, props.file.at && madeWhen(t, props.language, props.file.at)].filter(Boolean).join("  ")}</small>
            </span>
          </div>
        )}
        {props.file && <FileReach t={t} file={props.file.file.id} owner={props.file.file.user} me={props.me.id} people={props.people} />}
        {props.link && (
          <div className="m-file-card m-file-shared">
            <ServiceMark card={props.link} />
            <span className="m-attached-words">
              <strong>{props.link.title || t("untitled")}</strong>
              <small>{serviceKind(t, props.link)}</small>
            </span>
          </div>
        )}
        {props.contact && <ContactCard t={t} contact={props.contact} preview />}
        {message && (
          <div className="m-forward-card">
            <SharedCard
              t={t}
              language={props.language}
              shared={{
                author: message.user,
                authorName: message.name,
                ts: message.ts,
                channelName: from?.kind === "channel" ? from.name : undefined,
                channelID: from?.id ?? "",
                private: props.privately,
                reply: isReply(message),
                text: message.text,
                blocks: message.blocks,
                files: message.files,
                cards: message.cards,
                contact: message.contact,
                under: message.under,
                carried: message.shared,
              }}
              whole
              names={props.names}
              me={props.me.id}
            />
          </div>
        )}
        {failed && <p className="m-field-error" role="alert">{sentences(t, [t("forwardFailed"), whyWords(t, failed)])}</p>}
        <div className="m-dialog-foot">
          {props.contact ? <span /> : message ? (
            <button type="button" className="m-outline" onClick={props.onCopyLink}>{t("copyLink")}</button>
          ) : (
            <button type="button" className="m-link-button m-forward-link" onClick={props.onCopyLink}>
              <I.LinkIcon size={14} /> {t("copyLink")}
            </button>
          )}
          <div className={message ? "m-menu-holder m-join-split" : "m-menu-holder"}>
            <button type="button" className="m-green" disabled={!target || going} onClick={() => void forward()}>
              {t(props.contact ? "share" : "forwardButton")}
            </button>
            {message && (
              <button type="button" className="m-green" disabled={!target || going} aria-label={t("schedule")} aria-expanded={later} onClick={() => setLater(!later)}>
                <I.Caret size={12} />
              </button>
            )}
            {later && (
              <>
                <div className="m-menu-catch" role="presentation" onClick={() => setLater(false)} />
                <div className="m-menu m-join-menu m-forward-later" role="menu">
                  <div className="m-menu-group">{t("scheduleMessage")}</div>
                  {scheduleChoices(t, props.language).map((choice) => (
                    <button key={choice.label} type="button" role="menuitem" onClick={() => { setLater(false); void forward(undefined, choice.at); }}>
                      <span>{choice.label}</span>
                    </button>
                  ))}
                  <div className="m-menu-line" role="separator" />
                  <button type="button" role="menuitem" onClick={() => { setLater(false); setCustom(true); }}>
                    <span>{t("customTime")}</span>
                  </button>
                </div>
              </>
            )}
          </div>
        </div>
        {custom && <CustomTime t={t} language={props.language} maxDays={120} onClose={() => setCustom(false)} onPick={(at) => { setCustom(false); void forward(undefined, at); }} />}
      </div>
      {asking && everyones && (
        <Confirm t={t} yes={t("forwardOpenYes")} onClose={() => asking.answer(false)} onYes={() => asking.answer(true)}
          title={asking.members > 0 ? t("forwardOpenTitle", { count: asking.members, channel: `#${everyones.name}` }) : t("forwardOpenTitleUncounted", { channel: `#${everyones.name}` })}>
          <p>{sentencePlaces({ name: <strong>{message?.under?.name || (message && props.names[message.user]) || message?.name}</strong> }, (at) => t("forwardOpenHelp", at))}</p>
        </Confirm>
      )}
    </div>
  );
}

/** The forward window as a whole: which message is being forwarded, from
 * where, and what forwarding it does — the person's direct message opened
 * when it goes to them, the conversation it went to opened at it. */
export function useForward(o: {
  t: Words;
  language: string;
  me: Person | null;
  names: Record<string, string>;
  channels: Channel[];
  groups: Group[];
  people: Person[];
  isPrivate: (channel: string) => boolean;
  // The conversation on the screen, offered first to a file shared there.
  current: () => Conversation | null;
  goTo: (channel: string, ts: string) => void;
  placeOf: (channel: string) => Conversation | null;
  copyLink: (ts: string, channel: string) => void;
  scheduled: (channel: string) => void;
}) {
  type Going =
    | { message: ShownMessage; from: Conversation; file?: undefined; contact?: undefined; link?: undefined }
    | { file: { file: ShownFile; sender: string; at?: Date }; from?: Conversation; message?: undefined; contact?: undefined; link?: undefined }
    | { link: ServiceCard; from?: Conversation; message?: undefined; file?: undefined; contact?: undefined }
    | { contact: SharedContact; from?: Conversation; message?: undefined; file?: undefined; link?: undefined };
  const [forwarding, setForwarding] = useState<Going | null>(null);
  useLive((event) => {
    if (event.type !== "share_file" || !event.file) return;
    setForwarding({ file: { file: event.file as ShownFile, sender: String(event.sender ?? ""), at: typeof event.at === "number" ? new Date(event.at) : undefined }, from: o.current() ?? undefined });
  });
  // A link to another service's thing, from its card.
  useLive((event) => {
    if (event.type === "share_link" && event.card) setForwarding({ link: event.card as ServiceCard, from: o.current() ?? undefined });
  });
  // Someone's contact, from their profile or a card of it.
  useLive((event) => {
    if (event.type === "share_contact" && typeof event.user === "string") {
      setForwarding({ contact: { id: event.user, name: String(event.name ?? ""), org: String(event.org ?? "") }, from: o.current() ?? undefined });
    }
  });
  const dialog =
    forwarding && o.me ? (
      <ForwardDialog
        t={o.t}
        language={o.language}
        message={forwarding.message}
        file={forwarding.file}
        contact={forwarding.contact}
        link={forwarding.link}
        from={forwarding.from}
        privately={Boolean(forwarding.from && o.isPrivate(forwarding.from.id))}
        channels={o.channels}
        groups={o.groups}
        people={o.people}
        me={o.me}
        names={o.names}
        onClose={() => setForwarding(null)}
        onCopyLink={() => {
          if (forwarding.message) o.copyLink(forwarding.message.ts, forwarding.from.id);
          else if (forwarding.link) copyCardLink(o.t, forwarding.link);
          else if (forwarding.file) broadcast({ type: "copy_file_link", file: forwarding.file.file.id });
        }}
        onForward={async (target, text, blocks, at) => {
          let channel = target.kind === "channel" ? target.id : target.kind === "group" ? (target.id ?? "") : "";
          if (target.kind === "dm" || (target.kind === "group" && !target.id)) {
            const users = target.kind === "dm" ? target.person.id : target.people.map((person) => person.id).join(",");
            const opened = await callMethod("conversations.open", { users });
            channel = opened.ok ? (opened.channel?.id ?? "") : "";
            if (!channel) return opened.ok ? "channel_not_found" : opened.error;
          }
          const said = { text, ...(blocks ? { blocks } : {}) };
          const answer = forwarding.contact
            ? await callMethod("users.shareContact", { user: forwarding.contact.id ?? "", channel, ...said })
            : forwarding.link
            ? await callMethod("chat.postMessage", { channel, ...linkSaid(linkOfCard(forwarding.link), { text, blocks }) })
            : forwarding.message
            ? await callMethod("chat.shareMessage", {
              channel: forwarding.from.id,
              timestamp: forwarding.message.ts,
              share_channel: channel,
              ...said,
              ...(at ? { post_at: String(Math.floor(at.getTime() / 1000)) } : {}),
            })
            : await callMethod("files.share", { file: forwarding.file!.file.id, channel, ...said });
          if (!answer.ok) return answer.error;
          setForwarding(null);
          // Sent later: the conversation it goes to, its box saying when.
          if (at) o.scheduled(channel);
          else {
            o.goTo(channel, String("ts" in answer ? (answer.ts ?? "") : ""));
            // Sent there, one goes on to write there.
            focusBox();
          }
          return null;
        }}
      />
    ) : null;
  const start = (message: ShownMessage, from: Conversation) => setForwarding({ message, from });
  return {
    dialog,
    start,
    /** A message shown outside its conversation (a search's result, the activity's item), by where it is. */
    from: (message: ShownMessage, channel: string) => {
      const place = o.placeOf(channel);
      if (place) start(message, place);
    },
  };
}
