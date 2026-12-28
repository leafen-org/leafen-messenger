// What a channel's members do there themselves, lines of its settings in an
// organization of several workspaces: whether the workspace's automated
// messages are said in it, and — each turned off for them, left to those who
// manage the channel — archiving it, inviting people of other organizations,
// its workflows, its description and its topic. A private channel in several of
// the organization's workspaces has one more, adding the organization's people
// to it, for its members and for its guests; elsewhere guests have none.
import { useState } from "react";

import { AT, ChannelWords } from "./channelMark";
import { keep, Window } from "./ChannelPermissions";
import type { ChannelRules, MemberAct } from "./channelRules";
import { Confirm } from "./Confirm";
import * as I from "./icons";
import type { Word, Words } from "./words";

const ACTS: [MemberAct, Word][] = [
  ["can_archive", "actArchive"],
  ["can_invite_external", "actInvite"],
  ["can_manage_workflows", "actWorkflows"],
  ["can_set_purpose", "actPurpose"],
  ["can_set_topic", "actTopic"],
];
const ADDS: [MemberAct, Word] = ["can_add_people", "actAddPeople"];

// several: whether it is in more than one of the organization's workspaces.
type Line = { t: Words; channel: { id: string; name: string; is_private?: boolean }; rules: ChannelRules; manages: boolean; several?: boolean };

/** Whether the workspace's automated messages are said there. */
export function AutomatedRow({ t, channel, rules, manages }: Line) {
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const on = rules.prefs.automated_messages?.enabled !== false;
  const turn = async () => {
    setBusy(true);
    const went = await keep(channel.id, { automated_messages: { enabled: !on } });
    setBusy(false);
    if (went) setAsking(false);
  };
  return (
    <div className="m-card-row">
      <div>
        <strong>{t("autoReplies")}</strong>
        <p className="m-card-state">
          {on ? <I.Check size={16} className="m-state-on" /> : <I.Close size={16} className="m-state-off" />}
          {t(on ? "autoHereOn" : "autoHereOff")}
        </p>
      </div>
      {manages && <button type="button" className="m-link-button" onClick={() => setAsking(true)}>{t(on ? "turnOff" : "turnOn")}</button>}
      {asking && (
        <Confirm t={t} title={t(on ? "autoHereOffTitle" : "autoHereOnTitle")} yes={t(on ? "turnOff" : "turnOn")} off={busy} onClose={() => setAsking(false)} onYes={() => void turn()}>
          <p><ChannelWords said={t(on ? "autoHereOffHelp" : "autoHereOnHelp", { channel: AT })} name={channel.name} locked={channel.is_private} size={15} /></p>
        </Confirm>
      )}
    </div>
  );
}

/** What its members do themselves, and its window. */
export function MemberActsRow({ t, channel, rules, manages, several }: Line) {
  const [editing, setEditing] = useState(false);
  const all = several && channel.is_private ? [ADDS, ...ACTS] : ACTS;
  const may = all.filter(([act]) => rules.prefs[act]?.enabled !== false);
  return (
    <div className="m-card-row">
      <div>
        <strong>{t("memberActs")}</strong>
        {may.length === 0 && <p>{t("memberActsNone")}</p>}
        {may.map(([act, word]) => <p key={act} className="m-card-state"><I.Check size={16} className="m-state-on" />{t(word)}</p>)}
      </div>
      {manages && <button type="button" className="m-link-button" aria-label={t("editOf", { what: t("memberActs") })} onClick={() => setEditing(true)}>{t("edit")}</button>}
      {editing && <MemberActsWindow t={t} channel={channel.id} all={all} may={may.map(([act]) => act)} onClose={() => setEditing(false)} />}
    </div>
  );
}

function MemberActsWindow({ t, channel, all, may, onClose }: { t: Words; channel: string; all: [MemberAct, Word][]; may: MemberAct[]; onClose: () => void }) {
  const [on, setOn] = useState(may);
  const [before] = useState(may);
  const changed = all.filter(([act]) => on.includes(act) !== before.includes(act));
  return (
    <Window t={t} title={t("memberActsTitle")} ready={changed.length > 0} onClose={onClose}
      onSave={() => keep(channel, Object.fromEntries(changed.map(([act]) => [act, { enabled: on.includes(act) }])))}>
      <fieldset className="m-kit-options">
        <legend>{t("memberActsCan")}</legend>
        {all.map(([act, word]) => (
          <label key={act}>
            <input type="checkbox" checked={on.includes(act)} onChange={(event) => setOn(event.target.checked ? [...on, act] : on.filter((one) => one !== act))} />
            <span>{t(word)}</span>
          </label>
        ))}
      </fieldset>
    </Window>
  );
}

/** What its guests do there themselves: add people to a private channel in several workspaces, and nothing elsewhere,
 * whatever its members may. */
export function GuestActsRow({ t, channel, rules, manages, several }: Line) {
  const [editing, setEditing] = useState(false);
  const adds = Boolean(several && channel.is_private), on = rules.prefs.guests_can_add_people?.enabled !== false;
  return (
    <div className="m-card-row">
      <div>
        <strong>{t("guestActs")}</strong>
        {adds && on ? <p className="m-card-state"><I.Check size={16} className="m-state-on" />{t("actAddPeople")}</p> : <p>{t("guestActsNone")}</p>}
      </div>
      {adds && manages && <button type="button" className="m-link-button" aria-label={t("editOf", { what: t("guestActs") })} onClick={() => setEditing(true)}>{t("edit")}</button>}
      {editing && <GuestActsWindow t={t} channel={channel.id} on={on} onClose={() => setEditing(false)} />}
    </div>
  );
}

function GuestActsWindow({ t, channel, on: before, onClose }: { t: Words; channel: string; on: boolean; onClose: () => void }) {
  const [on, setOn] = useState(before);
  return (
    <Window t={t} title={t("guestActsTitle")} ready={on !== before} onClose={onClose} onSave={() => keep(channel, { guests_can_add_people: { enabled: on } })}>
      <fieldset className="m-kit-options">
        <legend>{t("guestActsCan")}</legend>
        <label>
          <input type="checkbox" checked={on} onChange={(event) => setOn(event.target.checked)} />
          <span>{t("actAddPeople")}</span>
        </label>
      </fieldset>
    </Window>
  );
}
