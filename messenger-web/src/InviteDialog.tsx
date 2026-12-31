// The window "사용자 초대": by mail to some addresses, with words of one's own
// (a line put in as one starts writing, the letters left counted), as a member
// or a guest of some channels — those one is in suggested — and, a guest, until
// when; or by one's link (InviteLink.tsx). Closed with something written, it
// asks. In an organization of several workspaces it opens on the one the reader
// has before them, and another can be picked.
import { useEffect, useRef, useState } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { joinChoice, MarkOf } from "./channelMark";
import { channelFixedNow } from "./channelNames";
import { acted } from "./act";
import { callMethod } from "./api";
import { Confirm, Over } from "./Confirm";
import { EmailChips, splitAddresses } from "./EmailChips";
import * as I from "./icons";
import { useGuest } from "./guest";
import { guestTimeOf, GuestTimeField, guestUntil, saysWhen } from "./guestTime";
import { GuideLink } from "./guide";
import { COPIED_TIP, LinkSettings, LinkTab, type Link } from "./InviteLink";
import { invitesSaid, RefusedInvites, stillOut } from "./InviteOutcome";
import type { InviteAccount, InviteSent } from "./invitesWire.generated";
import { useInviteRules } from "./JoinAs";
import { broadcast, useLive } from "./liveBus";
import { PeoplePicker } from "./PeoplePicker";
import { PlacePicker } from "./PlacePicker";
import { ReachLine } from "./ReachLine";
import type { RawChannel } from "./raw";
import { SelectField } from "./SelectField";
import { FromServerLink, ServerAccounts } from "./ServerAccounts";
import { picksIn, type Place } from "./sidebar";
import { useStanding } from "./standing";
import type { Word, Words } from "./words";

// A member, or a guest of the channels picked — one of a single channel unless
// let into more.
type Kind = "member" | "multi_channel_guest";
const KINDS: [Kind, Word, Word][] = [
  ["member", "roleMember", "roleMemberAbout"],
  ["multi_channel_guest", "roleGuest", "roleGuestAbout"],
];
// The most an inviter writes, which the window counts down.
const MOST_WORDS = 560;
// How many of one's channels are suggested.
const SUGGESTED = 3;
// An invitation made; its link, to hand over oneself, where the server mails
// nothing, or mails it without its link (mailed), having no public address.
export type Sent = InviteSent;
// Why an invitation's link lets nobody in any more.
const ENDED: Record<"accepted" | "revoked" | "expired", Word> = { accepted: "adminAccepted", revoked: "inviteTakenBack", expired: "adminExpired" };
type Pick = { id: string; name: string; isPrivate?: boolean; latest?: number };

type Shared = {
  t: Words;
  // The reader, and whether they look after their own workspace (home), named workspace.
  me: string; admin: boolean; home: string; workspace: string;
  // Theirs, where they have several, and their channels in all of them.
  places: Place[]; picks: Pick[]; every: RawChannel[];
  domain?: string;
  say: (text: string) => void;
};

/** Opens as anything asks for it (open_invite) — for a guest, who invites
 * nobody (guest.ts), never. It invites into the workspace that asked for it
 * (its place), else the one before the reader (seen). */
export function Invites(props: Shared & { seen: string }) {
  // Open with nothing yet, or with the links of invitations sent again.
  const [open, setOpen] = useState<Sent[] | null>(null);
  const [emails, setEmails] = useState("");
  const [asked, setAsked] = useState("");
  const guest = useGuest();
  useLive((event) => {
    if (event.type === "open_invite" && !guest) (setEmails(typeof event.emails === "string" ? event.emails : ""), setAsked(typeof event.place === "string" ? event.place : ""), setOpen([]));
    if (event.type === "invite_links") setOpen(event.links as Sent[]);
    // Sent from another window, a channel's: what became of them is said here all the same.
    if (event.type === "invites_sent") {
      const sent = event.invites as Sent[];
      const byHand = sent.filter((one) => one.link);
      const said = invitesSaid(props.t, byHand.length > 0 ? sent.filter((one) => one.added) : sent);
      if (said) props.say(said);
      if (byHand.length > 0) setOpen(byHand);
    }
  });
  if (!open) return null;
  const start = [asked, props.seen].find((id) => props.places.some((one) => one.id === id)) ?? props.home;
  return <InviteDialog {...props} start={start} given={open} emails={emails} onClose={() => setOpen(null)} />;
}

