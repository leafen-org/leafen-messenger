// The fields of a step's window, one for each kind of what a step is told.
import { useContext, useEffect, useMemo, useState } from "react";

import { acted } from "../act";
import { Composer } from "../Composer";
import { EmojiFace } from "../EmojiFace";
import { EmojiPicker } from "../EmojiPicker";
import { useFrontline } from "../guest";
import * as I from "../icons";
import { HOLDS } from "../list/model";
import { emptyList } from "../list/templates";
import { ListPick } from "../ListPick";
import { PeoplePicker, type Choice } from "../PeoplePicker";
import { useSoon } from "../readFiles";
import { richBlocks, variableSpan, type RichBlock } from "../richtext";
import { Under } from "../Under";
import { madeHere } from "../workspaceRules";
import { ButtonsField } from "./Buttons";
import { CollectFields } from "./Collect";
import { useKnown } from "./context";
import { called, filled, takes, type Button, type Field, type Question, type Value } from "./model";
import { QuestionsField } from "./Questions";
import { Said, useMark } from "./required";
import { shapedKind, useChipShapes } from "./shapes";
import { SheetCells, SheetFilePick, SheetTabPick } from "./SheetFields";
import { Values, VariableMenu, VarText } from "./Variables";
import { WaitField } from "./WaitField";

/** A name a value goes by in what is kept. */
const token = (value: Value) => `{{${value.name}}}`;

// A field that picks by name, its values first in the list; those of its kinds are also put in from the menu of
// values, as in a field of words.
function Picking(props: {
  label: string; placeholder: string; choices: Choice[]; of?: string[]; picked: string[]; most?: number; tooMany?: string;
  onPick: (ids: string[]) => void; onWords?: (words: string) => void;
}) {
  // The words the screen's own: a window that offers no values knows of none.
  const { t } = useKnown();
  const { values } = useContext(Values);
  const { of = [], picked } = props;
  const fit = values.filter((one) => takes(of, one));
  return (
    <div className="m-var-field">
      <PeoplePicker
        t={t}
        label={props.label}
        placeholder={props.placeholder}
        choices={[...fit.map((one) => ({ id: token(one), name: `{} ${one.label}` })), ...props.choices]}
        picked={picked}
        opens
        onPick={props.onPick}
        onWords={props.onWords}
        most={props.most}
        tooMany={props.tooMany}
      />
      {fit.length > 0 && <VariableMenu of={of} onPick={(value) => !picked.includes(token(value)) && !(props.most && picked.length >= props.most) && props.onPick([...picked, token(value)])} />}
    </div>
  );
}

/** Picking one of a list by name, a value among them. */
export function PickOne(props: { label: string; placeholder: string; choices: Choice[]; of?: string[]; value: string; onPick: (id: string) => void; onWords?: (words: string) => void }) {
  return <Picking {...props} placeholder={props.value ? "" : props.placeholder} picked={props.value ? [props.value] : []} onPick={(ids) => props.onPick(ids.at(-1) ?? "")} />;
}

/** A list or a canvas, found by what of its name is typed: a page of them
 * at a time, the one picked named by its own. */
export function FilePick(props: { kind: "list" | "canvas"; label: string; placeholder: string; of?: string[]; value: string; onPick: (id: string) => void }) {
  const { t, findFiles, fileTitles, wantFile } = useKnown();
  const frontline = useFrontline();
  const [words, setWords] = useState("");
  const soon = useSoon(words);
  const [found, setFound] = useState<{ id: string; title: string }[]>([]);
  // There is none at all to pick: one can be made here.
  const [none, setNone] = useState(false);
  useEffect(() => {
    let current = true;
    void findFiles(props.kind, soon).then((files) => {
      if (!current) return;
      setFound(files ?? []);
      if (!soon.trim()) setNone(files?.length === 0);
    });
    return () => {
      current = false;
    };
  }, [props.kind, soon, findFiles]);
  const [making, setMaking] = useState(false);
  const make = async () => {
    setMaking(true);
    const made = props.kind === "list" ? await acted("slackLists.create", { ...madeHere(), ...emptyList(t) }) : await acted("canvases.create", {});
    setMaking(false);
    if (made.ok) props.onPick("list_id" in made ? made.list_id : made.canvas_id);
  };
  useEffect(() => wantFile(props.value), [props.value, wantFile]);
  const choices = found.map((file) => ({ id: file.id, name: file.title || t("untitled") }));
  if (props.value && !choices.some((one) => one.id === props.value) && fileTitles[props.value] !== undefined) {
    choices.push({ id: props.value, name: fileTitles[props.value] || t("untitled") });
  }
  return (
    <>
      <PickOne label={props.label} placeholder={props.placeholder} choices={choices} of={props.of} value={props.value} onPick={props.onPick} onWords={setWords} />
      {none && !props.value && (
        <p className="m-dim m-wf-lacks">
          {t(props.kind === "list" ? "wfNoLists" : "wfNoCanvases")}
          {!frontline && <button type="button" className="m-link-button" disabled={making} onClick={() => void make()}>{t(props.kind === "list" ? "newList" : "newCanvas")}</button>}
        </p>
      )}
    </>
  );
}

