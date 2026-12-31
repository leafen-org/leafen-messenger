// The dialog adding people to a channel: whom to add as chips in its field, the
// workspace's people not in it suggested below — as one types, those who match
// in a list over the window, or that nobody does; a public channel may take
// everyone of the workspace at once instead. Those of this server's accounts who
// aren't in the workspace are found by name too, and come into both at once, as
// the workspace's own window invites them (InviteDialog.tsx) — as a member, or a
// guest of the channel alone (JoinAs.tsx). Where people of other organizations
// may come, a band at its foot says so. In an organization of
// several workspaces a line says only its people can be added; right after a
// channel is made it carries a way to skip it for now.
import { copyText } from "@leafen/shared-web/copyText";
import { fieldEnter, imeComposing } from "@leafen/shared-web/fieldKeyBoundary";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";

import { sayDone } from "./act";
import { callMethod, type SlackAnswer } from "./api";
import { AT, ChannelWords, useChannelLocked } from "./channelMark";
import { namesChannel } from "./channelName";
import type { ConversationNamed } from "./conversationsWire.generated";
import { broadcast } from "./liveBus";
import { Over } from "./Confirm";
import { acts, useChannelRules } from "./channelRules";
import { useConnectedPeople } from "./connectedPeople";
import { useGuest, useInvitesOutside } from "./guest";
import { RefusedInvites } from "./InviteOutcome";
import { ExternalMark } from "./Presence";
import { ShareWhy } from "./ShareWhy";
import { useChipPick } from "./chipPick";
import { byKeys } from "./menuKeys";
import { Namesake } from "./Namesake";
import * as I from "./icons";
import { JoinAs, useAsksFirst } from "./JoinAs";
import { Avatar } from "./ui";
import type { Words } from "./words";
import { usePlace } from "./adminPlaces";
import { useIsIn } from "./peopleIn";
import { calledBy, soCalledFirst } from "./peopleNames";
import type { InviteAccount, InviteSent } from "./invitesWire.generated";
import { useWhoHas } from "./whoHas";
import { AccountPicture } from "./ServerAccounts";
import { FIRST_CHOICES, OutsideSteps, type OutsideChoices, type OutsideStep } from "./OutsideSteps";

// How many are suggested at a time; the rest are found by name.
const MOST_SUGGESTED = 20;
// Some couldn't be invited: each is said by address or name, not one reason for all.
const REFUSED = "some_refused";

// Whoever was picked: someone of the workspace by their ID; by "email:", an address; by "account:", an account of
// the server's.
type Picked = { id: string; name: string; account?: InviteAccount };
const isMail = (one: Picked) => one.id.startsWith("email:");

