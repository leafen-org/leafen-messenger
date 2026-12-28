// Adding people of other organizations, or by an email no one here has, up to
// three windows after 추가: for an email, which organization they are of —
// another one's, invited to this channel alone, or this workspace's, invited
// into it as a member or a guest of the channel alone (JoinAs.tsx) with a
// message —, what an organization new to the channel may do in it (post and
// invite its coworkers, the choice at first, or only post), and a note sent
// with the invitation, its mail shown on asking where one is mailed. Back goes
// a window back, all chosen and written kept; only the last window's button
// sends.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { type ReactNode } from "react";

import { Over } from "./Confirm";
import { GuideLink } from "./guide";
import { RefusedInvites } from "./InviteOutcome";
import type { InviteSent } from "./invitesWire.generated";
import { JoinAs, type JoinsAs } from "./JoinAs";
import { OutsidePermission } from "./OutsidePermission";
import { ShareWhy } from "./ShareWhy";
import * as I from "./icons";
import { messengerLanguage, type Words } from "./words";
import { listed } from "./namesSaid";

/** The windows: 1 the organization, 2 the channel's permissions, 3 the note. */
export type OutsideStep = 1 | 2 | 3;

export type OutsideChoices = {
  // Of another organization, or of this workspace.
  org: "outside" | "workspace";
  // What this workspace's comes into it as.
  as: JoinsAs;
  // Only post (Slack's external_limited), or post and invite.
  limited: boolean;
  note: string;
  // The workspace invitation's words.
  message: string;
  preview: boolean;
};

export const FIRST_CHOICES: OutsideChoices = { org: "outside", as: "member", limited: false, note: "", message: "", preview: false };

// How long a note may be, as the server keeps it.
const MOST_NOTE = 560;

export function OutsideSteps(props: {
  t: Words;
  step: OutsideStep;
  // The windows asked, in their order: one is left out where there is nothing to ask.
  steps: OutsideStep[];
  // Those by email, those whose organization is new to the channel, and all who are invited.
  emails: string[];
  newcomers: string[];
  invited: string[];
  channel: string;
  workspace: string;
  inviter: string;
  choices: OutsideChoices;
  // Whether the channel lets guests in, and whether the workspace's
  // administrators are asked first.
  guests: boolean;
  asking: boolean;
  going: boolean;
  why: string;
  // Whom the workspace couldn't take.
  refused: InviteSent[];
  onChoose: (next: Partial<OutsideChoices>) => void;
  // 0 is the window they were added in.
  onStep: (step: OutsideStep | 0) => void;
  onSend: () => void;
  onClose: () => void;
}) {
  const { t, step, choices } = props;
  const asked = step === 1 ? props.emails : step === 2 ? props.newcomers : props.invited;
  const count = asked.length;
  const who = listed(asked);
  const title = step === 1 ? t("connectStepNew", { count }) : step === 2 ? t("connectPermTitle") : t("connectReadyTitle");
  const at = props.steps.indexOf(step);
  const following = props.steps[at + 1];
  const next = () => (following ? props.onStep(following) : props.onSend());
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-steps" role="dialog" aria-label={`${title} ${who}`} onClick={(event) => event.stopPropagation()}>
        <div className="m-steps-head">
          <h2>{title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={20} /></button>
        </div>
        <div className="m-steps-who">
          {step === 1 && who}
          {step === 2 && <span>{sentencePlaces({ who: namesSaid(asked) }, (at) => t("connectPermWhy", { count, ...at }))}</span>}
          {step === 3 && (
            <span className="m-steps-company">
              <I.Directory size={16} />
              <span><strong>{t("connectReadyFrom", { count })}</strong> {who}</span>
            </span>
          )}
        </div>
        <div className="m-steps-body">
          {step === 1 && <Organization {...props} />}
          {step === 2 && (
            <OutsidePermission t={t} legend={t("connectPermCan", { count })} limited={choices.limited} onLimited={(limited) => props.onChoose({ limited })} />
          )}
          {step === 3 && <Note {...props} />}
          {props.why && <ShareWhy t={t} why={props.why} />}
          <RefusedInvites t={t} refused={props.refused} accounts={[]} />
        </div>
        <div className="m-modal-buttons m-steps-foot">
          {step === 2 && <GuideLink to="what-people-of-another-organization-may-do" marked>{t("connectPermLearn")}</GuideLink>}
          <button type="button" className="m-plain" onClick={() => props.onStep(props.steps[at - 1] ?? 0)}>{t("stepBack")}</button>
          <button type="button" className="m-green" disabled={props.going} onClick={next}>
            {following ? t("next") : step === 1 && props.asking ? t("inviteAskSend") : t("connectSend", { count })}
          </button>
        </div>
      </div>
    </Over>
  );
}