/** Picking some, values among them. */
export const PickSome = (props: { label: string; placeholder: string; choices: Choice[]; of: string[]; value: string[]; most?: number; tooMany?: string; onPick: (ids: string[]) => void }) => (
  <Picking {...props} picked={props.value} />
);

/** An emoji, picked from the whole list. */
export function EmojiField(props: { label: string; value: string; onPick: (name: string) => void }) {
  const { t } = useKnown();
  const [open, setOpen] = useState(false);
  const name = props.value.replace(/^:|:$/g, "");
  return (
    <span className="m-menu-holder">
      <button type="button" className="m-plain m-wf-emoji" aria-expanded={open} onClick={() => setOpen(!open)}>
        {name ? <><EmojiFace name={name} /> <span>:{name}:</span></> : <><I.Smile size={16} /> {t("wfAddEmoji")}</>}
      </button>
      {open && <Under plain label={props.label} onClose={() => setOpen(false)}><EmojiPicker t={t} onClose={() => setOpen(false)} onPick={(picked) => (setOpen(false), props.onPick(picked))} /></Under>}
    </span>
  );
}

// A message as its box writes it, its values' names those of now.
function named(blocks: unknown, values: Value[]): RichBlock[] {
  const relabel = (node: unknown): unknown => {
    if (Array.isArray(node)) return node.map(relabel);
    if (!node || typeof node !== "object") return node;
    const one = node as Record<string, unknown>;
    if (one.type !== "variable") return Object.fromEntries(Object.entries(one).map(([key, inner]) => [key, relabel(inner)]));
    const value = values.find((each) => each.name === one.name);
    return { ...one, label: value?.label ?? one.label, kind: value && shapedKind(value.type) };
  };
  return relabel(richBlocks(blocks)) as RichBlock[];
}

function MessageField(props: { label: string; value: unknown; onChange: (blocks: unknown) => void }) {
  const known = useKnown();
  const { values } = useContext(Values);
  // What the box opens with; it keeps its own words after.
  const start = useMemo(() => named(props.value, values), []);
  // Each value's chip opens the shapes it may be written in at its ⌄.
  const shapes = useChipShapes(known.t);
  const chip = (value: Value) => variableSpan(value.name, value.label, { kind: shapedKind(value.type) });
  return (
    <div className="m-wf-message" onMouseDown={shapes.onMouseDown} onClick={shapes.onClick}>
      <Composer
        t={known.t}
        language={known.language}
        people={known.people.map(({ id, name }) => ({ id, name }))}
        names={known.names}
        placeholder={props.label}
        takeRef={{ current: null }}
        draft={start}
        field
        lean
        onDraft={(_, blocks) => void props.onChange(blocks ? JSON.parse(blocks) : [])}
        tools={(insert) => <VariableMenu onPick={(value) => insert(chip(value))} onPickAll={(all) => insert(all.map(chip))} />}
      />
      {shapes.menu}
    </div>
  );
}

