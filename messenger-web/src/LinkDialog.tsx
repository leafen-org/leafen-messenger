// The dialog adding a link: its words and where it goes.
import { useState } from "react";

import * as I from "./icons";
import { linkTarget } from "./mrkdwn";
import type { Words } from "./words";

/** Where an address someone wrote leads: one without its kind is a web address; null for one of a kind a message can't lead to. */
export const writtenAddress = (written: string) => linkTarget(/^[a-z][a-z0-9+.-]*:/i.test(written.trim()) ? written.trim() : `https://${written.trim()}`);

/** words: those chosen that it is for, "" for none; the address is asked for first where there are any. */
export function LinkDialog(props: { t: Words; words: string; onClose: () => void; onSave: (text: string, url: string) => void }) {
  const { t } = props;
  const [text, setText] = useState(props.words);
  const [url, setUrl] = useState("");
  const [refused, setRefused] = useState(false);
  return (
    <div className="m-modal-back" role="presentation" onClick={props.onClose}>
      <form
        className="m-modal m-edit-dialog"
        role="dialog"
        aria-label={t("addLink")}
        onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => {
          event.preventDefault();
          if (!url.trim()) return;
          const target = writtenAddress(url);
          if (!target) {
            setRefused(true);
            return;
          }
          props.onSave(text.trim(), target);
        }}
      >
        <div className="m-dialog-head">
          <h2>{t("addLink")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}>
            <I.Close size={18} />
          </button>
        </div>
        <label className="m-field-label" htmlFor="m-link-text">{t("linkText")}</label>
        <div className="m-name-field">
          <input id="m-link-text" autoFocus={!props.words} value={text} onChange={(event) => setText(event.target.value)} />
        </div>
        <label className="m-field-label" htmlFor="m-link-url">{t("linkUrl")}</label>
        <div className="m-name-field">
          <input id="m-link-url" autoFocus={Boolean(props.words)} value={url} aria-invalid={refused} onChange={(event) => { setUrl(event.target.value); setRefused(false); }} />
        </div>
        {refused && <p className="m-field-error" role="alert">{t("linkKindRefused")}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={!url.trim()}>{t("save")}</button>
        </div>
      </form>
    </div>
  );
}
