// A person's profile: the pane in the thread's place (pressing a name) — the
// photo (one's own with "사진 업로드"), the full name (one's own with "편집"),
// how it is said, the status, the local time, the buttons (one's own: 상태 설정
// · 다음으로 보기 · ⋮; another's: PersonButtons.tsx and ⋮), contact
// information, the conversations with them and "내 소개" — and the card a name
// shows when hovered. Both head with who someone is, their full name, however
// they are called where it was pressed; and say of an account deactivated, or
// not made yet, that it is. "다음으로 보기" shows one's own as a coworker or
// someone of another organization sees it, until "미리보기 종료".
import { useContext, useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from "react";
import { ACCOUNT_PAGE_PATH } from "@leafen/shared-web/commonSignIn";
import { openOwnPlace } from "@leafen/shared-web/ownPlaces";
import { sidesOf } from "@leafen/shared-web/readingSides";

import { acted } from "./act";
import { EmojiFace } from "./EmojiFace";
import { HidePerson, useHiddenPeople } from "./hidePeople";
import { useAccountMay } from "./accountMay";
import { AppCard } from "./AppCard";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { PersonButtons } from "./PersonButtons";
import { profileLink } from "./address";
import { calledName, fullName, inUse } from "./personName";
import { NamePlay } from "./NameRecording";
import { OwnFields, sectionHas, useOwnFields } from "./OwnFields";
import { usePersonIn } from "./personIn";
import { useOutsiderNow, zoneKnown } from "./outsiderNow";
import { useTheirOrganization } from "./theirOrganization";
import { PausedLine, PresenceDot, PresenceMark, presenceWords, statusWords } from "./Presence";
import { useProfileNames } from "./profileNames";
import { usePresence } from "./usePresence";
import type { RawChannel } from "./raw";
import { RecentTalks, talkWith } from "./RecentTalks";
import { Avatar } from "./ui";
import { usePaneHead } from "./sidePane";
import { PeopleContext, statusOf, type User } from "./usePeople";
import type { ProfileOutside } from "./usersWire.generated";
import type { Words } from "./words";
import { MenuParts } from "./MenuParts";
import { clockShape } from "./myPrefs";
import { Menu } from "./Under";
import { useGuest } from "./guest";
import { GuestBand, GuestFacts, guestWords } from "./GuestFacts";
import { noted } from "./namesSaid";
import { useVips } from "./vips";
import { EVERY, useRules } from "./workspaceRules";

type Shown = { t: Words; language: string; me: string };

/** The time where a person is, as "현지 시간 오후 4:05". */
export function localTime(o: { language: string }, user: User): string {
  try {
    return new Intl.DateTimeFormat(o.language, { ...clockShape(), timeZone: user.tz || undefined }).format(new Date());
  } catch {
    return new Intl.DateTimeFormat(o.language, clockShape()).format(new Date());
  }
}

// The menu under its button, over it where the pane has no room below.
function PersonMore({ t, rows, onClose }: { t: Words; rows: () => Parameters<typeof MenuParts>[0]["rows"]; onClose: () => void }) {
  const own = useRef<HTMLDivElement>(null);
  const [up, setUp] = useState(false);
  useLayoutEffect(() => {
    const box = own.current?.getBoundingClientRect();
    // The pane it is in ends over the band at the window's foot, where there is one.
    const end = own.current?.closest(".m-thread")?.getBoundingClientRect().bottom ?? window.innerHeight;
    if (box && box.bottom > end - 8 && box.top - box.height - 40 > 8) setUp(true);
  }, []);
  return (
    <Menu box={own} className={`m-profile-more${up ? " m-profile-more-up" : ""}`} onClose={onClose}>{() => <MenuParts t={t} menu="person" rows={rows()} />}</Menu>
  );
}

type ViewAs = "" | "coworker" | "external";

/** "다음으로 보기": whom one's own profile is shown as seen by. */
function ViewAsMenu({ t, workspace, icon, onPick, onClose }: { t: Words; workspace: string; icon?: string; onPick: (as: ViewAs) => void; onClose: () => void }) {
  return (
    <Menu className="m-profile-view-as" onClose={onClose}>{() => <>
      <button type="button" role="menuitem" onClick={() => (onClose(), onPick("coworker"))}>
        <span className="m-profile-org-icon">{icon ? <img src={icon} alt="" /> : initialsOf(workspace)}</span>
        <span>{t("viewAsCoworker", { workspace })}</span>
      </button>
      <button type="button" role="menuitem" onClick={() => (onClose(), onPick("external"))}>
        <I.People size={18} />
        <span>{t("viewAsExternal")}</span>
      </button>
    </>}</Menu>
  );
}

const initialsOf = (name: string) => name.split(/\s+/).filter(Boolean).slice(0, 2).map((word) => word[0]).join("").toUpperCase();

export function ProfilePane(o: Shown & {
  user: User;
  workspace: string;
  // The workspace before the reader, "" for none: the profile is as it shows it.
  place?: string;
  channels: RawChannel[];
  onClose: () => void;
  onOpen: (channel: string) => void;
  onEdit: (what: "profile" | "contact" | "about") => void;
  onPhoto: () => void;
  onMessage: (id: string) => void;
  onStatus: () => void;
  onClearStatus: () => void;
  onAway: (away: boolean) => void;
  onPreferences: () => void;
  onFiles: (id: string) => void;
  onCopy: (text: string, said: string) => void;
}) {
  const { t } = o;
  const whole = usePersonIn(o.user, o.place);
  // Whom one's own is shown as seen by; "" for one's own view. As another organization sees it, it is what the server
  // lets out of it, which the server says: nothing here chooses.
  const [viewAs, setView] = useState<ViewAs>("");
  const [outside, setOutside] = useState<ProfileOutside | null>(null);
  const setViewAs = (as: ViewAs) => {
    if (as !== "external") return setView(as);
    void acted("users.profile.outside").then((answer) => {
      if (!answer.ok) return;
      setOutside(answer.profile);
      setView(as);
    });
  };
  const user = viewAs === "external" && outside ? seenOutside(whole, outside) : whole;
  const [asMenu, setAsMenu] = useState<"" | "button" | "band">("");
  const mine = user.id === o.me && !viewAs;
  const [more, setMore] = useState(false);
  const theirOrg = useTheirOrganization(user);
  useOutsiderNow(user);
  // Someone being hidden, asked about first (hidePeople.tsx).
  const [hiding, setHiding] = useState(false);
  const head = usePaneHead(o.onClose);
  const hidden = useHiddenPeople().includes(user.id);
  const status = statusOf(user);
  const presence = usePresence(user.id);
  const profile = user.profile ?? {};
  const icon = useContext(PeopleContext).icon;
  const guest = useGuest();
  const vip = useVips().ids.includes(user.id);
  // Another's profile says what the workspace shows of it, as the server tells it (personIn.ts); one's own is told whole, what
  // others don't see of it left out.
  const rules = useRules(o.place || EVERY);
  const may = useAccountMay(EVERY);
  const self = user.id === o.me;
  const pronouns = !self || rules.pronouns ? profile.pronouns : "";
  const phone = !self || (rules.phones && viewAs !== "external") ? profile.phone : "";
  // The parts the workspace turned off (admin › 프로필).
  const off = self ? rules.profileHidden.split(",") : [];
  const said = off.includes("name_pronunciation") ? "" : profile.name_pronunciation;
  const own = useOwnFields(user.id, o.place);
  const names = useProfileNames(t);
  // A section of the workspace's fields, as it shows: its name, its fields,
  // and on one's own the way to fill them in.
  const fieldSection = (section: "people" | "org" | "other") => !off.includes(section) && sectionHas(own.fields, own.values, section, mine) && (
    <section key={section} className="m-profile-section">
      <div className="m-profile-section-head">
        <h3>{names.name(section)}</h3>
        {mine && <button type="button" className="m-link-button" onClick={() => o.onEdit("about")}>{t("edit")}</button>}
      </div>
      <OwnFields t={t} language={o.language} user={user.id} place={o.place} section={section} mine={mine} onAdd={() => o.onEdit("about")} />
    </section>
  );
  // Contact information is there while there is some: an address the workspace shows (or, seen from outside, lets out), a phone number or a field of its own.
  const emailed = Boolean(profile.email) && (viewAs === "external" || !off.includes("email") && (mine || !self || rules.emails !== "none"));
  // A guest here, as whoever is here sees them.
  const guestHere = viewAs !== "external" && guestWords(t, user) !== "";
  const link = profileLink(user.id);
  // A line of its ⋮: one that opens a page of its own (out), one said in red (danger).
  const line = (words: string, run: () => void, how?: "out" | "danger") => (
    <button type="button" role="menuitem" className={how === "danger" ? "m-danger-item" : undefined} onClick={() => (setMore(false), run())}>
      <span>{words}</span>
      {how === "out" && <I.OpenInNew size={16} />}
    </button>
  );
  const asMenuOf = (from: "button" | "band") => asMenu === from && <ViewAsMenu t={t} workspace={o.workspace} icon={icon} onPick={setViewAs} onClose={() => setAsMenu("")} />;
  const dots = (
    <span className="m-activity-filterholder">
      <button type="button" className="m-outline m-profile-dots" aria-label={t("moreActions")} onClick={() => setMore(!more)}><I.Kebab size={20} /></button>
      {more && (
        <PersonMore t={t} onClose={() => setMore(false)} rows={() => ({
          // Someone else's with an account in use, by a member and not a guest.
          share: user.id !== o.me && !guest && inUse(user)
            && line(t("shareContact"), () => broadcast({ type: "share_contact", user: user.id, name: calledName(user), org: user.is_external ? theirOrg : o.workspace })),
          "copy-shown-name": !user.deleted && line(t("copyDisplayName", { name: `@${calledName(user)}` }), () => o.onCopy(`@${calledName(user)}`, t("copied"))),
          "copy-link": line(t("copyProfileLink"), () => o.onCopy(link, t("linkCopied"))),
          "copy-id": line(t("copyMemberID"), () => o.onCopy(user.id, t("copied"))),
          files: line(mine ? t("myFiles") : t("viewFiles"), () => o.onFiles(user.id)),
          away: mine && line(t(presence.active ? "setAwayPlain" : "setActivePlain"), () => o.onAway(presence.active)),
          preferences: mine && line(t("viewPreferences"), o.onPreferences),
          account: mine && line(t("accountSettings"), () => openOwnPlace(ACCOUNT_PAGE_PATH), "out"),
          passkey: mine && line(t("protectWithPasskey"), () => openOwnPlace(ACCOUNT_PAGE_PATH), "out"),
          // Undone in Preferences.
          hide: user.id !== o.me && inUse(user) && !hidden
            && line(t("hidePersonNamed", { name: calledName(user) }), () => setHiding(true), "danger"),
        })} />
      )}
    </span>
  );
  const top = (title: string) => (
    <div className="m-thread-head">
      <div>
        {head.back && <button type="button" className="m-icon-button" aria-label={t("back")} title={t("back")} onClick={head.back}><I.CaretLeft size={18} /></button>}
        <span className="m-shortcuts-title">{title}</span>
      </div>
      {head.close && (
        <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={head.close}>
          <I.Close size={18} />
        </button>
      )}
    </div>
  );
  // An app has no clock and no contact of its own: what its card says of it.
  if (isApp(user)) return (
    <aside className="m-thread m-profile" aria-label={t("appWord")}>
      {top(t("appWord"))}
      <div className="m-profile-in">
        <AppCard t={t} user={user} onMessage={() => o.onMessage(user.id)} onClose={o.onClose} more={dots} />
      </div>
    </aside>
  );
  return (
    <aside className="m-thread m-profile" aria-label={t("profile")}>
      {top(t("profile"))}
      <div className="m-profile-in">
        {viewAs && (
          <div className="m-profile-preview">
            <span className="m-activity-filterholder">
              <button type="button" className="m-profile-as" aria-expanded={asMenu === "band"} onClick={() => setAsMenu(asMenu ? "" : "band")}>
                {t(viewAs === "coworker" ? "viewingAsCoworker" : "viewingAsExternal")} <I.Caret size={14} />
              </button>
              {asMenuOf("band")}
            </span>
            <button type="button" className="m-green m-profile-exit" onClick={() => setViewAs("")}>{t("exitPreview")}</button>
          </div>
        )}
        <div className="m-profile-body">
          <div className="m-profile-photo">
            {viewAs === "external" && profile.outside_image_512
              ? <img className="m-avatar m-avatar-photo" src={profile.outside_image_512} alt="" style={{ width: 256, height: 256 }} />
              : <Avatar name={calledName(user)} size={256} id={user.id} />}
            {mine && may("edit_profile_photo") && <button type="button" className="m-profile-upload" onClick={o.onPhoto}>{t("uploadPhoto")}</button>}
            {viewAs === "external" && (
              <span className="m-profile-org">
                <span className="m-profile-org-icon">{icon ? <img src={icon} alt="" /> : initialsOf(o.workspace)}</span>
                {o.workspace}
              </span>
            )}
            {user.deleted && <span className="m-profile-state m-profile-gone"><I.Archive size={12} /> {t("deactivatedAccount")}</span>}
            {user.is_invited_user ? (
              <span className="m-profile-state">
                <I.Envelope size={20} /> <span>{t("invitedMember")}</span>
                <span className="m-profile-state-why" role="img" aria-label={t("invitedMemberWhy")} title={t("invitedMemberWhy")}><I.Help size={20} /></span>
              </span>
            ) : viewAs !== "external" && <GuestBand t={t} user={user} />}
          </div>
          <div className="m-profile-name">
            <h2>
              {fullName(user)}
              {vip && <span className="m-profile-vip-mark" role="img" aria-label="VIP"><I.Vip size={18} filled /></span>}
            </h2>
            {profile.name_recording && !off.includes("name_recording") && <NamePlay t={t} url={profile.name_recording.url} />}
            {mine && <button type="button" className="m-link-button" onClick={() => o.onEdit("profile")}>{t("edit")}</button>}
          </div>
          {profile.title && <p className="m-profile-title">{profile.title}</p>}
          {(pronouns || said) && <p className="m-profile-quiet m-profile-said">{[pronouns, said].filter(Boolean).join(" · ")}</p>}
          {viewAs !== "external" && <OwnFields t={t} language={o.language} user={user.id} place={o.place} section="header" />}
          {mine && !profile.name_pronunciation && !profile.name_recording && !(off.includes("name_pronunciation") && off.includes("name_recording")) && (
            <button type="button" className="m-link-button m-profile-add" onClick={() => o.onEdit("profile")}><I.Plus size={15} />{t("addPronunciation")}</button>
          )}
          <div className="m-profile-facts">
            {user.deleted ? null : viewAs === "external" ? outside?.dnd && <PausedLine t={t} id={user.id} /> : user.is_external ? <PausedLine t={t} id={user.id} />
              : <p className="m-profile-line"><span className="m-profile-icon"><PresenceDot presence={presence} size={16} label="" /></span> {presenceWords(t, presence)}</p>}
            {status && !user.deleted && (
              <p className="m-profile-line">
                <span className="m-profile-icon m-status-emoji"><EmojiFace name={status.emoji} /></span> {statusWords(t, status.text, status.canonical)}
                {mine && (
                  <button type="button" className="m-icon-button m-status-clear" aria-label={t("clearStatus")} onClick={o.onClearStatus}><I.Close size={12} /></button>
                )}
              </p>
            )}
            {!user.deleted && (viewAs === "external" ? Boolean(user.tz) : zoneKnown(user)) && <p className="m-profile-line"><span className="m-profile-icon"><I.Clock size={20} /></span> {t("localTime", { time: localTime(o, user) })}</p>}
          </div>
          {mine ? (
            <div className="m-profile-buttons">
              <span className="m-profile-as-holder">
                <button type="button" className="m-outline" onClick={o.onStatus}>{t(status ? "editStatus" : "setStatus")}</button>
              </span>
              <span className="m-activity-filterholder m-profile-as-holder">
                <button type="button" className="m-outline" aria-expanded={asMenu === "button"} onClick={() => setAsMenu(asMenu ? "" : "button")}>
                  <span className="m-profile-as-words">{t("viewAs")}</span> <I.Caret size={14} />
                </button>
                {asMenuOf("button")}
              </span>
              {dots}
            </div>
          ) : (
            <PersonButtons t={t} user={user} me={o.me} talk={talkWith(o.channels, user.id)} icon={20} onMessage={() => o.onMessage(user.id)} onCopy={o.onCopy}>{dots}</PersonButtons>
          )}
        </div>
        {(mine || emailed || phone || guestHere || (viewAs !== "external" && sectionHas(own.fields, own.values, "contact", false))) && <section className="m-profile-section">
          <div className="m-profile-section-head">
            <h3>{names.name("contact")}</h3>
            {mine && <button type="button" className="m-link-button" onClick={() => o.onEdit("contact")}>{t("edit")}</button>}
          </div>
          {emailed && (
            <div className="m-profile-contact">
              <span className="m-file-mark m-link-mark"><I.At size={16} /></span>
              <span>
                <small>{t("emailAddress")}</small>
                {user.deleted ? <span>{profile.email}</span> : <a href={`mailto:${profile.email}`}>{profile.email}</a>}
              </span>
            </div>
          )}
          {phone ? (
            <div className="m-profile-contact">
              <span className="m-file-mark m-link-mark"><I.Headphones size={16} /></span>
              <span>
                <small>{t("phoneNumber")}</small>
                <a href={`tel:${phone}`}>{phone}</a>
              </span>
            </div>
          ) : (
            mine && rules.phones && <button type="button" className="m-link-button m-profile-add" onClick={() => o.onEdit("contact")}><I.Plus size={15} />{t("addPhoneNumber")}</button>
          )}
          {viewAs !== "external" && <OwnFields t={t} language={o.language} user={user.id} place={o.place} section="contact" />}
          {guestHere && <GuestFacts t={t} user={user} by={own.by} onOpen={o.onOpen} />}
        </section>}
        {user.id !== o.me && <RecentTalks t={t} id={user.id} me={o.me} channels={o.channels} onOpen={o.onOpen} />}
        {viewAs !== "external" && (["people", "org"] as const).map((one) => fieldSection(one))}
        {viewAs === "external" ? (
          <section className="m-profile-section">
            <div className="m-profile-section-head"><h3>{t("permConnect")}</h3></div>
            <p className="m-profile-line">{t("notifyNothing")}</p>
          </section>
        ) : (
          !off.includes("about") && (mine || profile.start_date || sectionHas(own.fields, own.values, "about", false)) && (
            <section className="m-profile-section">
              <div className="m-profile-section-head">
                <h3>{names.name("about")}</h3>
                {mine && <button type="button" className="m-link-button" onClick={() => o.onEdit("about")}>{t("edit")}</button>}
              </div>
              {off.includes("start_date") ? null : profile.start_date ? (
                <p className="m-own-field">
                  <small>{t("startDate")}</small>
                  <span>{new Intl.DateTimeFormat(o.language, { dateStyle: "long" }).format(new Date(`${profile.start_date}T00:00`))}</span>
                </p>
              ) : (
                mine && <button type="button" className="m-link-button m-profile-add" onClick={() => o.onEdit("about")}><I.Plus size={15} />{t("addStartDate")}</button>
              )}
              <OwnFields t={t} language={o.language} user={user.id} place={o.place} mine={mine} onAdd={() => o.onEdit("about")} />
            </section>
          )
        )}
        {viewAs !== "external" && fieldSection("other")}
        {hiding && <HidePerson t={t} id={user.id} name={calledName(user)} onClose={() => setHiding(false)} />}
      </div>
    </aside>
  );
}

/** Someone as another organization is told of them: no more than that, with the photo of theirs for outside. */
const seenOutside = (user: User, told: ProfileOutside): User => ({
  ...user, name: told.real_name, real_name: told.real_name, tz: told.tz ?? "", tz_offset: told.tz ? user.tz_offset : undefined,
  profile: {
    email: told.email, outside_image_512: user.profile?.outside_image_512, real_name: told.real_name, display_name: told.display_name ?? "", title: told.title,
    pronouns: told.pronouns, name_pronunciation: told.name_pronunciation, status_text: told.status_text ?? "", status_text_canonical: told.status_text_canonical,
    status_emoji: told.status_emoji ?? "", status_expiration: told.status_expiration ?? 0,
  } as User["profile"],
});

/** Whether it is an app's bot, the app in use. */
const isApp = (user: User) => Boolean(user.is_bot && user.profile?.api_app_id && !user.deleted);

/** The card a name shows when hovered: photo, full name, status, local time and its buttons. */
type CardProps = Shown & {
  user: User;
  channels: RawChannel[];
  anchor: DOMRect;
  /** Opened by the keys, which are its own then. */
  keys: boolean;
  onKeep: (keep: boolean) => void;
  onMessage: (id: string) => void;
  onOpen: (id: string) => void;
  onPhoto: () => void;
  onStatus: () => void;
  onCopy: (text: string, said: string) => void;
  onCalled: () => void;
};

// Its width (person.css).
const CARD = 342;

/** Where a card stands at the name it is of (anchor): over it, under it where
 * there is no room over it, and where neither has, as low as the window takes it
 * whole. By its own height, which grows as what it says is read. */
function useCardPlace(anchor: DOMRect) {
  const own = useRef<HTMLDivElement>(null);
  const start = Math.max(8, Math.min(sidesOf(anchor).start, window.innerWidth - CARD - 8));
  const [place, setPlace] = useState<CSSProperties>({ insetInlineStart: start, top: anchor.bottom + 6, visibility: "hidden" });
  useLayoutEffect(() => {
    const box = own.current;
    if (!box) return;
    const set = () => {
      const lowest = window.innerHeight - box.offsetHeight - 8;
      setPlace({ insetInlineStart: start, ...(anchor.top - box.offsetHeight - 6 >= 8 ? { bottom: window.innerHeight - anchor.top + 6 } : { top: Math.max(8, Math.min(anchor.bottom + 6, lowest)) }) });
    };
    set();
    const sized = new ResizeObserver(set);
    sized.observe(box);
    return () => sized.disconnect();
  }, [anchor]);
  return [own, place] as const;
}

export function ProfileCard(o: CardProps) {
  const { t, user } = o;
  useOutsiderNow(user);
  const mine = user.id === o.me;
  const may = useAccountMay(EVERY);
  const status = statusOf(user);
  const [own, place] = useCardPlace(o.anchor), stands = place.visibility !== "hidden";
  // Till its place is known it isn't seen, and what isn't seen takes no keys: opened by a key, that was when it was given them.
  useEffect(() => {
    if (o.keys && stands) own.current?.querySelector<HTMLElement>("button")?.focus();
  }, [o.keys, o.anchor, stands]);
  if (isApp(user)) return (
    <div ref={own} className="m-profile-card" style={place} onMouseEnter={() => o.onKeep(true)} onMouseLeave={() => o.onKeep(false)}>
      <AppCard t={t} user={user} onMessage={() => o.onMessage(user.id)} onClose={o.onCalled} />
    </div>
  );
  return (
    <div ref={own} className={`m-profile-card${user.deleted ? " m-profile-card-gone" : ""}`} style={place}
      onMouseEnter={() => o.onKeep(true)} onMouseLeave={() => o.onKeep(false)}>
      {user.deleted ? <div className="m-profile-card-role"><I.Archive size={12} /> {t("deactivatedAccount")}</div>
        : user.is_primary_owner || user.is_owner ? <div className="m-profile-card-role">{t("workspaceOwner")}</div>
        : guestWords(t, user) && <div className="m-profile-card-role"><I.Stop size={12} filled /> {guestWords(t, user)}</div>}
      <button type="button" className="m-profile-card-who" onClick={() => o.onOpen(user.id)}>
        <Avatar name={calledName(user)} size={72} id={user.id} />
        <span>
          <strong>{mine ? noted(fullName(user), t("meWord")) : fullName(user)} {!user.deleted && <PresenceMark t={t} id={user.id} />}</strong>
          {user.profile?.title && <small>{user.profile.title}</small>}
        </span>
      </button>
      {status && !user.deleted && (
        <p className="m-profile-line"><span className="m-status-emoji"><EmojiFace name={status.emoji} /></span> {statusWords(t, status.text, status.canonical)}</p>
      )}
      {user.is_external && !user.deleted && <PausedLine t={t} id={user.id} />}
      {!user.deleted && zoneKnown(user) && <p className="m-profile-line"><I.Clock size={20} /> {t("localTime", { time: localTime(o, user) })}</p>}
      {mine ? (
        <div className="m-profile-buttons">
          <button type="button" className="m-outline" onClick={o.onStatus}>{t(status ? "editStatus" : "setStatus")}</button>
          {may("edit_profile_photo") && <button type="button" className="m-outline" onClick={o.onPhoto}>{t("uploadPhoto")}</button>}
        </div>
      ) : (
        <PersonButtons t={t} user={user} me={o.me} talk={talkWith(o.channels, user.id)} icon={16}
          onMessage={() => o.onMessage(user.id)} onCopy={o.onCopy} onCalled={o.onCalled} />
      )}
    </div>
  );
}
