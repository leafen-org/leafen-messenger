// 관리 › 프로필, the profile configuration ("프로필 구성"): the profile's
// sections, each a card with its fields — the ones everyone has (photo, name,
// title, pronouns, the name's recording and how it is said, the email address,
// the start date), the organization's standard ones (filled by the API or by
// the company's directory over SCIM) and those its administrators added —, each
// with its kind, who fills it, its edit window and a switch; a section's own
// switch; "+ 데이터 요소 추가" (in the people section "+ 사용자 추가"). What is
// changed waits for "변경사항 게시", which publishes it to everyone at once —
// what was changed here alone: what another administrator published meanwhile
// stays as they made it. A field is deleted with what everyone wrote in it,
// asked first.
import { useEffect, useState } from "react";

import { act } from "./adminCalls";
import { callMethod } from "./adminCalls";
import { Confirm } from "../Confirm";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { useLive } from "../liveBus";
import type { Word, Words } from "../words";
import type { WorkspaceSettings } from "../adminRulesWire.generated";
import { AdminHead, type AdminShared } from "./AdminPage";
import { partName, type ProfileNames } from "../profileNames";
import { AddField, EditField, EditPart, fieldName, kindWord, SECTIONS, sectionID, type Field, type Section } from "./ProfileFieldWindows";

export type { Field } from "../profileLayout";

// The fields everyone's profile has, by section: their word, kind and the
// setting that turns them off ("" for those always on).
const BUILT_IN: Record<string, [Word, Word, string][]> = {
  header: [["profilePhoto", "kindImage", ""], ["profileNameField", "kindText", ""], ["jobTitle", "kindText", ""], ["profilePronouns", "kindText", "pronouns"],
    ["profileNameRecording", "kindAudioClip", "name_recording"], ["namePronunciation", "kindText", "name_pronunciation"]],
  contact: [["emailAddress", "kindText", "email"], ["phoneNumber", "kindText", "phones"]],
  about: [["startDate", "fieldDate", "start_date"], ["celebrations", "profileCelebrations", "celebrations"]],
};

// Those of them a setting of their own turns on, not the list of parts turned off.
const OWN_SETTINGS = { pronouns: "allow_display_pronouns", phones: "display_phone_numbers" } as const;
type OwnSetting = keyof typeof OWN_SETTINGS;
const ownSetting = (setting: string): setting is OwnSetting => setting in OWN_SETTINGS;

// Those of them that may be called something else here, by the names they are kept under, and
// those nobody fills in themselves in this window.
const NAMED: Partial<Record<Word, string>> = { jobTitle: "title", namePronunciation: "name_pronunciation" };
const UNFILLED: Word[] = ["profilePhoto", "celebrations"];
// The sections that are given a name; another keeps the one it was given before, to be changed or taken back.
const NAMED_SECTIONS: Section[] = ["org", "about", "other"];

// The picture before each kind.
const KIND_ICONS: Partial<Record<Word, typeof I.Picture>> = {
  kindImage: I.Picture, kindText: I.Formatting, fieldLong: I.Formatting, kindAudioClip: I.Mic, fieldDate: I.Calendar, profileCelebrations: I.Gift, kindLink: I.LinkIcon, kindPerson: I.Person,
};

function Kind({ t, kind }: { t: Words; kind: Word }) {
  const Icon = KIND_ICONS[kind];
  return <small className="m-pconf-kind">{Icon && <Icon size={14} />} {t(kind)}</small>;
}

type Layout = { fields: Field[]; hidden: string[]; on: Record<OwnSetting, boolean>; names: ProfileNames };

type ProfileSet = Partial<Pick<WorkspaceSettings, "profile_hidden" | "allow_display_pronouns" | "display_phone_numbers" | "profile_names">>;

function Switch({ t, on, disabled, label, onChange }: { t: Words; on: boolean; disabled?: boolean; label: string; onChange?: () => void }) {
  return (
    <label className="m-big-switch" title={disabled ? t("profileAlwaysOn") : undefined}>
      <input type="checkbox" role="switch" aria-label={label} checked={on} disabled={disabled} onChange={onChange} />
    </label>
  );
}

