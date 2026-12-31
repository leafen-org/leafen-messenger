// A member's profile as an administrator edits it from the member table
// ("프로필 편집"): their full name and display name, and the address they sign
// in with, which stays the account's.
import { useRef, useState } from "react";
import { changedSince } from "@leafen/shared-web/writtenTogether";

import { useAccountMay } from "../accountMay";
import { callMethod } from "./adminCalls";
import { Over } from "../Confirm";
import { whyWords } from "../FailedLine";
import type { AdminShared } from "./AdminPage";
import type { AdminUser as Member } from "../adminMembersWire.generated";
import { EVERY } from "../workspaceRules";

export function MemberProfile(props: AdminShared & { member: Member; onClose: () => void; onSaved: () => void }) {
  const { t, member } = props;
  const [full, setFull] = useState(member.full_name ?? "");
  const [shown, setShown] = useState(member.username ?? "");
  const [why, setWhy] = useState("");
  const [going, setGoing] = useState(false);
  // One's own names go by the account types here too; another's are the administrator's to change.
  const may = useAccountMay(EVERY), own = member.id === props.me;
  const fullKept = own && !may("update_full_name"), shownKept = own && !may("update_display_name");
  const opened = useRef({ real_name: full, display_name: shown }).current;
  const changed = full.trim() !== opened.real_name || shown.trim() !== opened.display_name;
  const save = async () => {
    setGoing(true);
    setWhy("");
    const written = { ...opened, ...(!fullKept && { real_name: full.trim() }), ...(!shownKept && { display_name: shown.trim() }) };
    const answer = await callMethod("users.profile.set", { user: member.id, profile: JSON.stringify(changedSince(opened, written)) });
    setGoing(false);
    if (!answer.ok) return setWhy(whyWords(t, answer.error));
    props.say(t("adminSaved"));
    props.onSaved();
  };
  return (
    <Over onClose={props.onClose}>
      <form className="m-modal m-admin-profile" role="dialog" aria-label={t("adminEditProfile")} onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => (event.preventDefault(), changed && full.trim() && void save())}>
        <div className="m-dialog-head">
          <h2>{t("adminEditProfile")}</h2>
        </div>
        <label className="m-app-field"><span>{t("fullName")}</span><input value={full} maxLength={80} required autoFocus readOnly={fullKept} onChange={(event) => setFull(event.target.value)} /></label>
        <label className="m-app-field">
          <span>{t("displayName")} <small>{t("optionalWord")}</small></span>
          <input value={shown} maxLength={80} readOnly={shownKept} onChange={(event) => setShown(event.target.value)} />
        </label>
        <label className="m-app-field">
          <span>{t("emailWord")}</span>
          <input value={member.email ?? ""} readOnly aria-describedby="m-admin-profile-email" />
          <small id="m-admin-profile-email" className="m-dim">{t("adminEmailElsewhere")}</small>
        </label>
        {why && <p className="m-kit-wrong" role="alert">{why}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={!changed || !full.trim() || going}>{t("save")}</button>
        </div>
      </form>
    </Over>
  );
}