function InviteDialog(props: Shared & { start: string; given: Sent[]; emails?: string; onClose: () => void }) {
  const { t } = props;
  // The workspace they are invited into. What is asked for it says so (at),
  // and of the reader's channels those in it are offered.
  const [place, setPlace] = useState(props.start);
  const several = props.places.length > 1;
  const at: Record<string, string> = several ? { team_id: place } : {};
  const workspace = props.places.find((one) => one.id === place)?.name ?? props.workspace;
  const offered = picksIn(props.picks, props.every, place);
  const admin = Boolean(useStanding(props.me, place, props.home, { is_admin: props.admin })?.is_admin);
  const [tab, setTab] = useState<"mail" | "link">("mail");
  // One's link with its settings open ("초대 설정"), and as they left it.
  const [settings, setSettings] = useState<Link | null>(null);
  const [kept, setKept] = useState<Link | undefined>();
  // The server's accounts to pick from (ServerAccounts.tsx), open over it.
  const [fromServer, setFromServer] = useState(false);
  // The addresses taken, each a chip, and what is being typed.
  const [chips, setChips] = useState<string[]>(() => splitAddresses(props.emails ?? ""));
  // Those picked from the server's accounts who have none, by their account.
  const [accounts, setAccounts] = useState<InviteAccount[]>([]);
  const [emails, setEmails] = useState("");
  const [message, setMessage] = useState("");
  const [writing, setWriting] = useState(false);
  const [kind, setKind] = useState<Kind>("member");
  const [roles, setRoles] = useState(false);
  const [channels, setChannels] = useState<string[]>([]);
  const [more, setMore] = useState(false);
  const [time, setTime] = useState(guestTimeOf(0));
  const [leaving, setLeaving] = useState(false);
  const [going, setGoing] = useState(false);
  // The channels a newcomer comes into anyway, never suggested; whether a
  // member's invitations wait for an administrator.
  const { newcomers, approval } = useInviteRules(at);
  // Those that weren't invited, and why.
  const [refused, setRefused] = useState<Sent[]>([]);
  // Invitations nobody mails, or mails without their links: their links, to hand over.
  const [links, setLinks] = useState<Sent[]>(props.given);
  const opening = t("inviteOpening");
  const written = Boolean(chips.length + accounts.length > 0 || emails.trim() || (message.trim() && message !== opening));
  const close = () => (written && links.length === 0 ? setLeaving(true) : props.onClose());
  const addresses = [...chips, ...splitAddresses(emails)];
  const guest = kind !== "member";
  const sentAs = guest && channels.length === 1 && !more ? "single_channel_guest" : kind;
  const ready = addresses.length + accounts.length > 0 && (!guest || channels.length > 0 && saysWhen(time));
  // One's channels by their latest words, but for those everyone comes into and those nobody more does.
  const skipped = new Set(newcomers);
  const suggested = [...offered]
    .filter((one) => !skipped.has(one.id) && !channelFixedNow(one.id))
    .sort((a, b) => (b.latest ?? 0) - (a.latest ?? 0))
    .slice(0, SUGGESTED)
    .filter((one) => !channels.includes(one.id));
  // A member whose invitations an administrator approves asks for them.
  const asking = !admin && (approval || guest);
  const send = async () => {
    setGoing(true);
    // What a request says is to the administrators: without what greets a newcomer.
    const own = asking && message.startsWith(opening) ? message.slice(opening.length) : message;
    const words = own.trim() === opening.trim() ? "" : own.trim();
    const answer = await acted("users.invites.send", {
      ...at, emails: addresses.join(","), accounts: accounts.map((one) => one.id).join(","), message: words, type: sentAs, channel_ids: channels.join(","),
      ...(guest && guestUntil(time) ? { guest_expiration_ts: String(guestUntil(time)) } : {}),
    });
    setGoing(false);
    if (!answer.ok) return;
    const left = answer.invites.filter((one) => !one.ok);
    const byHand = answer.invites.filter((one) => one.link);
    // Those to hand over are said by their links.
    const said = invitesSaid(t, byHand.length > 0 ? answer.invites.filter((one) => one.added) : answer.invites);
    if (said) props.say(said);
    if (left.length === 0 && byHand.length === 0) return props.onClose();
    // What wasn't invited stays to be looked at.
    setRefused(left);
    if (byHand.length > 0) return setLinks(byHand);
    setChips(left.filter((one) => !one.account).map((one) => one.email));
    setAccounts(stillOut(accounts, left));
    setEmails("");
  };
  // Another workspace has its own channels, and its own link; whom to invite stays.
  const move = (to: string) => to !== place && (setPlace(to), setChannels([]), setMore(false), setRefused([]), setKept(undefined));
  const title = t(asking ? "inviteAskTo" : "inviteTo", { workspace });
  if (settings) {
    return <LinkSettings t={t} at={at} link={settings} onClose={() => (setKept(settings), setSettings(null))} onDone={(link) => (setKept(link), setSettings(null))} />;
  }
  if (fromServer) {
    const add = (picked: string[], people: InviteAccount[]) =>
      (setRefused([]), setChips([...chips, ...picked.filter((one) => !chips.includes(one))]), setAccounts([...accounts, ...people]), setFromServer(false));
    return <ServerAccounts t={t} at={at} taken={addresses} accounts={accounts} onClose={() => setFromServer(false)} onPick={add} />;
  }
  if (leaving) {
    return <Confirm t={t} title={t("inviteSkip")} help={t("inviteSkipHelp")} yes={t("inviteSkipNow")} danger onClose={() => setLeaving(false)} onYes={props.onClose} />;
  }
  // Another company's people come by a shared channel: the directory's "외부".
  const outside = { label: t("inviteOtherCompany"), about: t("inviteOtherCompanyHow"), onPick: () => (props.onClose(), broadcast({ type: "open_directory", tab: "outside" })) };
  return (
    <Over onClose={close}>
      <div className="m-modal m-invite" role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={close}><I.Close size={20} /></button>
        </div>
        {links.length > 0 ? (
          <>
            <RefusedInvites t={t} refused={refused} accounts={accounts} />
            <HandOver {...props} links={links} at={at} />
          </>
        ) : (
        <>
        {several && (
          <div className="m-invite-place">
            <span className="m-invite-label">{t("workspaceLabel")}</span>
            <PlacePicker t={t} places={props.places} place={place} onPick={move} />
          </div>
        )}
        <div className="m-tabs m-invite-tabs" role="tablist">
          <button type="button" role="tab" className="m-tab" aria-selected={tab === "mail"} onClick={() => setTab("mail")}><I.Envelope size={20} /> {t("emailWord")}</button>
          <button type="button" role="tab" className="m-tab" aria-selected={tab === "link"} onClick={() => setTab("link")}><I.LinkIcon size={20} /> {t("inviteLinkWord")}</button>
        </div>
        {tab === "link" ? (
          <LinkTab key={place} t={t} at={at} workspace={workspace} given={kept} onSettings={setSettings} onCloseAll={props.onClose} />
        ) : (
          <div className="m-invite-mail">
            <div className="m-invite-field">
              {/* The label, and at its right where else people come from. */}
              <span className="m-invite-label-row"><span className="m-invite-label">{t("emailAddresses")}</span><FromServerLink t={t} onOpen={() => setFromServer(true)} /></span>
              <EmailChips t={t} chips={chips} accounts={accounts} typing={emails} autoFocus placeholder={t("inviteEmailsExample", { domain: props.domain || "example.com" })}
                onChips={(next) => (setRefused([]), setChips(next))} onAccounts={(next) => (setRefused([]), setAccounts(next))} onTyping={(words) => (setRefused([]), setEmails(words))} />
            </div>
            <RefusedInvites t={t} refused={refused} accounts={accounts} />
            <span className="m-invite-words">
              <textarea rows={3} maxLength={MOST_WORDS} value={message} aria-label={t("inviteWords")} placeholder={t("inviteWords")}
                onFocus={() => (setWriting(true), message || asking || setMessage(opening))} onBlur={() => setWriting(false)} onChange={(event) => setMessage(event.target.value)} />
              {writing && <span className="m-invite-count" aria-hidden="true">{MOST_WORDS - message.length}</span>}
            </span>
            {/* The link stays, the role list under it. */}
            <button type="button" className="m-marker-link m-invite-guest" onClick={() => setRoles(true)}>{t("inviteGuest")}</button>
            {roles && (
              <div className="m-invite-as">
                <SelectField label={t("inviteAs")} value={kind} options={KINDS.map(([value, word, about]) => ({ value, label: t(word), about: t(about) }))} foot={outside}
                  onChange={(value) => (setKind(value as Kind), setChannels([]))} />
              </div>
            )}
            <div className="m-invite-field m-invite-channels">
              <span className="m-invite-label"><strong>{t("addToChannels")}</strong> {t(guest ? "requiredWord" : "optionalWord")}</span>
              {suggested.length > 0 && (
                <div className="m-invite-suggested">
                  <span>{t("suggestedWord")}</span>
                  {suggested.map((one) => (
                    <button key={one.id} type="button" onClick={() => setChannels([...channels, one.id])}>
                      <I.Plus size={16} /><MarkOf id={one.id} known={one.isPrivate} size={14} /><span>{one.name}</span>
                    </button>
                  ))}
                </div>
              )}
              <PeoplePicker
                t={t}
                label={t("addToChannels")}
                placeholder={t("searchChannels")}
                choices={offered.map((one) => joinChoice(t, one))}
                picked={channels}
                onPick={setChannels}
              />
              {guest && channels.length === 1 && (
                <label className="m-invite-more">
                  <input type="checkbox" checked={more} onChange={(event) => setMore(event.target.checked)} />
                  <span>{t("guestMoreChannels")}</span>
                </label>
              )}
            </div>
            {guest && <GuestTimeField t={t} value={time} onChange={setTime} />}
            <div className="m-modal-buttons">
              {guest && <GuideLink to="guests" marked>{t("guestLearn")}</GuideLink>}
              <button type="button" className="m-green" disabled={!ready || going} onClick={() => void send()}>{t(asking ? "inviteAskSend" : "sendWord")}</button>
            </div>
          </div>
        )}
        </>
        )}
      </div>
    </Over>
  );
}

