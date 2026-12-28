// What a question offers to choose from, as its builder writes it: a line each,
// Enter going on to the next, with how many letters are left in it; and, for a
// drop-down, the one it stands on as the form opens.
import { useEffect, useRef, useState } from "react";
import { fieldEnter } from "@leafen/shared-web/fieldKeyBoundary";

import * as I from "../icons";
import { SelectField } from "../SelectField";
import { useKnown } from "./context";
import type { Question } from "./model";
import { Said } from "./required";

const MOST = 100, LETTERS = 75;

export function OptionsField(props: { question: Question; marked: boolean; onChange: (next: Partial<Question>) => void }) {
  const { t } = useKnown();
  const { question, marked } = props;
  const options = question.options?.length ? question.options : [""];
  const lines = useRef<HTMLDivElement>(null);
  // The line the keys go to once it is drawn.
  const [next, setNext] = useState<number | null>(null);
  useEffect(() => {
    if (next === null) return;
    lines.current?.querySelectorAll("input")[next]?.focus();
    setNext(null);
  }, [next]);
  const add = (at: number) => {
    if (options.length >= MOST) return;
    props.onChange({ options: [...options.slice(0, at), "", ...options.slice(at)] });
    setNext(at);
  };
  // The one it stands on goes by its words: written otherwise, it stays the one; taken out, there is none.
  const write = (at: number, words: string) =>
    props.onChange({ options: options.map((one, index) => (index === at ? words : one)), ...(question.default !== undefined && question.default === options[at] ? { default: words || undefined } : {}) });
  const drop = (at: number) => props.onChange({ options: options.filter((_, index) => index !== at), ...(question.default === options[at] ? { default: undefined } : {}) });
  const offered = [...new Set(options.map((one) => one.trim()).filter(Boolean))];
  return (
    <>
      <div ref={lines} className="m-wf-field m-wf-options">
        <span>{t("choicesWord")}</span>
        {options.map((option, at) => (
          <div key={at} className="m-wf-option" aria-invalid={(marked && !option.trim()) || undefined}>
            <span className="m-wf-counted">
              <input
                value={option}
                maxLength={LETTERS}
                aria-label={t("choicePlaceholder", { at: at + 1 })}
                placeholder={t("choicePlaceholder", { at: at + 1 })}
                onChange={(event) => write(at, event.target.value)}
                onKeyDown={(event) => {
                  if (!fieldEnter(event)) return;
                  event.preventDefault();
                  // From an empty line there is nothing to go on from; to one that waits, no other is made.
                  if (!option.trim()) return;
                  if (options[at + 1] === "") setNext(at + 1);
                  else add(at + 1);
                }}
              />
              <small>{LETTERS - option.length}</small>
            </span>
            <button type="button" className="m-icon-button" aria-label={t("delete")} onClick={() => drop(at)}><I.Close size={14} /></button>
            {marked && !option.trim() && <Said t={t} word="wfOptionNeeded" />}
          </div>
        ))}
        <button type="button" className="m-plain m-small" disabled={options.length >= MOST} onClick={() => add(options.length)}><I.Plus size={14} /> {t("addChoice")}</button>
      </div>
      {question.type === "select" && offered.length > 0 && (
        <div className="m-wf-field">
          <span>{t("wfDefaultOption")}<small> {t("optionalWord")}</small></span>
          <SelectField label={t("wfDefaultOption")} value={question.default?.trim() ?? ""} onChange={(value) => props.onChange({ default: value || undefined })}
            options={[{ value: "", label: t("wfNoDefault") }, ...offered.map((one) => ({ value: one, label: one }))]} />
        </div>
      )}
    </>
  );
}
