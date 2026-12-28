// 환경설정 › 읽음으로 표시: where a conversation opens and what is read then,
// asking before Shift Esc marks everything read, and the keys.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import { paneKey } from "./keyboardLayout";
import { Keys } from "./Keys";
import { setMyPref, useMyPref } from "./myPrefs";
import { COMMAND, MAC } from "./shortcutRows";
import type { Words } from "./words";

export function ReadPreferences({ t }: { t: Words }) {
  const start = useMyPref("read_start");
  const asks = useMyPref("confirm_all_read") !== "false";
  return (
    <section>
      <p>{t("readPrefHint")}</p>
      <p className="m-field-label">{t("readPrefOpen")}</p>
      {([["", "readPrefLastRead"], ["newest", "readPrefNewest"], ["newest_keep", "readPrefNewestKeep"]] as const).map(([value, word]) => (
        <label key={value} className="m-preferences-choice">
          <input type="radio" name="read-start" checked={start === value} onChange={() => void setMyPref("read_start", value)} />
          <span>{t(word)}</span>
        </label>
      ))}
      <p className="m-field-label">{t("readPrefAll")}</p>
      <label className="m-preferences-choice">
        <input type="checkbox" checked={asks} onChange={() => void setMyPref("confirm_all_read", asks ? "false" : "")} />
        <span>{t("readPrefConfirm")}</span>
      </label>
      <h3>{t("readPrefKeys")}</h3>
      <ul className="m-pref-list">
        <li>{t("readPrefKeyChannel")} <Keys keys={["Esc"]} /></li>
        <li>{t("readPrefKeyAll")} <Keys keys={["Shift", "Esc"]} /></li>
        <li>{t("readPrefKeyUnread")} {sentencePlaces({ key: <Keys keys={[MAC ? "Option" : "Alt"]} /> }, (at) => t("readPrefKeyClick", at))}</li>
      </ul>
      <p>{sentencePlaces({ keys: <Keys plus keys={[COMMAND, paneKey()]} /> }, (at) => t("readPrefKeysMore", at))}</p>
    </section>
  );
}