// The first window's two cards, and, for this workspace's, its message.
function Organization(props: Parameters<typeof OutsideSteps>[0]) {
  const { t, choices } = props;
  return (
    <>
      <fieldset className="m-steps-set">
        <legend>{t("connectStepFrom")}</legend>
        <div className="m-steps-cards">
          <Card on={choices.org === "outside"} pick={() => props.onChoose({ org: "outside" })} picture={<I.Send size={44} />}
            title={t("connectStepOutside")} about={t("connectStepOutsideAbout")} />
          <Card on={choices.org === "workspace"} pick={() => props.onChoose({ org: "workspace" })} picture={<I.People size={44} />}
            title={t("connectStepOwn")} about={t("connectStepOwnAbout", { workspace: props.workspace })} />
        </div>
      </fieldset>
      {choices.org === "workspace" && <JoinAs t={t} as={choices.as} guests={props.guests} onPick={(as) => props.onChoose({ as })} />}
      {choices.org === "workspace" && (
        <label className="m-steps-label">
          <span>{t("connectStepMessage")} <span className="m-dim">{t("connectStepOptional")}</span></span>
          <textarea rows={3} maxLength={MOST_NOTE} value={choices.message} placeholder={t("connectStepMessageHint")} onChange={(event) => props.onChoose({ message: event.target.value })} />
        </label>
      )}
    </>
  );
}

// The last window's note, inside the mail it goes in when that is shown.
function Note(props: Parameters<typeof OutsideSteps>[0]) {
  const { t, choices } = props;
  // One invited by name is told in their own messenger, and is mailed nothing.
  const mailed = props.emails.length > 0;
  const field = (
    <span className="m-steps-note">
      <textarea autoFocus rows={4} maxLength={MOST_NOTE} value={choices.note} placeholder={t("connectNoteHint")} aria-label={t("connectNoteLabel")}
        onChange={(event) => props.onChoose({ note: event.target.value })} />
      {!(mailed && choices.preview) && <span className="m-steps-left" aria-hidden>{MOST_NOTE - [...choices.note].length}</span>}
    </span>
  );
  const subject = t("connectMailSubject", { person: props.inviter, channel: props.channel });
  return (
    <>
      <div className="m-steps-label"><span>{t("connectNoteLabel")}</span></div>
      {mailed && choices.preview ? (
        <div className="m-steps-mail">
          <p className="m-steps-mail-meta">{t("connectMailTo", { to: listed(props.emails) })}<br />{t("connectMailSubjectLine", { subject })}</p>
          <p className="m-steps-mail-line">{t("connectMailLine", { person: props.inviter, channel: props.channel })}</p>
          {field}
        </div>
      ) : field}
      {mailed && (
        <button type="button" className="m-marker-link m-steps-preview" onClick={() => props.onChoose({ preview: !choices.preview })}>
          {t(choices.preview ? "connectMailHide" : "connectMailShow")}
        </button>
      )}
    </>
  );
}

function Card(props: { on: boolean; pick: () => void; picture: ReactNode; title: string; about: string }) {
  return (
    <label className="m-steps-card" data-on={props.on || undefined}>
      <span className="m-steps-picture" aria-hidden>{props.picture}</span>
      <span className="m-steps-card-words">
        <input type="radio" name="outside-org" checked={props.on} onChange={props.pick} />
        <span><strong>{props.title}</strong><br /><span className="m-dim">{props.about}</span></span>
      </span>
    </label>
  );
}

// Names and addresses as a sentence says them ("a", "a and b", "a, b, and c"), each in bold.
const namesSaid = (names: string[]): ReactNode => new Intl.ListFormat(messengerLanguage(), { type: "conjunction" }).formatToParts(names)
  .map((part, at) => (part.type === "element" ? <strong key={at}>{part.value}</strong> : part.value));
