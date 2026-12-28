// Asking the administrators for an app where only they install one: why it
// is wanted, and that it was asked for.
import { useState } from "react";

import { callMethod } from "../api";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import type { Words } from "../words";

export function AskForApp({ t, id, requested, may = true, needsReason, onAsked }: {
  t: Words;
  id: string;
  requested?: boolean;
  /** Whether they may be asked at all, and only with why. */
  may?: boolean;
  needsReason?: boolean;
  onAsked?: () => void;
}) {
  const [message, setMessage] = useState("");
  const [asked, setAsked] = useState(false);
  const [why, setWhy] = useState("");
  const ask = async () => {
    const answer = await callMethod("apps.requests.add", { app_id: id, message });
    setWhy(answer.ok ? "" : answer.error);
    if (answer.ok) (setAsked(true), onAsked?.());
  };
  if (requested || asked) return <p className="m-app-once" role="status"><I.Check size={14} /> {t("appAskedFor")}</p>;
  if (!may) return <p className="m-dim">{t("appAskHelp")}</p>;
  const words = t(needsReason ? "appAskWhyNeeded" : "appAskWhy");
  return (
    <form className="m-app-ask" onSubmit={(event) => (event.preventDefault(), void ask())}>
      <p>{t("appAskHelp")}</p>
      <textarea value={message} maxLength={1000} rows={2} required={needsReason} aria-label={words} placeholder={words} onChange={(event) => setMessage(event.target.value)} />
      {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
      <button type="submit" className="m-green" disabled={needsReason && !message.trim()}>{t("appAskFor")}</button>
    </form>
  );
}
