// What a collection is made of, for a repeat to go through one by one: people,
// channels, words of one's own or a user group's people, or the values of steps
// before it.
import { useEffect, useRef } from "react";
import { fieldEnter } from "@leafen/shared-web/fieldKeyBoundary";

import * as I from "../icons";
import { SelectField } from "../SelectField";
import type { Word } from "../words";
import { useKnown } from "./context";
import { PickOne, PickSome } from "./fields";
import { VarText } from "./Variables";

// The most one gathers of what is picked for it (the server's MostCollected).
const MOST = 50;
const KINDS: [string, Word][] = [["text", "wfTypeText"], ["user", "wfTypeUser"], ["channel", "wfTypeChannel"], ["group", "wfCollectGroup"], ["", "wfCollectBefore"]];
const BEFORE = ["text", "texts", "user", "users", "channel", "channels", "item", "items", "message", "number", "file", "files", "canvas", "list", "time"];

export function CollectFields(props: { kind: string; values: string[]; onChange: (next: { kind?: string; values?: string[] }) => void }) {
  const known = useKnown();
  const { t } = known;
  const { kind, values } = props;
  const some = (of: string[], placeholder: Word, choices: { id: string; name: string }[]) => (
    <PickSome label={t("wfCollectValues")} placeholder={t(placeholder)} choices={choices} of={of} value={values}
      most={MOST} tooMany={t("wfCollectMost", { count: MOST })} onPick={(next) => props.onChange({ values: next })} />
  );
  return (
    <>
      <div className="m-wf-field">
        <span>{t("wfCollectKind")}</span>
        <SelectField label={t("wfCollectKind")} value={kind} options={KINDS.map(([value, word]) => ({ value, label: t(word) }))}
          onChange={(next) => next !== kind && props.onChange({ kind: next || undefined, values: next === "text" ? [""] : [] })} />
      </div>
      <div className="m-wf-field">
        <span>{t("wfCollectValues")}</span>
        {kind === "text" ? <Texts texts={values} onChange={(next) => props.onChange({ values: next })} />
          : kind === "user" ? some(["user"], "wfPickPeople", known.people)
          : kind === "channel" ? some(["channel"], "wfPickChannel", known.channels)
          : kind === "group" ? <PickOne label={t("wfPickGroup")} placeholder={t("wfPickGroup")} choices={known.groups} of={["group"]} value={values[0] ?? ""} onPick={(id) => props.onChange({ values: id ? [id] : [] })} />
          : some(BEFORE, "wfInsertVariable", [])}
      </div>
    </>
  );
}

/** Words of one's own, each on a line: Enter goes on to a new one. */
function Texts(props: { texts: string[]; onChange: (texts: string[]) => void }) {
  const { t } = useKnown();
  const { texts } = props;
  const box = useRef<HTMLDivElement>(null);
  // The line the caret goes to once it is there.
  const next = useRef(-1);
  useEffect(() => {
    if (next.current < 0) return;
    box.current?.querySelectorAll<HTMLElement>("[role=textbox]")[next.current]?.focus();
    next.current = -1;
  }, [texts.length]);
  const add = (at: number) => {
    if (texts.length >= MOST) return;
    next.current = at;
    props.onChange([...texts.slice(0, at), "", ...texts.slice(at)]);
  };
  return (
    <div className="m-wf-texts" ref={box}>
      {texts.map((text, at) => (
        // Lines have nothing of their own to go by: each is drawn anew from its words where they move.
        <div key={at} className="m-wf-text-line" onKeyDown={(event) => {
          if ((event.target as HTMLElement).role !== "textbox" || !fieldEnter(event)) return;
          event.preventDefault();
          add(at + 1);
        }}>
          <VarText label={t("wfCollectText", { at: at + 1 })} placeholder={t("wfCollectTextHint")} value={text} onChange={(words) => props.onChange(texts.map((one, index) => (index === at ? words : one)))} />
          {texts.length > 1 && (
            <button type="button" className="m-icon-button" aria-label={t("removeOne", { name: t("wfCollectText", { at: at + 1 }) })} onClick={() => props.onChange(texts.filter((_, index) => index !== at))}><I.Close size={14} /></button>
          )}
        </div>
      ))}
      <button type="button" className="m-plain m-small" disabled={texts.length >= MOST} onClick={() => add(texts.length)}><I.Plus size={14} /> {t("wfCollectAddText")}</button>
      {texts.length >= MOST && <small className="m-dim">{t("wfCollectMost", { count: MOST })}</small>}
    </div>
  );
}