/** The links of invitations this server has no mail for, or mails without
 * their links as it has no public address — said as the documents' share
 * window says it —, each to copy and hand over, whose it is said over its
 * button as it is copied: here and after a new workspace is named. */
export function HandOver(props: { t: Words; links: Sent[]; at?: Record<string, string>; onClose: () => void; doneWord?: string }) {
  const { t } = props;
  const whole = (one: Sent) => `${linkOrigin()}${one.link}`;
  const [copied, setCopied] = useState("");
  const tip = useRef(0);
  useEffect(() => () => window.clearTimeout(tip.current), []);
  // Those taken back, or come in by, while the window is open: their links aren't left here to copy.
  const [ended, setEnded] = useState<Record<string, Word>>({});
  useLive((event) => {
    if (event.type !== "invites_changed") return;
    void callMethod("users.invites.list", props.at).then((answer) => {
      // quiet: the links stay as they were given, and the next change looks again.
      if (answer.ok) setEnded(Object.fromEntries(answer.invites.flatMap((one) => (one.status === "pending" ? [] : [[one.id, ENDED[one.status]]]))));
    });
  });
  const copy = async (one: Sent) => {
    if (!(await copyText(whole(one)))) return;
    window.clearTimeout(tip.current);
    setCopied(one.email);
    tip.current = window.setTimeout(() => setCopied(""), COPIED_TIP);
  };
  return (
    <>
      <p>{t(props.links.some((one) => one.mailed) ? "inviteMailNoLink" : "inviteNoMail")}</p>
      {props.links.map((one) => (
        <label key={one.email} className="m-wf-field">
          <span>{one.email}</span>
          <span className="m-wf-row m-hand-over-row">
            {ended[one.id ?? ""] ? <span className="m-dim" role="status">{t(ended[one.id ?? ""]!)}</span> : <>
            <input readOnly aria-label={one.email} value={whole(one)} onFocus={(event) => event.target.select()} />
            {copied === one.email && <span className="m-copied-tip" role="status">{t("inviteLinkCopiedOf", { name: one.email })}</span>}
            <button type="button" className="m-green" onClick={() => void copy(one)}><I.Copy size={16} /> {t("copy")}</button>
            </>}
          </span>
        </label>
      ))}
      <ReachLine />
      <div className="m-modal-buttons"><button type="button" className="m-plain" onClick={props.onClose}>{props.doneWord ?? t("close")}</button></div>
    </>
  );
}