function CellsField(props: { list: string; value: Record<string, string>; onChange: (cells: Record<string, string>) => void }) {
  const known = useKnown();
  const { t } = known;
  const columns = known.columns[props.list];
  if (!props.list) return <p className="m-dim">{t("wfPickListFirst")}</p>;
  if (!columns) return <p className="m-dim">{t("loadingWord")}</p>;
  const set = (id: string, words: string) => {
    const next = { ...props.value };
    if (words) next[id] = words;
    else delete next[id];
    props.onChange(next);
  };
  // Those the list's screen shows, and any other something is already given for.
  const written = columns.filter((column) => (!column.hidden || props.value[column.id]) && !["created_by", "last_edited_by", "created_time", "last_edited_time", "vote", "attachment", "message"].includes(column.type));
  return (
    <div className="m-wf-cells">
      {written.map((column) => {
        const value = props.value[column.id] ?? "";
        const people = ["user", "assignee", "todo_assignee"].includes(column.type);
        return (
          <div key={column.id} className="m-wf-field">
            <span>{column.name}</span>
            {people || column.type === "channel" ? (
              <PickSome
                label={column.name}
                placeholder={t(people ? "wfPickPeople" : "wfPickChannel")}
                choices={people ? known.people : known.channels}
                of={people ? ["user", "users"] : ["channel", "channels"]}
                value={value ? value.split(",") : []}
                onPick={(ids) => set(column.id, ids.join(","))}
              />
            ) : column.type === "checkbox" || column.type === "todo_completed" ? (
              <ListPick value={value} aria-label={column.name} onChange={(event) => set(column.id, event.target.value)}>
                <option value="">{t("wfLeave")}</option>
                <option value="true">{t("wfChecked")}</option>
                <option value="false">{t("wfUnchecked")}</option>
              </ListPick>
            ) : column.type === "select" || column.type === "multi_select" ? (
              <PickOne
                label={column.name}
                placeholder={t("choosePlaceholder")}
                choices={(column.options?.choices ?? []).map((choice) => ({ id: choice.label, name: choice.label }))}
                of={["text"]}
                value={value}
                onPick={(words) => set(column.id, words)}
              />
            ) : (
              <VarText label={column.name} value={value} placeholder={HOLDS[column.type] === "date" ? "2026-12-31" : undefined} of={HOLDS[column.type] === "date" ? ["time", "day"] : undefined} onChange={(words) => set(column.id, words)} />
            )}
          </div>
        );
      })}
    </div>
  );
}

/** A value of some kinds, chosen from those before the step. */
function FromField(props: { label: string; of: string[]; value: string; none: string; onPick: (value: string) => void }) {
  const { t, values, nameOf } = useContext(Values);
  const picked = values.find((one) => token(one) === props.value);
  return (
    <div className="m-wf-from">
      {props.value && (
        <span className="m-chip">
          {`{} ${picked ? `${nameOf(picked.from)} · ${picked.label}` : t("wfGoneVariable")}`}
          <button type="button" aria-label={t("delete")} onClick={() => props.onPick("")}><I.Close size={12} /></button>
        </span>
      )}
      {values.some((one) => props.of.includes(one.type)) ? (
        <VariableMenu plain of={props.of} label={t(props.value ? "wfChange" : "choosePlaceholder")} onPick={(value) => props.onPick(token(value))} />
      ) : (
        <p className="m-dim">{props.none}</p>
      )}
    </div>
  );
}

