// Whether to lose what was changed, asked at the foot of the window it was changed in: the rest of the window is dimmed
// and out of reach meanwhile, and a press on it, or Esc, goes back to it. Put last in that window.
import { useEffect, useRef, useState } from "react";

import type { Words } from "../words";
import "./discard.css";

export function DiscardBand(props: { t: Words; title: string; help?: string; onStay: () => void; onDiscard: () => void }) {
  const { t } = props;
  const band = useRef<HTMLDivElement>(null);
  // What the keys were on, theirs again as it stays.
  const [before] = useState(() => document.activeElement);
  useEffect(() => {
    const rest = [...(band.current?.parentElement?.children ?? [])].filter((one) => !one.matches(".m-wf-discard, .m-wf-discard-dim"));
    for (const one of rest) one.setAttribute("inert", "");
    return () => {
      for (const one of rest) one.removeAttribute("inert");
      if (before instanceof HTMLElement && before.isConnected) before.focus({ preventScroll: true });
    };
  }, [before]);
  return (
    <>
      <div className="m-wf-discard-dim" role="presentation" onClick={props.onStay} />
      <div ref={band} className="m-wf-discard" role="alertdialog" aria-label={props.title}>
        <p><strong>{props.title}</strong>{props.help && <> {props.help}</>}</p>
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onStay}>{t("wfKeepEditing")}</button>
          <button type="button" className="m-red" autoFocus onClick={props.onDiscard}>{t("wfCloseAndDiscard")}</button>
        </div>
      </div>
    </>
  );
}
