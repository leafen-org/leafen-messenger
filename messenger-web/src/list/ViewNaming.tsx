// The small windows a view is named in, at what opened them: one that is there
// under another name, and a new one — a table or a board —, made empty or, as
// "새 보기로 저장", of what the reader made of the view shown.
import { useState, type ReactNode } from "react";

import { fieldEnter } from "@leafen/shared-web/fieldKeyBoundary";
import * as I from "../icons";
import { Under } from "../Under";
import { useList } from "./Cell";
import type { View } from "./model";

// The longest name a view has.
const LONGEST = 60;

function Naming(props: { title: string; name: string; yes: string; toEnd?: boolean; children?: ReactNode; onClose: () => void; onSave: (name: string) => Promise<unknown> | void }) {
  const { t } = useList();
  const [name, setName] = useState(props.name);
  const [going, setGoing] = useState(false);
  const ready = name.trim() !== "" && !going;
  const save = () => {
    if (!ready) return;
    setGoing(true);
    void Promise.resolve(props.onSave(name.trim())).finally(() => setGoing(false));
  };
  return (
    <Under label={props.title} className="m-view-rename" toEnd={props.toEnd} onClose={props.onClose}>
      <div className="m-views-head">
        <strong>{props.title}</strong>
        <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
      </div>
      <label className="m-view-rename-name">
        <input autoFocus maxLength={LONGEST} value={name} aria-label={t("viewName")} placeholder={t("viewName")} onChange={(event) => setName(event.target.value)}
          onKeyDown={(event) => fieldEnter(event) && save()} />
        <small>{LONGEST - name.length}</small>
      </label>
      {props.children}
      <div className="m-modal-buttons">
        <button type="button" className="m-plain m-small" onClick={props.onClose}>{t("cancel")}</button>
        <button type="button" className="m-green m-small" disabled={!ready} onClick={save}>{props.yes}</button>
      </div>
    </Under>
  );
}

export function ViewRename(props: { view: View; onClose: () => void; onSave: (name: string) => void }) {
  const { t } = useList();
  return <Naming title={t("viewRename")} name={props.view.name} yes={t("save")} onClose={props.onClose} onSave={(name) => (props.onClose(), name !== props.view.name && props.onSave(name), undefined)} />;
}

/** The two layouts, one of them chosen. */
export function Layouts({ type, onType }: { type: View["type"]; onType: (type: View["type"]) => void }) {
  const { t } = useList();
  return (
    <div className="m-view-layouts" role="radiogroup" aria-label={t("layoutWord")}>
      {(["table", "board"] as const).map((one) => (
        <button key={one} type="button" role="radio" aria-checked={type === one} onClick={() => onType(one)}>
          {one === "table" ? <I.ListTable size={20} /> : <I.Board size={20} />} {t(one === "table" ? "layoutTable" : "layoutBoard")}
        </button>
      ))}
    </div>
  );
}

/** A new view: of what one shows (from), saved as it is, or a table or a board of all there is. */
export function ViewNew(props: { from?: View; toEnd?: boolean; onClose: () => void; onSave: (view: Partial<View>) => Promise<unknown> }) {
  const { t } = useList();
  const [type, setType] = useState<View["type"]>("table");
  const save = (name: string) => {
    const { id: _own, is_default_view: _default, built_in: _built, ...from } = props.from ?? { type, show_completed_items: true };
    return props.onSave({ ...from, name });
  };
  return (
    <Naming title={t("newView")} name="" yes={t("create")} toEnd={props.toEnd} onClose={props.onClose} onSave={save}>
      {!props.from && <Layouts type={type} onType={setType} />}
      <p>{t("newViewHelp")}</p>
    </Naming>
  );
}
