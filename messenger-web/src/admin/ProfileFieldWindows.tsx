// Profile configuration's windows: "데이터 요소 추가" — the kind (short text,
// link text, date) and then its label, placeholder and who fills it (the
// person, the API, or one of a few choices) —, the people section's person
// added the same way, and a field's edit window (its source shown, not
// changed). Also the names and kinds a field goes by.
import { useState } from "react";

import { Over } from "../Confirm";
import type { Word, Words } from "../words";
import { fieldName, type Field, type Section } from "../profileLayout";
import { partName, partSearched, type ProfileNames } from "../profileNames";
import type { ProfileNamed } from "../teamWire.generated";

export { fieldName, kindWord, sectionID, SECTIONS } from "../profileLayout";

export type { Field, Section };

const KINDS: [string, Word, Word][] = [["text", "kindText", "kindTextAbout"], ["link", "kindLinkText", "kindLinkAbout"], ["date", "fieldDate", "kindDateAbout"]];

// The window's name for each kind.
const ADD: Record<string, Word> = { link: "profileAddLink", date: "profileAddDate", user: "profileAddPerson" };
const EDIT: Record<string, Word> = { link: "profileEditLink", date: "profileEditDate", user: "profileEditPerson", long_text: "profileEditLong" };

/** 데이터 요소 추가: its kind first, then what it is. */
export function AddField({ t, section, where, onClose, onAdd }: { t: Words; section: Section; where: string; onClose: () => void; onAdd: (field: Field) => void }) {
  const [kind, setKind] = useState(section === "people" ? "user" : "text");
  const [step, setStep] = useState(section === "people" ? 2 : 1);
  if (step === 1) {
    return (
      <Over onClose={onClose}>
        <div className="m-modal m-edit-dialog" role="dialog" aria-label={t("profileAddElementTitle")} onClick={(event) => event.stopPropagation()}>
          <div className="m-dialog-head"><h2>{t("profileAddElementTitle")}</h2></div>
          <p>{t("profileAddWhere", { section: where })}</p>
          <h4 className="m-profile-window-label">{t("profileCustomElement")}</h4>
          {KINDS.map(([value, word, about]) => (
            <label key={value} className="m-preferences-choice">
              <input type="radio" name="profile-kind" checked={kind === value} onChange={() => setKind(value)} />
              <span><strong>{t(word)}</strong><br />{t(about)}</span>
            </label>
          ))}
          <div className="m-modal-buttons">
            <button type="button" className="m-plain" onClick={onClose}>{t("cancel")}</button>
            <button type="button" className="m-green" onClick={() => setStep(2)}>{t("next")}</button>
          </div>
        </div>
      </Over>
    );
  }
  return (
    <FieldWindow t={t} title={t(ADD[kind] ?? "profileAddText")} yes={t("profileCreate")} onClose={onClose}
      field={{ id: "", label: "", hint: "", type: kind, possible_values: [], is_hidden: false, source: "user" }} onSave={onAdd} />
  );
}

/** A field's edit window: who fills it is shown as it is. */
export function EditField({ t, field, onClose, onSave }: { t: Words; field: Field; onClose: () => void; onSave: (field: Field) => void }) {
  return <FieldWindow t={t} title={t(EDIT[field.type] ?? "profileEditText")} yes={t("saveChanges")} field={field} kept onClose={onClose} onSave={onSave} />;
}

