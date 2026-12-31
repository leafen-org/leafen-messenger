// Whether files are downloaded to the devices the messenger is opened on: on
// computers, where one kept from it isn't seen either but at the addresses
// listed, and on phones, where it is seen. The owners set it; every
// administrator reads it. The server holds it (messenger/files_staying.go).
import { useEffect, useState, type ReactNode } from "react";

import type { WorkspaceSettings as Settings } from "../adminRulesWire.generated";
import { whyWords } from "../FailedLine";
import type { Words } from "../words";
import { callMethod } from "./adminCalls";

// The server's own refusals of the addresses written.
const WRONG = { invalid_ip_range: "secDownloadsFromWrong", too_many_ip_ranges: "secDownloadsFromMany" } as const;

export function SecurityDevices({ t, owner }: { t: Words; owner: boolean }) {
  const [settings, setSettings] = useState<Settings | null>(null);
  const [why, setWhy] = useState("");
  useEffect(() => {
    void callMethod("admin.settings.get").then((answer) => (answer.ok ? setSettings(answer.settings) : setWhy(whyWords(t, answer.error))));
  }, []);
  const save = async (change: Partial<Settings>): Promise<boolean> => {
    setWhy("");
    const answer = await callMethod("admin.settings.set", { settings: JSON.stringify(change) });
    if (answer.ok) setSettings(answer.settings);
    else setWhy(answer.error in WRONG ? t(WRONG[answer.error as keyof typeof WRONG]) : whyWords(t, answer.error));
    return answer.ok;
  };
  const from = settings?.file_downloads_ips ?? [];
  return (
    <>
      <h2 className="m-security-head">{t("secDevices")}</h2>
      <p className="m-dim">{t("secDevicesHelp")}</p>
      {why && <p className="m-kit-wrong" role="alert">{why}</p>}
      {settings && (
        <div className="m-admin-rules">
          <DownloadsRow t={t} title={t("secDownloads")} off={settings.file_downloads_off} owner={owner} tick={t("secDownloadsTick")} from={from}
            help={!settings.file_downloads_off ? t("secDownloadsOnHelp") : from.length > 0 ? t("secDownloadsFromHelp", { count: from.length }) : t("secDownloadsOffHelp")}
            save={(off, listed) => save({ file_downloads_off: off, file_downloads_ips: off ? listed : from })} />
          <DownloadsRow t={t} title={t("secDownloadsPhones")} off={settings.file_downloads_off_mobile} owner={owner} tick={t("secDownloadsPhonesTick")}
            help={t(settings.file_downloads_off_mobile ? "secDownloadsPhonesOffHelp" : "secDownloadsPhonesOnHelp")}
            save={(off) => save({ file_downloads_off_mobile: off })} />
        </div>
      )}
    </>
  );
}

/** One kind of device: what it is set to and, as an owner changes it, a box to tick and, where it has them (from), the
 * addresses it doesn't hold for, one a line. */
function DownloadsRow(o: {
  t: Words; title: string; help: ReactNode; tick: string; off: boolean; owner: boolean; from?: string[];
  save: (off: boolean, from: string[]) => Promise<boolean>;
}) {
  const { t } = o;
  const [draft, setDraft] = useState<{ off: boolean; from: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const keep = async () => {
    if (!draft) return;
    setBusy(true);
    const kept = await o.save(draft.off, draft.from.split(/[\s,]+/).filter(Boolean));
    setBusy(false);
    if (kept) setDraft(null);
  };
  return (
    <div className="m-admin-rule m-security-row">
      <div><strong>{o.title}</strong></div>
      <div className="m-security-value">
        {draft ? (
          <fieldset className="m-security-choice" aria-label={o.title}>
            <label><input type="checkbox" checked={draft.off} onChange={(event) => setDraft({ ...draft, off: event.target.checked })} /> {o.tick}</label>
            {o.from && draft.off && (
              <label className="m-security-from">
                <strong>{t("secDownloadsFrom")}</strong>
                <textarea rows={3} spellCheck={false} dir="ltr" value={draft.from} onChange={(event) => setDraft({ ...draft, from: event.target.value })} />
                <span className="m-dim">{t("secDownloadsFromNote")}</span>
              </label>
            )}
            <span>
              <button type="button" className="m-outline" onClick={() => setDraft(null)}>{t("cancel")}</button>
              <button type="button" className="m-green" disabled={busy} onClick={() => void keep()}>{t("save")}</button>
            </span>
          </fieldset>
        ) : (
          <>
            <span>{t(o.off ? "secDownloadsOff" : "secDownloadsOn")}</span>
            <p className="m-dim">{o.help}</p>
          </>
        )}
      </div>
      {o.owner && !draft && (
        <button type="button" className="m-outline m-security-edit" aria-label={`${t("edit")}: ${o.title}`} onClick={() => setDraft({ off: o.off, from: (o.from ?? []).join("\n") })}>{t("edit")}</button>
      )}
    </div>
  );
}
