// Whether the audit log keeps who downloads what: off until an owner turns it on
// here, where it says what is kept from then on, who sees it, and since when.
import { useCallback, useEffect, useState } from "react";

import { ReadFailed } from "../FailedLine";
import { callMethod, sayWhy } from "./adminCalls";
import type { AdminShared } from "./AdminPage";
import type { DownloadsKeptAnswer } from "../adminSecurityWire.generated";

export function DownloadRecords({ t, language, several, onChanged }: Pick<AdminShared, "t" | "language"> & { several: boolean; onChanged: () => void }) {
  // Since when they are kept (unix seconds), 0 while they aren't; null until read.
  const [since, setSince] = useState<number | null>(null);
  const [why, setWhy] = useState("");
  const [busy, setBusy] = useState(false);
  // Whether the reader may set it: the organization's owners do.
  const [may, setMay] = useState(false);
  const took = (answer: DownloadsKeptAnswer) => setSince(answer.enabled ? answer.since ?? 0 : 0);
  const read = useCallback(() => {
    setWhy("");
    void callMethod("admin.logs.downloads.get").then((answer) => (answer.ok ? (took(answer), setMay(answer.can_set === true)) : setWhy(answer.error || "network")));
  }, []);
  useEffect(read, [read]);
  const keep = async (on: boolean) => {
    setBusy(true);
    const answer = await callMethod("admin.logs.downloads.set", { enabled: String(on) });
    setBusy(false);
    if (!answer.ok) return sayWhy(answer.error);
    took(answer);
    onChanged();
  };
  const date = new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" });
  return (
    <section className="m-app-part">
      <h2>{t("logDownloads")}</h2>
      <p className="m-dim">{t(several ? "logDownloadsHelpOrg" : "logDownloadsHelp")}</p>
      {why ? <ReadFailed t={t} why={why} words={t("logDownloadsFailed")} onRetry={read} /> : (
        <>
          <label className="m-switch">
            <span>{t("logDownloadsKeep")}</span>
            <input type="checkbox" role="switch" checked={Boolean(since)} disabled={since === null || busy || !may} onChange={(event) => void keep(event.target.checked)} />
          </label>
          <p className="m-dim" role="status">{since === null ? "" : since ? t("logDownloadsSince", { date: date.format(new Date(since * 1000)) }) : t("logDownloadsOff")}</p>
          {since !== null && !may && <p className="m-dim">{t("why_not_an_org_owner")}</p>}
        </>
      )}
    </section>
  );
}