/** One field of a step's window: its name over what it takes. */
export function StepField(props: { field: Field; inputs: Record<string, unknown>; onChange: (next: Record<string, unknown>) => void }) {
  const known = useKnown();
  const { t } = known;
  const { field, inputs } = props;
  const label = called(t, field);
  const value = inputs[field.name];
  const words = typeof value === "string" ? value : "";
  const some = Array.isArray(value) ? (value as string[]) : [];
  const set = (next: unknown) => props.onChange({ [field.name]: next });
  const list = typeof inputs.list === "string" ? inputs.list : "";
  // An emoji and a form's questions are marked only by a press, with nothing said of them.
  // Nor a message's buttons: each says what it lacks itself.
  const quiet = field.kind === "emoji" || field.kind === "questions" || field.kind === "buttons";
  const mark = useMark(field.name, Boolean(field.must) && !quiet && !filled(value));
  const said = mark.said && !quiet;
  useEffect(() => {
    if (field.name === "list" && /^F/.test(words)) known.wantList(words);
  }, [words]);
  const body = (() => {
    switch (field.kind) {
      case "line":
        return <VarText label={label} value={words} placeholder={field.example || (field.placeholder && t(field.placeholder))} onChange={set} />;
      case "text":
        return <VarText tall label={label} value={words} onChange={set} />;
      case "message":
        return <MessageField label={label} value={value} onChange={set} />;
      case "people":
        return <PickSome label={label} placeholder={t("wfPickPeople")} choices={known.people} of={["user", "users"]} value={some} onPick={set} />;
      case "person":
        return <PickOne label={label} placeholder={t("wfPickPeople")} choices={known.people} of={["user"]} value={words} onPick={set} />;
      case "channel":
        return <PickOne label={label} placeholder={t("wfPickChannel")} choices={known.channels} of={["channel"]} value={words} onPick={set} />;
      case "emoji":
        return <EmojiField label={label} value={words} onPick={set} />;
      case "list":
        return <FilePick
          kind="list"
          label={label}
          placeholder={t("wfPickList")}
          of={["list"]}
          value={words}
          onPick={(id) => props.onChange({ [field.name]: id, ...(inputs.cells ? { cells: {} } : {}), ...(inputs.column ? { column: "" } : {}) })}
        />;
      case "canvas":
        return <FilePick kind="canvas" label={label} placeholder={t("wfPickCanvas")} of={["canvas"]} value={words} onPick={set} />;
      case "group":
        return <PickOne label={label} placeholder={t("wfPickGroup")} choices={known.groups} of={["group"]} value={words} onPick={set} />;
      case "item":
        return <FromField label={label} of={["item"]} value={words} none={t("wfNoItems")} onPick={set} />;
      case "from":
        return <FromField label={label} of={field.of ?? []} value={words} none={t(field.of?.includes("message") ? "wfNoMessages" : "wfNoCollections")} onPick={set} />;
      case "cells":
        return <CellsField list={list} value={(value as Record<string, string>) ?? {}} onChange={set} />;
      case "sheetFile":
        return <SheetFilePick label={label} file={words} name={typeof inputs.name === "string" ? inputs.name : ""}
          onPick={(file, name) => props.onChange({ file, name, sheet: "", cells: {} })} />;
      case "sheetTab":
        return <SheetTabPick label={label} file={typeof inputs.file === "string" ? inputs.file : ""} sheet={words} onPick={(sheet) => props.onChange({ sheet, cells: {} })} />;
      case "sheetCells":
        return <SheetCells file={typeof inputs.file === "string" ? inputs.file : ""} sheet={typeof inputs.sheet === "string" ? inputs.sheet : ""}
          value={(value as Record<string, string>) ?? {}} onChange={set} />;
      case "column":
        return (
          <ListPick value={words} aria-label={label} onChange={(event) => set(event.target.value)}>
            <option value="">{t("wfAnyItem")}</option>
            {(known.columns[list] ?? []).filter((column) => !column.hidden || column.id === words).map((column) => <option key={column.id} value={column.id}>{column.name}</option>)}
          </ListPick>
        );
      case "switch":
        return <input type="checkbox" checked={words === "true"} onChange={(event) => set(event.target.checked ? "true" : "")} />;
      case "choice":
        return (
          <ListPick value={words || (field.must ? "" : field.choices![0]![0])} aria-label={label} onChange={(event) => set(event.target.value)}>
            {field.must && !words && <option value="">{t("choosePlaceholder")}</option>}
            {field.choices!.map(([id, word]) => <option key={id} value={id}>{t(word)}</option>)}
          </ListPick>
        );
      case "times":
        // The most a run takes (the server's MostRepeats), said where it is written.
        return (
          <>
            <input type="number" min={1} max={100} value={words} aria-label={label} aria-invalid={Number(words) > 100} onChange={(event) => set(event.target.value)} />
            {Number(words) > 100 && <small className="m-kit-wrong" role="alert">{t("wfTimesMost", { count: 100 })}</small>}
          </>
        );
      case "wait":
        return <WaitField seconds={words} weekdays={inputs.weekdays as string | undefined} until={inputs.until as string | undefined} onChange={props.onChange} />;
      case "questions":
        return <QuestionsField title={typeof inputs.title === "string" ? inputs.title : ""} questions={(value as Question[]) ?? []} onChange={set} />;
      case "buttons":
        return <ButtonsField buttons={(value as Button[]) ?? []} exclusive={inputs.exclusive as boolean | undefined} said={mark.said} onChange={props.onChange} />;
      case "values":
        return <CollectFields kind={typeof inputs.kind === "string" ? inputs.kind : ""} values={some} onChange={props.onChange} />;
    }
  })();
  return (
    <div className={field.kind === "switch" ? "m-wf-field m-wf-switch" : "m-wf-field"} aria-invalid={said || undefined} ref={mark.ref} onBlur={quiet ? undefined : mark.onBlur}>
      {field.kind !== "questions" && field.kind !== "buttons" && field.kind !== "values" && <span>{label}{!field.must && field.kind !== "switch" && <small> {t("optionalWord")}</small>}</span>}
      {body}
      {said && <Said t={t} word={field.said} />}
      {(field.note || field.hint) && <small className="m-dim">{field.note || t(field.hint!)}</small>}
    </div>
  );
}
