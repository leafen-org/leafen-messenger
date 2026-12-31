// What a group direct message's (and a channel's) Settings hold beside copying
// names: copying the members' email addresses, and making a group direct
// message a private channel — named, said not to be undone, and what new
// members will read.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useContext, useState } from "react";

import { sayWhy } from "./act";
import { callMethod } from "./api";
import type { Copied } from "./copy";
import { whyWords } from "./FailedLine";
import type { Person } from "./Frame";
import * as I from "./icons";
import { Over } from "./Confirm";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";
import { namesStrong } from "./namesStrong";
import { EVERY, usePlaceSeen, useRules } from "./workspaceRules";

// The most people asked of in one call (users.infos).
const MOST_ASKED = 100;

/** "멤버 이메일 주소 복사": the addresses shown in the workspace before the reader, one after another. */
export function CopyEmails(o: { t: Words; ids: string[]; copied: Copied }) {
  const { t } = o, place = usePlaceSeen();
  const users = useContext(PeopleContext).users;
  // As every workspace of the reader's shows them: the server tells no other (personIn.ts). Where this one shows
  // more than that, those left out are asked of here as they are copied.
  const known = (id: string) => users[id]?.profile?.email ?? "";
  const shows = useRules().emails, more = shows !== "none" && shows !== useRules(EVERY).emails;
  const [asking, setAsking] = useState(false);
  if (!more && !o.ids.some(known)) return null;
  const copy = async () => {
    const theirs = new Map(o.ids.map((id) => [id, known(id)]));
    const left = more ? o.ids.filter((id) => !known(id) && !users[id]?.is_bot && !users[id]?.is_external) : [];
    setAsking(true);
    for (let from = 0; from < left.length; from += MOST_ASKED) {
      const answer = await callMethod("users.infos", { users: left.slice(from, from + MOST_ASKED).join(","), team_id: place });
      if (!answer.ok) return setAsking(false), sayWhy(answer.error);
      for (const user of answer.users) theirs.set(user.id, user.profile?.email ?? "");
    }
    setAsking(false);
    await o.copied.copy("emails", [...theirs.values()].filter(Boolean).join(", "));
  };
  return (
    <button type="button" className="m-settings-row" disabled={asking} onClick={() => void copy()}>
      {t("copyMemberEmails")}
      {o.copied.said === "emails" && <span className="m-copied-note">{t("copied")}</span>}
    </button>
  );
}

export function GroupToChannel(o: { t: Words; id: string; people: Person[]; onClose: () => void; onDone: () => void }) {
  const { t } = o;
  const [name, setName] = useState("");
  const [refusal, setRefusal] = useState("");
  return (
    <Over onClose={o.onClose}>
      <form
        className="m-modal m-edit-dialog m-group-channel"
        role="dialog"
        aria-label={t("makePrivateTitle")}
        onClick={(event) => event.stopPropagation()}
        onSubmit={async (event) => {
          event.preventDefault();
          const answer = await callMethod("conversations.mpimToPrivate", { channel: o.id, name });
          if (answer.ok) o.onDone();
          else setRefusal(whyWords(t, answer.error));
        }}
      >
        <div className="m-dialog-head">
          <h2>{t("makePrivateTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={o.onClose}><I.Close size={18} /></button>
        </div>
        <p>{sentencePlaces({ people: namesStrong(o.people.map((one) => one.name)) }, (at) => t("groupToPrivateWho", at))}</p>
        <ul className="m-dialog-points">
          <li><strong>{t("groupToPrivateFinal")}</strong></li>
          <li>{t("groupToPrivateNew")}</li>
        </ul>
        <label className="m-field-label" htmlFor="m-group-channel-name">{t("channelNameCard")}</label>
        <div className="m-name-field">
          <I.Lock size={14} />
          <input id="m-group-channel-name" autoFocus value={name} maxLength={80} placeholder={t("groupToPrivateExample")}
            onChange={(event) => setName(event.target.value.toLowerCase().replace(/[\s.]/g, "-"))} />
          <span className="m-dim">{80 - name.length}</span>
        </div>
        <p className="m-dim m-small-note">{t("channelNameRules")}</p>
        {refusal && <p className="m-start-error">{refusal}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={o.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={!name}>{t("groupToPrivateGo")}</button>
        </div>
      </form>
    </Over>
  );
}