export function AddPeople(props: {
  t: Words;
  // With the organizations it is shared with already, and those of them who only post.
  channel: { id: string; name: string; connected_team_ids?: string[]; connected_limited_team_ids?: string[] };
  people: { id: string; name: string }[];
  members: string[];
  // The workspaces whose people alone can be added, by name and by ID — the
  // channel's own, in an organization of several.
  org?: string;
  teams?: string[];
  // Its title instead of "Add people to #…", and a way on without adding.
  title?: ReactNode;
  // Adding them some other way than inviting them in (a direct message's
  // people make a group direct message with them).
  add?: (ids: string[]) => Promise<SlackAnswer>;
  // Its field's words, and a link to more under its suggestions (apps).
  placeholder?: string;
  more?: { words: string; run: () => void };
  onSkip?: () => void;
  // Everyone of the workspace at once instead of those named: how many they are, whether that is what is
  // chosen as it opens, and adding them, answered why it couldn't be done.
  everyone?: { count: number; chosen?: boolean; add: () => Promise<string> };
  onClose: () => void;
  onAdded: () => void;
  // A private channel warns first that those added read all of it, and
  // offers a new channel instead ("새 채널 생성").
  isPrivate?: boolean;
  // People of other organizations may be invited (channels shared between
  // Leafen servers), after the windows that ask of them (OutsideSteps): by
  // their email, each given an invitation link, or, once connected, by name,
  // the invitation sent to their own messenger.
  outside?: boolean;
  // Accounts of this server not in the workspace yet are found by name too.
  server?: boolean;
  // The workspace's name, and whoever invites (me, by their ID), as those windows say them.
  workspace?: string;
  inviter?: string;
  me?: string;
}) {
  const { t } = props;
  // A private channel is named with a lock (channelMark.tsx).
  const locked = useChannelLocked(props.channel.id, Boolean(props.isPrivate));
  // Whoever invites nobody from outside adds the workspace's own alone, whatever the window is asked with (guest.ts).
  const invites = useInvitesOutside();
  const outside = Boolean(props.outside) && invites, server = Boolean(props.server) && invites;
  const rules = useChannelRules(props.channel.id);
  // A new channel in its place is made by who may archive it, no guest, and takes its name: not one no channel is made by.
  const guest = useGuest(), renews = !guest && acts(rules, "can_archive") && namesChannel(props.channel.name);
  // The people of the channel's workspaces, and the one whoever is new comes into with it: of several, the first the
  // reader is in.
  const isIn = useIsIn(props.teams);
  const place = usePlace(props.teams?.[0]), at: Record<string, string> = place ? { team_id: place.id } : {};
  const [warned, setWarned] = useState(!props.isPrivate || Boolean(props.onSkip || props.add));
  const [fresh, setFresh] = useState(false);
  const [chosen, setChosen] = useState<Picked[]>([]);
  const [query, setQuery] = useState("");
  // Who matches is listed as one types, until Esc puts the list away.
  const [shut, setShut] = useState(false);
  const [all, setAll] = useState(Boolean(props.everyone?.chosen));
  // Its field is written in at once: as the window opens, and as naming them is chosen by a press (by the arrows the keys stay on the choice).
  const [writes, setWrites] = useState(true);
  const field = useRef<HTMLInputElement>(null);
  const [why, setWhy] = useState("");
  // What came of each invitation to another organization: its link, that it
  // was sent or waits for an administrator, or why there is none.
  const [links, setLinks] = useState<{ email: string; url?: string; sent?: boolean; why?: string }[]>([]);
  // The channel they are added to: the new one, from when it is made.
  const [into, setInto] = useState(props.channel.id);
  const [going, setGoing] = useState(false);
  // The windows asking of those by email (0 for none), what they chose, and
  // why what they sent was refused.
  const [step, setStep] = useState<OutsideStep | 0>(0);
  const [choices, setChoices] = useState<OutsideChoices>(FIRST_CHOICES);
  const [stepWhy, setStepWhy] = useState("");
  // Those the workspace couldn't take, each with why.
  const [refused, setRefused] = useState<InviteSent[]>([]);
  const guests = rules.prefs.guest_access?.enabled !== false;
  const as = guests ? choices.as : "member";
  // Whether whoever is new waits for an administrator's yes.
  const asking = useAsksFirst(props.me ?? "", as, chosen.some((one) => isMail(one) || one.account), at);
  const wanted = query.trim().toLowerCase();
  const address = !all && /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(wanted) ? wanted : "";
  const holder = useWhoHas(address);
  // Whoever has it is in the channel already: said, and nobody to add.
  const there = holder && props.members.includes(holder) ? holder : "";
  const suggested = soCalledFirst(props.people.filter(
    (person) => !props.members.includes(person.id) && !chosen.some((one) => one.id === person.id) && (calledBy(person, wanted) || person.id === holder) && isIn(person.id),
  ), query).slice(0, MOST_SUGGESTED);
  // Those of organizations connected already are found by name too, after its own people.
  const connected = useConnectedPeople(outside);
  const abroad = !wanted ? [] : soCalledFirst(connected.filter((person) => !props.members.includes(person.id) && !chosen.some((one) => one.id === person.id)
    && !props.people.some((one) => one.id === person.id) && (calledBy(person, wanted) || person.id === holder)), query).slice(0, MOST_SUGGESTED - suggested.length);
  // Those of the server's accounts who match, read again as one types: by name, and in an organization of several
  // workspaces, whose own people are all that is named, by the whole of an address.
  const [found, setFound] = useState<{ words: string; people: InviteAccount[] }>({ words: "", people: [] });
  const looks = !all && (server ? wanted !== "" : outside && address !== "");
  useEffect(() => {
    if (!looks) return;
    let current = true;
    const soon = setTimeout(() => {
      void callMethod("users.invites.accounts", { query: wanted, ...at }).then((answer) => current && setFound({ words: wanted, people: answer.ok ? answer.people : [] }));
    }, 150);
    return () => {
      current = false;
      clearTimeout(soon);
    };
  }, [looks, wanted, place?.id]);
  // One address is one person's: nobody is offered twice for it.
  const held = there !== "" || [...suggested, ...abroad].some((one) => one.id === holder);
  const picked = address !== "" && chosen.some((one) => one.id === holder || (one.account?.email ?? one.name).toLowerCase() === address);
  const unplaced: Picked[] = !looks || found.words !== wanted || (address && (held || picked)) ? [] : found.people
    .filter((one) => !one.is_member && !chosen.some((other) => other.account?.id === one.id))
    .map((one) => ({ id: `account:${one.id}`, name: one.name, account: one }))
    .slice(0, MOST_SUGGESTED);
  // Until it is known whose an address is, nobody is offered for it; one nobody here has is someone new's.
  const asked = address !== "" && (holder === undefined || (looks && found.words !== wanted));
  const outsider = outside && address && !asked && !held && !picked && !unplaced.some((one) => one.account!.email.toLowerCase() === address) ? wanted : "";
  const nameOf = (id: string) => props.people.find((one) => one.id === id)?.name ?? connected.find((one) => one.id === id)?.name ?? wanted;
  const first = suggested[0] ?? abroad[0] ?? (outsider ? { id: `email:${outsider}`, name: outsider } : unplaced[0]);
  const byEmail = chosen.filter(isMail);
  const byName = connected.filter((person) => chosen.some((one) => one.id === person.id));
  // An organization in the channel already keeps what it may do there: only one new to it is asked of.
  const newcomers = byName.filter((one) => !props.channel.connected_team_ids?.includes(one.team));
  const outsideEmails = choices.org === "outside" ? byEmail : [];
  const steps: OutsideStep[] = [
    ...(byEmail.length > 0 ? [1 as const] : []), ...(outsideEmails.length + newcomers.length > 0 ? [2 as const] : []), ...(outsideEmails.length + byName.length > 0 ? [3 as const] : []),
  ];
  const take = ({ id, name, account }: Picked) => {
    setChosen((now) => [...now, { id, name, account }]);
    setQuery("");
  };
  const chips = useChipPick(chosen.length, (at) => setChosen((now) => now.filter((_, other) => other !== at)));
  // Enter pressed before it is known whose the address is takes them as it is.
  const [pressed, setPressed] = useState("");
  useEffect(() => {
    if (!pressed || asked) return;
    setPressed("");
    if (pressed === wanted && first) take(first);
  }, [pressed, asked, wanted]);
  // Enter takes who matches first; the chips by their keys.
  const onKey = (event: KeyboardEvent<HTMLInputElement>) => {
    if (chips.keys(event) || imeComposing(event)) return;
    if (fieldEnter(event) && wanted && (first || asked)) {
      event.preventDefault();
      if (first) take(first);
      else setPressed(wanted);
    } else if (event.key === "Escape" && wanted && !shut) {
      event.preventDefault();
      setShut(true);
    }
  };
  // The new channel opens once it has come.
  const done = (channel = into) => {
    props.onAdded();
    if (channel !== props.channel.id) setTimeout(() => broadcast({ type: "open_message", channel }), 600);
  };
  // Those by email and of other organizations are asked of first; nothing is
  // sent before the last window's button.
  async function add() {
    if (going) return;
    if (all && props.everyone) {
      setGoing(true);
      const refused = await props.everyone.add();
      setGoing(false);
      return setWhy(refused);
    }
    if (chosen.length === 0) return;
    if (step === 0 && steps[0]) return setStep(steps[0]);
    setGoing(true);
    setWhy("");
    setStepWhy("");
    setRefused([]);
    const why = await addEach();
    setGoing(false);
    if (why && why !== REFUSED) (step ? setStepWhy : setWhy)(why);
  }
  // The channel first — the new one, where that was chosen —, then everyone
  // to it: nobody added is let into the old one by another way. Whoever is
  // in leaves the field, so adding again asks nobody twice.
  async function addEach(): Promise<string> {
    const accounts = chosen.filter((one) => one.account);
    const outside = chosen.filter((person) => isMail(person) || byName.some((one) => one.id === person.id));
    const inside = chosen.filter((person) => !person.account && !outside.includes(person)).map((one) => one.id);
    const starts = fresh && into === props.channel.id;
    let channel = into;
    if (starts || inside.length > 0) {
      const answer = props.add ? await props.add(inside) : await callMethod(starts ? "conversations.startOver" : "conversations.invite", {
        channel,
        users: inside.join(","),
        // The old one is put away only where they can be invited to the new.
        ...(starts && outsideEmails.length + byName.length > 0 ? { outside: "true" } : {}),
      });
      if (!answer.ok) return answer.error;
      if (starts) channel = (answer.channel as ConversationNamed).id;
      setInto(channel);
      setChosen([...accounts, ...outside]);
    }
    if (accounts.length > 0) {
      const why = await inviteIn({ accounts: accounts.map((one) => one.account!.id).join(",") }, channel);
      if (why) return why;
      setChosen(outside);
    }
    // Of this workspace, they are invited into it, and to this channel.
    if (byEmail.length > 0 && choices.org === "workspace") {
      const why = await inviteIn({ emails: byEmail.map((one) => one.name).join(","), message: choices.message.trim() }, channel);
      if (why) return why;
    }
    // Those of other organizations each get an invitation, with what they may
    // do in it and the note: by email a link to hand over, by name none.
    const made: typeof links = [];
    for (const one of [...outsideEmails.map(({ name }) => ({ name, to: { emails: name }, limited: choices.limited })), ...byName.map(({ id, name, team }) => ({
      name, to: { user_ids: id }, limited: newcomers.some((other) => other.id === id) ? choices.limited : Boolean(props.channel.connected_limited_team_ids?.includes(team)),
    }))]) {
      const invited = await callMethod("conversations.inviteShared", {
        channel, ...one.to, external_limited: String(one.limited), ...(choices.note.trim() ? { message: choices.note.trim() } : {}),
      });
      made.push(invited.ok ? { email: one.name, url: typeof invited.url === "string" ? invited.url : undefined, sent: !invited.requested } : { email: one.name, why: invited.error });
    }
    if (made.length === 1 && made[0]!.why && !starts && inside.length + accounts.length === 0 && !(byEmail.length > 0 && choices.org === "workspace")) return made[0]!.why;
    // Nothing to hand over or to say of them: they were sent.
    if (made.every((one) => one.sent && !one.url)) {
      if (made.length > 0) sayDone(t("outsideDMSent"));
      done(channel);
    } else setLinks(made);
    return "";
  }
  // Invitations to the workspace, as its own window sends them, which says what
  // became of them and hands over the links of those mailed nothing.
  async function inviteIn(whom: { emails?: string; accounts?: string; message?: string }, channel: string): Promise<string> {
    const answer = await callMethod("users.invites.send", { ...whom, ...at, type: as, channel_ids: channel });
    if (!answer.ok) return answer.error;
    const went = answer.invites.filter((one) => one.ok);
    broadcast({ type: "invites_sent", invites: went });
    // Whoever was invited leaves the field, so trying again invites the rest alone.
    setChosen((now) => now.filter((one) => !went.some((other) => (other.account ? one.account?.id === other.account : (one.account?.email ?? one.name).toLowerCase() === other.email.toLowerCase()))));
    const out = answer.invites.filter((one) => !one.ok);
    setRefused(out);
    return out.length > 0 ? REFUSED : "";
  }
  if (step && links.length === 0) {
    return (
      <OutsideSteps t={t} step={step} steps={steps} emails={byEmail.map((one) => one.name)} newcomers={[...outsideEmails, ...newcomers].map((one) => one.name)}
        invited={[...outsideEmails, ...byName].map((one) => one.name)} channel={props.channel.name}
        workspace={place?.name ?? props.workspace ?? ""} inviter={props.inviter ?? ""} choices={{ ...choices, as }} guests={guests} asking={asking} going={going} why={stepWhy} refused={refused}
        onChoose={(next) => setChoices((now) => ({ ...now, ...next }))} onStep={(next) => (setStepWhy(""), setRefused([]), setStep(next))}
        onSend={() => void add()} onClose={props.onClose} />
    );
  }
  if (links.length > 0) {
    return (
      <Over onClose={() => done()}>
        <div className="m-modal m-edit-dialog" role="dialog" aria-label={t("connectLinksMade")} onClick={(event) => event.stopPropagation()}>
          <div className="m-dialog-head">
            <h2>{t(links.some((one) => one.url) ? "connectLinksMade" : "connectInvites")}</h2>
            <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => done()}><I.Close size={18} /></button>
          </div>
          {links.some((one) => one.url) && <p>{t("connectLinksBody")}</p>}
          {links.map((one) => (
            <div key={one.email} className="m-connect-link">
              <strong>{one.email}</strong>
              {one.url ? (
                <>
                  <div className="m-name-field"><input readOnly value={one.url} onFocus={(event) => event.target.select()} /></div>
                  <button type="button" className="m-plain" onClick={() => void copyText(one.url!)}>{t("copyLink")}</button>
                </>
              ) : one.why ? <ShareWhy t={t} why={one.why} /> : <p className="m-dim">{t(one.sent ? "outsideDMSent" : "connectWaitsApproval")}</p>}
            </div>
          ))}
          <div className="m-modal-buttons"><button type="button" className="m-green" onClick={() => done()}>{t("done")}</button></div>
        </div>
      </Over>
    );
  }
  if (!warned) {
    const channel = props.channel.name;
    return (
      <Over onClose={props.onClose}>
        <div className="m-modal m-edit-dialog" role="dialog" aria-label={t("privateAddTitle")} onClick={(event) => event.stopPropagation()}>
          <div className="m-dialog-head">
            <h2>{t("privateAddTitle")}</h2>
            <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
          </div>
          <p>{t(renews ? "privateAddBody" : "privateAddBodyOnly", { channel })}</p>
          {renews && (
            <>
              <label className="m-preferences-choice">
                <input type="radio" name="private-add" checked={!fresh} onChange={() => setFresh(false)} />
                <span><strong>{t("privateAddKeep", { channel })}</strong><br />{t("privateAddKeepSub")}</span>
              </label>
              <label className="m-preferences-choice">
                <input type="radio" name="private-add" checked={fresh} onChange={() => setFresh(true)} />
                <span><strong>{t("privateAddNew")}</strong><br />{t("privateAddNewSub")}</span>
              </label>
            </>
          )}
          <div className="m-modal-buttons">
            <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
            <button type="button" className="m-green" onClick={() => setWarned(true)}>{t("wfContinue")}</button>
          </div>
        </div>
      </Over>
    );
  }
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-edit-dialog m-add-people" role="dialog" aria-label={t("addPeople")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <div>
            <h2>{props.title ?? <ChannelWords said={t("addPeopleTitle", { channel: `#${AT}` })} name={props.channel.name} locked={locked} size={18} />}</h2>
            <p className="m-dialog-sub-small"><ChannelWords said={`# ${AT}`} name={props.channel.name} locked={locked} /></p>
          </div>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}>
            <I.Close size={18} />
          </button>
        </div>
        {props.org && <p className="m-add-only">{t("onlyAddFrom", { org: props.org })}</p>}
        {props.everyone && (
          <div className="m-add-who" role="radiogroup" aria-label={t("addPeople")}>
            <label className="m-choice">
              <input type="radio" name="add-who" checked={all} onChange={() => setAll(true)} />
              <span>{sentencePlaces({ workspace: <b>{props.workspace}</b> }, (at) => t("addEveryone", { count: props.everyone!.count, ...at }))}</span>
            </label>
            <label className="m-choice">
              <input type="radio" name="add-who" checked={!all} onChange={() => (setWrites(!byKeys()), setAll(false))} onClick={() => byKeys() || field.current?.focus()} />
              <span>{t("addSpecific")}</span>
            </label>
          </div>
        )}
        {!all && <div className="m-add-field">
          <div className="m-name-field m-chip-field">
            {chosen.map((one, index) => (
              <span key={one.id} className="m-chip" {...chips.chip(index)}>
                {one.account ? <AccountPicture one={one.account} size={20} /> : isMail(one) ? <I.Send size={14} /> : <Avatar name={one.name} size={20} id={one.id} />}
                {one.name}
                <Namesake id={one.id} />
                <button type="button" aria-label={t("close")} onClick={() => setChosen((now) => now.filter((other) => other.id !== one.id))}>
                  <I.Close size={14} />
                </button>
              </span>
            ))}
            <input ref={field} autoFocus={writes} value={query} aria-label={t("addSpecific")} placeholder={chosen.length === 0 ? (props.placeholder ?? t("addPeopleExample")) : ""}
              onChange={(event) => (setQuery(event.target.value), setShut(false))} {...chips.words} onKeyDown={onKey} />
          </div>
          {wanted && !shut && !picked && (
            <div className="m-add-found" role="listbox" aria-label={t("suggestions")} onMouseDown={(event) => event.preventDefault()}>
              {suggested.map((person, at) => (
                <button key={person.id} type="button" role="option" aria-selected={at === 0} onClick={() => take(person)}>
                  <Avatar name={person.name} size={20} id={person.id} />
                  <strong>{person.name}</strong>
                  <Namesake id={person.id} />
                  {at === 0 && <kbd>Enter</kbd>}
                </button>
              ))}
              {abroad.map((person) => (
                <button key={person.id} type="button" role="option" aria-selected={person === first} onClick={() => take(person)}>
                  <Avatar name={person.name} size={20} id={person.id} />
                  <strong>{person.name}</strong>
                  <ExternalMark t={t} id={person.id} />
                  <span className="m-dim">{person.org}</span>
                  {person === first && <kbd>Enter</kbd>}
                </button>
              ))}
              {outsider && (
                <button type="button" role="option" aria-selected={suggested.length + abroad.length === 0} onClick={() => take({ id: `email:${outsider}`, name: outsider })}>
                  <I.Send size={16} />
                  {/* "{email} 초대", the address plain and the rest strong. */}
                  <span>{sentencePlaces({ email: outsider }, (at) => t("connectOutsideRow", at), (words) => <strong>{words}</strong>)}</span>
                  <kbd>Enter</kbd>
                </button>
              )}
              {unplaced.map((one) => (
                <button key={one.id} type="button" role="option" aria-selected={one === first} onClick={() => take(one)}>
                  <AccountPicture one={one.account!} size={20} />
                  {/* Said as an address is: they are invited, into the workspace too. */}
                  <span>{sentencePlaces({ email: <strong>{one.name}</strong> }, (places) => t("connectOutsideRow", places))}{one.account!.email && <small> {one.account!.email}</small>}</span>
                  {one === first && <kbd>Enter</kbd>}
                </button>
              ))}
              {there && (
                <button type="button" role="option" aria-selected={false} aria-disabled="true" className="m-add-there">
                  <Avatar name={nameOf(there)} size={20} id={there} />
                  <strong>{nameOf(there)}</strong>
                  <span className="m-dim">{t("why_already_in_channel")}</span>
                </button>
              )}
              {!first && !there && !asked && (!looks || found.words === wanted) && <p>{t(outside ? "addPeopleNoMatch" : "searchNoOffer")}</p>}
            </div>
          )}
        </div>}
        {!all && chosen.some((one) => one.account) && <JoinAs t={t} as={as} guests={guests} onPick={(as) => setChoices((now) => ({ ...now, as }))} />}
        {!all && !wanted && suggested.length > 0 && <p className="m-field-label">{t("suggestions")}</p>}
        {/* Their list scrolls in itself: the field and the buttons stay in sight. */}
        {!all && !wanted && suggested.length > 0 && <div className="m-suggestions">{suggested.map((person) => (
          <div key={person.id} className="m-suggested">
            <Avatar name={person.name} size={20} id={person.id} />
            <strong>{person.name}</strong>
            <Namesake id={person.id} />
            <button type="button" className="m-icon-button" aria-label={t("add")} onClick={() => take(person)}>
              <I.Plus size={18} />
            </button>
          </div>
        ))}</div>}
        {!all && !wanted && chosen.some(isMail) && <p className="m-add-hint">{t("addPeopleByName")}</p>}
        {props.more && <button type="button" className="m-link-button m-add-more" onClick={props.more.run}>{props.more.words}</button>}
        {why && <ShareWhy t={t} why={why} />}
        <RefusedInvites t={t} refused={refused} accounts={chosen.flatMap((one) => one.account ?? [])} />
        <div className="m-modal-buttons">
          {props.onSkip && !all && chosen.length === 0 ? (
            <button type="button" className="m-plain" onClick={props.onSkip}>{t("skip")}</button>
          ) : (
            <button type="button" className="m-green" disabled={(!all && chosen.length === 0) || going} onClick={() => void add()}>
              {t(asking && !all && chosen.every((one) => one.account) ? "inviteAskSend" : "add")}
            </button>
          )}
        </div>
        {outside && !all && (
          <div className="m-add-outside">
            <span aria-hidden="true">💡</span>
            <p><strong>{t("addOutsideAsk")}</strong> {t("addOutsideHow")}</p>
          </div>
        )}
      </div>
    </Over>
  );
}
