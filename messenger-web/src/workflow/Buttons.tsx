// A message's buttons ("대화식 버튼"): each with its words and color, what
// pressing it does — the workflow goes on, into a branch of the button's own if
// it says so, or an address opens —, whether it goes after one press, and under
// "고급 옵션" who alone may press it and from which day it is off.
import { useId, useState } from "react";

import * as I from "../icons";
import { useKnown } from "./context";
import { PickSome } from "./fields";
import { newID, unfinished, type Button } from "./model";
import { Said } from "./required";
import { VarText } from "./Variables";

const MOST = 5;
// The day after today, as a date field writes it: a button is off from the start of its day.
const tomorrow = () => {
  const day = new Date();
  day.setDate(day.getDate() + 1);
  return day.toLocaleDateString("sv");
};
const DOES: Record<string, () => Partial<Button>> = {
  on: () => ({ url: undefined, branch: undefined }),
  branch: () => ({ url: undefined, branch: newID("b") }),
  open: () => ({ url: "", branch: undefined }),
};

/** said: the save was pressed with something of them left out. */
export function ButtonsField(props: { buttons: Button[]; said: boolean; onChange: (buttons: Button[]) => void }) {
  const { t } = useKnown();
  const { buttons } = props;
  return (
    <fieldset className="m-wf-buttons">
      <legend>{t("wfButtons")}</legend>
      {buttons.length === 0 && <p className="m-dim">{t("wfButtonsHelp")}</p>}
      {buttons.map((button, at) => (
        <OneButton key={button.id} button={button} lacks={props.said ? unfinished(button, buttons) : undefined}
          onChange={(next) => props.onChange(buttons.map((one, index) => (index === at ? { ...one, ...next } : one)))}
          onRemove={() => props.onChange(buttons.filter((_, index) => index !== at))} />
      ))}
      <button type="button" className="m-plain m-small" disabled={buttons.length >= MOST} onClick={() => props.onChange([...buttons, { id: newID("k"), label: t("wfContinue"), style: "primary", once: false }])}>
        <I.Plus size={14} /> {t("wfAddButton")}
      </button>
    </fieldset>
  );
}

function OneButton(props: { button: Button; lacks?: ReturnType<typeof unfinished>; onChange: (next: Partial<Button>) => void; onRemove: () => void }) {
  const { t, people } = useKnown();
  const { button, lacks, onChange } = props;
  const [more, setMore] = useState(Boolean(button.only || button.until !== undefined));
  const inside = useId();
  return (
    <div>
      <label className="m-wf-field" aria-invalid={lacks === "label" || undefined}>
        <span>{t("wfButtonLabel")}</span>
        <input value={button.label} maxLength={75} onChange={(event) => onChange({ label: event.target.value })} />
      </label>
      <label className="m-wf-field">
        <span>{t("colorWord")}</span>
        <select value={button.style ?? ""} onChange={(event) => onChange({ style: event.target.value || undefined })}>
          <option value="">{t("wfButtonPlain")}</option>
          <option value="primary">{t("wfButtonGreen")}</option>
          <option value="danger">{t("wfButtonRed")}</option>
        </select>
      </label>
      <label className="m-wf-field">
        <span>{t("wfButtonDoes")}</span>
        <select value={button.url !== undefined ? "open" : button.branch ? "branch" : "on"} onChange={(event) => onChange(DOES[event.target.value]!())}>
          <option value="on">{t("wfButtonGoOn")}</option>
          <option value="branch">{t("wfBranch")}</option>
          <option value="open">{t("wfButtonOpen")}</option>
        </select>
      </label>
      <button type="button" className="m-icon-button" aria-label={t("delete")} title={t("delete")} onClick={props.onRemove}>
        <I.Trash size={16} />
      </button>
      {lacks === "label" && <Said t={t} word="wfButtonSameLabel" />}
      {button.url !== undefined ? <VarText label={t("wfAddress")} placeholder="https://" value={button.url} onChange={(url) => onChange({ url })} /> : (
        <>
          <Turned word={t("wfButtonOnce")} help={t("wfButtonOnceHelp")} on={button.once !== false} onTurn={(once) => onChange({ once })} />
          <button type="button" className="m-link-button m-wf-button-more" aria-expanded={more} aria-controls={inside} onClick={() => setMore(!more)}>
            <I.Caret size={14} /> {t("wfButtonMore")}
          </button>
          <div id={inside} hidden={!more} className="m-wf-button-inside">
            <Turned word={t("wfButtonOnly")} on={button.only !== undefined} onTurn={(on) => onChange({ only: on ? [] : undefined })} />
            {button.only && (
              <div className="m-wf-field" aria-invalid={lacks === "only" || undefined}>
                <PickSome label={t("wfButtonOnly")} placeholder={t("wfPickPeople")} choices={people} of={["user", "users"]} value={button.only} onPick={(only) => onChange({ only })} />
                {lacks === "only" && <Said t={t} />}
              </div>
            )}
            <Turned word={t("wfButtonUntil")} on={button.until !== undefined} onTurn={(on) => onChange({ until: on ? "" : undefined, tz: undefined })} />
            {button.until !== undefined && (
              <div className="m-wf-field" aria-invalid={lacks === "until" || undefined}>
                <input type="date" aria-label={t("wfButtonUntil")} value={button.until} min={tomorrow()}
                  onChange={(event) => onChange({ until: event.target.value, tz: Intl.DateTimeFormat().resolvedOptions().timeZone })} />
                {lacks === "until" && <Said t={t} />}
              </div>
            )}
          </div>
        </>
      )}
    </div>
  );
}

const Turned = (props: { word: string; help?: string; on: boolean; onTurn: (on: boolean) => void }) => (
  <label className="m-wf-once">
    <span>{props.word}{props.help && <small>{props.help}</small>}</span>
    <span className="m-big-switch"><input type="checkbox" role="switch" checked={props.on} onChange={(event) => props.onTurn(event.target.checked)} /></span>
  </label>
);
