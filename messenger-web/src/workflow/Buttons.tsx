// A message's buttons ("대화식 버튼"): each with its words and color, what
// pressing it does — the workflow goes on, or an address opens —, whether it
// goes after one press, and under "고급 옵션" who alone may press it and when it
// is off from (ButtonOff.tsx); under them, whether a press of one takes them
// all. A branch for each is made on the step's card (StepCard.tsx).
import { useId, useState } from "react";

import * as I from "../icons";
import { ListPick } from "../ListPick";
import type { Word } from "../words";
import { ButtonOff, thirtyDays } from "./ButtonOff";
import { useKnown } from "./context";
import { PickSome } from "./fields";
import { goesOn, newID, unfinished, type Button } from "./model";
import { Said } from "./required";
import { VarText } from "./Variables";

const MOST = 5;
const COLORS: [string, Word][] = [["", "wfButtonOutline"], ["primary", "wfButtonGreen"], ["danger", "wfButtonRed"]];

// Whether a press of one takes all that go on: as the step says it, or, from before it did, where each goes once pressed.
const takesAll = (buttons: Button[], exclusive?: boolean) => {
  const going = buttons.filter(goesOn);
  return going.length > 1 && (exclusive ?? going.every((one) => one.once !== false));
};

/** exclusive: what the step says of a press taking all of them, nothing in one from before it did; said: the save was
 * pressed with something of them left out. */
export function ButtonsField(props: { buttons: Button[]; exclusive?: boolean; said: boolean; onChange: (next: { buttons: Button[]; exclusive?: boolean }) => void }) {
  const { t } = useKnown();
  const { buttons } = props;
  const all = takesAll(buttons, props.exclusive);
  // Said by the step as there are two to say it of.
  const put = (next: Button[], exclusive = all) => props.onChange({ buttons: next, exclusive: next.filter(goesOn).length > 1 ? exclusive : undefined });
  // The first goes on in green; those after it are outlined, their words to be written.
  const add = () => put([...buttons, { id: newID("k"), once: false, ...(buttons.length === 0 ? { label: t("wfContinue"), style: "primary" } : { label: "" }) }]);
  return (
    <fieldset className="m-wf-buttons">
      <legend>{t("wfButtons")}</legend>
      {buttons.length === 0 && <p className="m-dim">{t("wfButtonsHelp")}</p>}
      {buttons.map((button, at) => (
        <OneButton key={button.id} button={button} together={all} lacks={props.said ? unfinished(button, buttons) : undefined}
          onChange={(next) => put(buttons.map((one, index) => (index === at ? { ...one, ...next } : one)))}
          onRemove={() => put(buttons.filter((_, index) => index !== at))} />
      ))}
      {buttons.filter(goesOn).length > 1 && <Turned word={t("wfButtonsExclusive")} help={t("wfButtonsExclusiveHelp")} on={all} onTurn={(on) => put(buttons, on)} />}
      <button type="button" className="m-plain m-small" disabled={buttons.length >= MOST} onClick={add}>
        <I.Plus size={14} /> {t("wfAddButton")}
      </button>
    </fieldset>
  );
}

function OneButton(props: { button: Button; together: boolean; lacks?: ReturnType<typeof unfinished>; onChange: (next: Partial<Button>) => void; onRemove: () => void }) {
  const { t, people } = useKnown();
  const { button, together, lacks, onChange } = props;
  const [more, setMore] = useState(Boolean(button.only || button.until !== undefined));
  const inside = useId();
  const unnamed = lacks === "label" || lacks === "same";
  return (
    <div>
      <label className="m-wf-field" aria-invalid={unnamed || undefined}>
        <span>{t("wfButtonLabel")}</span>
        <input value={button.label} maxLength={75} onChange={(event) => onChange({ label: event.target.value })} />
      </label>
      <label className="m-wf-field">
        <span>{t("colorWord")}</span>
        <ListPick value={button.style ?? ""} onChange={(event) => onChange({ style: event.target.value || undefined })}>
          {COLORS.map(([value, word]) => <option key={value} value={value}>{t(word)}</option>)}
        </ListPick>
      </label>
      <label className="m-wf-field">
        <span>{t("wfButtonDoes")}</span>
        <ListPick value={goesOn(button) ? "on" : "open"} onChange={(event) => onChange({ url: event.target.value === "open" ? "" : undefined, branch: undefined })}>
          <option value="on">{t("wfButtonGoOn")}</option>
          <option value="open">{t("wfButtonOpensLink")}</option>
        </ListPick>
      </label>
      <button type="button" className="m-icon-button" aria-label={t("delete")} title={t("delete")} onClick={props.onRemove}>
        <I.Trash size={16} />
      </button>
      {unnamed && <Said t={t} word={lacks === "same" ? "wfButtonSameLabel" : undefined} />}
      {!goesOn(button) ? (
        <>
          <VarText label={t("wfAddress")} placeholder="https://" value={button.url!} onChange={(url) => onChange({ url })} />
          {lacks === "url" && <Said t={t} />}
        </>
      ) : (
        <>
          <Turned word={t("wfButtonOnce")} help={t("wfButtonOnceHelp")} on={together || button.once !== false} still={together} onTurn={(once) => onChange({ once })} />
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
            <Turned word={t("wfButtonUntil")} on={button.until !== undefined} onTurn={(on) => onChange(on ? thirtyDays() : { until: undefined, days: undefined, tz: undefined })} />
            {button.until !== undefined && <ButtonOff button={button} lacks={lacks === "until"} onChange={onChange} />}
          </div>
        </>
      )}
    </div>
  );
}

// still: as something else has it, not to be turned here.
const Turned = (props: { word: string; help?: string; on: boolean; still?: boolean; onTurn: (on: boolean) => void }) => (
  <label className="m-wf-once">
    <span>{props.word}{props.help && <small>{props.help}</small>}</span>
    <span className="m-big-switch"><input type="checkbox" role="switch" checked={props.on} disabled={props.still} onChange={(event) => props.onTurn(event.target.checked)} /></span>
  </label>
);
