// The customize page's statuses: up to five a member is offered first, each its
// emoji, its words and how long it lasts. Saved once something is changed;
// those the workspace made its own can be put back as they began.
import { useEffect, useState, type ReactNode } from "react";

import { callMethod, sayWhy } from "./adminCalls";
import { Confirm } from "../Confirm";
import * as I from "../icons";
import { statusWords } from "../Presence";
import { SelectField } from "../SelectField";
import type { TeamPrefs } from "../teamWire.generated";
import type { Word, Words } from "../words";

type Preset = TeamPrefs["custom_status_presets"][number];
const LASTS: [string, Word][] = [
  ["no_expiration", "lastsNever"], ["thirty_minutes", "minutes30"], ["one_hour", "forOneHour"], ["four_hours", "hours4"], ["all_day", "today"], ["this_week", "thisWeek"],
];

export function SuggestedStatuses({ t, face, save }: {
  t: Words;
  face: (key: string, name: string, label: string, onPick: (name: string) => void) => ReactNode;
  save: (args: Record<string, unknown>) => Promise<boolean>;
}) {
  const [kept, setKept] = useState<Preset[] | null>(null);
  const [presets, setPresets] = useState<Preset[]>([]);
  // Whether those kept are the workspace's own, not those it began with.
  const [own, setOwn] = useState(false);
  const [restoring, setRestoring] = useState(false);
  const read = async () => {
    const answer = await callMethod("team.prefs.get");
    if (!answer.ok) return sayWhy(answer.error);
    setKept(answer.prefs.custom_status_presets);
    setPresets(answer.prefs.custom_status_presets);
    setOwn(answer.prefs.custom_status_presets_own);
  };
  useEffect(() => void read(), []);
  const change = (at: number, next: Partial<Record<0 | 1 | 2 | 3, string>>) =>
    setPresets(presets.map((one, i) => (i === at ? (Object.assign([...one], next) as Preset) : one)));
  const put = async (value: Preset[] | "default") => {
    if (await save({ custom_status_presets: value })) await read();
  };
  const changed = JSON.stringify(kept) !== JSON.stringify(presets);
  return (
    <section className="m-app-part">
      <h2>{t("suggestedStatuses")}</h2>
      <p className="m-dim">{t("suggestedStatusesHelp")}</p>
      {kept && (
        <form onSubmit={(event) => (event.preventDefault(), void put(presets))}>
          {presets.map((one, at) => (
            <div key={at} className="m-admin-preset">
              {face(`status-${at}`, one[0], t("statusEmoji"), (picked) => change(at, { 0: `:${picked}:` }))}
              <input value={statusWords(t, one[1], one[2])} maxLength={100} required aria-label={t("whatStatus")} onChange={(event) => change(at, { 1: event.target.value, 2: "" })} />
              <div className="m-admin-preset-lasts">
                <span aria-hidden="true">{t("clearAfter")}</span>
                <SelectField small label={t("clearAfter")} value={one[3]} onChange={(last) => change(at, { 3: last })} options={LASTS.map(([id, word]) => ({ value: id, label: t(word) }))} />
              </div>
              <button type="button" className="m-icon-button" aria-label={t("delete")} title={t("delete")} onClick={() => setPresets(presets.filter((_, i) => i !== at))}><I.Close size={16} /></button>
            </div>
          ))}
          <div className="m-app-buttons">
            {presets.length < 5 && <button type="button" className="m-plain" onClick={() => setPresets([...presets, [":speech_balloon:", "", "", "no_expiration"]])}>{t("addStatus")}</button>}
            <button type="submit" className="m-green" disabled={!changed}>{t("save")}</button>
            {own && <button type="button" className="m-link-button" onClick={() => setRestoring(true)}>{t("statusesRestore")}</button>}
          </div>
        </form>
      )}
      {restoring && (
        <Confirm t={t} title={t("statusesRestoreAsk")} help={t("statusesRestoreHelp")} yes={t("statusesRestoreYes")} onClose={() => setRestoring(false)}
          onYes={() => (setRestoring(false), void put("default"))} />
      )}
    </section>
  );
}