/** What was switched here of what profiles show, put on what they show now. */
async function publishShown(kept: Layout, now: Layout): Promise<boolean> {
  const switched = [...new Set([...kept.hidden, ...now.hidden])].filter((one) => kept.hidden.includes(one) !== now.hidden.includes(one));
  const settings: ProfileSet = {};
  for (const one of ["pronouns", "phones"] as const) if (now.on[one] !== kept.on[one]) settings[OWN_SETTINGS[one]] = now.on[one];
  // The names given here alone, put over those there are.
  const named = Object.entries(now.names).filter(([part, one]) => JSON.stringify(kept.names[part]) !== JSON.stringify(one));
  if (named.length > 0) settings.profile_names = Object.fromEntries(named);
  if (switched.length > 0) {
    const answer = await callMethod("admin.settings.get");
    const hidden = answer.ok ? (answer.settings.profile_hidden ?? []) : kept.hidden;
    settings.profile_hidden = [...hidden.filter((one) => !switched.includes(one)), ...switched.filter((one) => now.hidden.includes(one))];
  }
  return Object.keys(settings).length === 0 || Boolean(await act("admin.settings.set", { settings: JSON.stringify(settings) }));
}

export default function ProfileFields({ t, say }: AdminShared) {
  const [kept, setKept] = useState<Layout | null>(null);
  const [now, setNow] = useState<Layout | null>(null);
  const [why, setWhy] = useState("");
  const [adding, setAdding] = useState<Section | null>(null);
  const [editing, setEditing] = useState<number | null>(null);
  const [deleting, setDeleting] = useState<number | null>(null);
  // A section or a field everyone has, being named.
  const [naming, setNaming] = useState("");
  const [busy, setBusy] = useState(false);
  const read = async () => {
    const [profile, settings] = await Promise.all([callMethod("team.profile.get"), callMethod("admin.settings.get")]);
    if (!profile.ok || !settings.ok) return setWhy(!profile.ok ? profile.error : settings.ok ? "" : settings.error);
    const set = settings.settings;
    const layout = { fields: profile.profile.fields, hidden: set.profile_hidden ?? [], names: set.profile_names ?? {},
      on: { pronouns: set.allow_display_pronouns, phones: set.display_phone_numbers } };
    setWhy("");
    setKept(layout);
    setNow(layout);
  };
  useEffect(() => void read(), []);
  const changed = JSON.stringify(kept) !== JSON.stringify(now);
  useLive((event) => {
    // Another administrator's publishing: shown at once where nothing is
    // changed here, and else once this is published, theirs kept.
    if (event.type === "team_profile_change" && !changed && !busy) void read();
  });
  const toggle = (name: string) => now && setNow({ ...now, hidden: now.hidden.includes(name) ? now.hidden.filter((one) => one !== name) : [...now.hidden, name] });
  const putField = (at: number, field: Field | null) =>
    now && setNow({ ...now, fields: field ? now.fields.map((one, index) => (index === at ? field : one)) : now.fields.filter((_, index) => index !== at) });
  const publish = async () => {
    if (!now || !kept) return;
    setBusy(true);
    const fields = await callMethod("team.profile.set", { fields: JSON.stringify(now.fields), seen: JSON.stringify(kept.fields) });
    const settings = fields.ok && (await publishShown(kept, now));
    if (!fields.ok) return (setBusy(false), setWhy(fields.error === "invalid_fields" ? "invalid_arguments" : fields.error));
    if (settings) say(t(fields.changed_by_others === true ? "profilePublishedWithOthers" : "profilePublished"));
    await read();
    setBusy(false);
  };
  return (
    <div className="m-pconf">
      <AdminHead title={t("profileConfigure")}>
        <button type="button" className="m-green" disabled={!changed || busy} onClick={() => void publish()}>{t("profilePublish")}</button>
      </AdminHead>
      {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
      {now && SECTIONS.map(([section]) => {
        const called = partName(t, now.names, section);
        const fixed = section === "header" || section === "contact";
        const on = fixed || !now.hidden.includes(section);
        const fields = now.fields.map((field, at) => [field, at] as const).filter(([field]) => (field.section_id || "XsABOUTME") === sectionID(section));
        return (
          <section key={section} className="m-pconf-card">
            <div className="m-pconf-card-head">
              <h2>{called}</h2>
              {(NAMED_SECTIONS.includes(section) || now.names[section]?.label) && <button type="button" className="m-link-button" aria-label={t("profileEditNamed", { name: called })} onClick={() => setNaming(section)}>{t("edit")}</button>}
              <Switch t={t} on={on} disabled={fixed} label={called} onChange={() => toggle(section)} />
            </div>
            {(BUILT_IN[section] ?? []).map(([name, kind, setting]) => {
              const shown = ownSetting(setting) ? now.on[setting] : !setting || !now.hidden.includes(setting);
              const part = NAMED[name];
              const word = part ? partName(t, now.names, part) : t(name);
              return (
                <div key={name} className="m-pconf-card-row">
                  <span><strong>{word}</strong><Kind t={t} kind={kind} /></span>
                  <span>{!UNFILLED.includes(name) && t("sourceUser")}</span>
                  {part ? <button type="button" className="m-link-button" aria-label={t("profileEditNamed", { name: word })} onClick={() => setNaming(part)}>{t("edit")}</button> : <span />}
                  <Switch t={t} on={shown} disabled={!setting} label={word}
                    onChange={() => (ownSetting(setting) ? setNow({ ...now, on: { ...now.on, [setting]: !shown } }) : toggle(setting))} />
                </div>
              );
            })}
            {fields.map(([field, at]) => (
              <div key={field.id || `new-${at}`} className={`m-pconf-card-row${field.standard ? "" : " m-pconf-card-own"}`}>
                <span><strong>{fieldName(t, field)}</strong><Kind t={t} kind={kindWord(field)} /></span>
                <span>
                  {t(field.source === "scim" ? "sourceScim" : field.source === "api" ? "sourceApi" : field.type === "options_list" ? "sourceOptions" : "sourceUser")}
                  {field.source === "scim" && <small>{t("scimAttribute", { attribute: field.scim_attribute ?? "" })}</small>}
                  {field.source === "api" && field.id && <small>{t("fieldID", { id: field.id })}</small>}
                </span>
                <button type="button" className="m-link-button" onClick={() => setEditing(at)}>{t("edit")}</button>
                {!field.standard && <button type="button" className="m-link-button m-danger-link" onClick={() => setDeleting(at)}>{t("delete")}</button>}
                <Switch t={t} on={!field.is_hidden} label={fieldName(t, field)} onChange={() => putField(at, { ...field, is_hidden: !field.is_hidden })} />
              </div>
            ))}
            {section !== "header" && section !== "contact" && now.fields.filter((field) => !field.standard).length < 50 && (
              <button type="button" className="m-link-button m-pconf-card-add" onClick={() => setAdding(section)}>
                <I.Plus size={14} /> {t(section === "people" ? "profileAddPerson" : "profileAddElement")}
              </button>
            )}
          </section>
        );
      })}
      {adding && now && (
        <AddField t={t} section={adding} where={partName(t, now.names, adding)} onClose={() => setAdding(null)}
          onAdd={(field) => (setNow({ ...now, fields: [...now.fields, { ...field, section_id: sectionID(adding) }] }), setAdding(null))} />
      )}
      {editing !== null && now?.fields[editing] && (
        <EditField t={t} field={now.fields[editing]} onClose={() => setEditing(null)}
          onSave={(field) => (putField(editing, field), setEditing(null))} />
      )}
      {naming && now && (
        <EditPart t={t} part={naming} field={Object.values(NAMED).includes(naming)} names={now.names} onClose={() => setNaming("")}
          onSave={(named) => (setNow({ ...now, names: { ...now.names, [naming]: named } }), setNaming(""))} />
      )}
      {deleting !== null && now?.fields[deleting] && (
        <Confirm t={t} danger title={t("profileDeleteAsk")} help={t("profileDeleteHelp")} yes={t("profileDelete")} onClose={() => setDeleting(null)}
          onYes={() => (putField(deleting, null), setDeleting(null))} />
      )}
    </div>
  );
}