function FieldWindow(o: { t: Words; title: string; yes: string; field: Field; kept?: boolean; onClose: () => void; onSave: (field: Field) => void }) {
  const { t } = o;
  const [label, setLabel] = useState(o.field.label || fieldName(t, o.field));
  const [hint, setHint] = useState(o.field.hint);
  const [source, setSource] = useState(o.field.source === "user" && o.field.type === "options_list" ? "options" : o.field.source ?? "user");
  const [options, setOptions] = useState((o.field.possible_values ?? []).join("\n"));
  // Whether what a profile says in it finds its person ("검색에 표시"), whatever kind of field it is.
  const [searched, setSearched] = useState(Boolean(o.field.is_searchable));
  const sources: [string, Word, Word][] = o.field.source === "scim" ? [["scim", "sourceScim", "sourceScimAbout"]]
    : [["user", "sourceUserEdits", "sourceUserAbout"], ["api", "sourceApi", "sourceApiAbout"], ...(o.field.type === "text" || o.field.type === "options_list" ? [["options", "sourceOptions", "sourceOptionsAbout"]] as [string, Word, Word][] : [])];
  const choices = options.split("\n").map((one) => one.trim()).filter(Boolean);
  const ready = (label.trim() || o.field.standard) && (source !== "options" || choices.length > 0);
  const save = () => o.onSave({
    ...o.field,
    // A standard one named as the screens name it keeps no name of its own.
    label: o.field.standard && label.trim() === fieldName(t, { label: "", standard: o.field.standard }) ? "" : label.trim(),
    hint: hint.trim(), source: source === "options" ? "user" : source,
    type: source === "options" ? "options_list" : o.field.type === "options_list" ? "text" : o.field.type,
    possible_values: source === "options" ? choices : [],
    is_searchable: searched,
  });
  return (
    <Over onClose={o.onClose}>
      <div className="m-modal m-edit-dialog" role="dialog" aria-label={o.title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head"><h2>{o.title}</h2></div>
        <LabelField t={t} label={label} onChange={setLabel} />
        <HintAndSearch t={t} hint={hint} onHint={setHint} searched={searched} onSearched={setSearched} />
        <hr className="m-preferences-line" />
        <h4 className="m-profile-window-label">{t("profileDataSource")}</h4>
        {sources.map(([value, word, about]) => (
          <label key={value} className="m-preferences-choice">
            <input type="radio" name="profile-source" checked={source === value} disabled={o.kept} onChange={() => setSource(value)} />
            <span><strong>{t(word)}</strong><br />{t(about)}</span>
          </label>
        ))}
        {source === "options" && (
          <textarea className="m-preferences-input m-preferences-words" rows={4} aria-label={t("fieldOptions")} placeholder={t("fieldOptions")}
            value={options} onChange={(event) => setOptions(event.target.value)} />
        )}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={o.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={!ready} onClick={save}>{o.yes}</button>
        </div>
      </div>
    </Over>
  );
}

function LabelField({ t, label, onChange }: { t: Words; label: string; onChange: (label: string) => void }) {
  return (
    <label className="m-profile-field">
      <span className="m-field-label">{t("profileLabel")}</span>
      <input autoFocus maxLength={50} value={label} placeholder={t("profileLabel")} onChange={(event) => onChange(event.target.value)} />
    </label>
  );
}

// fixed: found by it always, a title.
function HintAndSearch(o: { t: Words; hint: string; onHint: (hint: string) => void; searched: boolean; onSearched: (searched: boolean) => void; fixed?: boolean }) {
  const { t } = o;
  return (
    <>
      <label className="m-profile-field">
        <span className="m-field-label">{t("profilePlaceholder")}</span>
        <input maxLength={150} value={o.hint} placeholder={t("profilePlaceholderWord")} onChange={(event) => o.onHint(event.target.value)} />
      </label>
      <div className="m-profile-searched">
        <span><strong>{t("profileShowInSearch")}</strong>{t("profileShowInSearchAbout")}</span>
        <label className="m-big-switch" title={o.fixed ? t("profileAlwaysOn") : undefined}>
          <input type="checkbox" role="switch" aria-label={t("profileSearchIndexed")} checked={o.searched} disabled={o.fixed} onChange={() => o.onSearched(!o.searched)} />
        </label>
      </div>
    </>
  );
}

/** The edit window of a part every profile has: a section's name, or a field's
 * name, the words in it while it is empty and whether search finds people by
 * it. Named as the screens name it, it goes by theirs, in each reader's language. */
export function EditPart({ t, part, field, names, onClose, onSave }: {
  t: Words; part: string; field: boolean; names: ProfileNames; onClose: () => void; onSave: (named: ProfileNamed) => void;
}) {
  const theirs = partName(t, {}, part);
  const [label, setLabel] = useState(partName(t, names, part));
  const [hint, setHint] = useState(names[part]?.hint ?? "");
  const [searched, setSearched] = useState(partSearched(names, part));
  const title = t("profileEditNamed", { name: partName(t, names, part) });
  const save = () => onSave({ label: label.trim() === theirs ? "" : label.trim(), hint: hint.trim(), ...(field && { is_searchable: searched }) });
  return (
    <Over onClose={onClose}>
      <form className="m-modal m-edit-dialog" role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()} onSubmit={(event) => (event.preventDefault(), save())}>
        <div className="m-dialog-head"><h2>{title}</h2></div>
        <LabelField t={t} label={label} onChange={setLabel} />
        {field && <HintAndSearch t={t} hint={hint} onHint={setHint} searched={searched} onSearched={setSearched} fixed={part === "title" && partSearched(names, part)} />}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={!label.trim()}>{t("saveChanges")}</button>
        </div>
      </form>
    </Over>
  );
}
