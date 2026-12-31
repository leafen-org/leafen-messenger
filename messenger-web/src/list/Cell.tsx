// One cell of a list: how each kind of value shows, and how it is changed —
// a box over its words, a list to pick from, a month, a press.
import { createContext, useContext, useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";

import { fieldEnter, fieldGivesUp, imeComposing } from "@leafen/shared-web/fieldKeyBoundary";
import "./choiceChip.css";

import { AT, ChannelWordsOf } from "../channelMark";
import { useCardFile } from "../cardFile";
import { MonthPicker } from "../Calendar";
import { GivenFace } from "../GivenFace";
import { GivenPick } from "../GivenPick";
import { callMethod } from "../api";
import { broadcast } from "../liveBus";
import * as I from "../icons";
import { RichBlocks } from "../MessageText";
import { linkTarget, openFileWindow, useNamesInLines } from "../mrkdwn";
import { EmojiFace } from "../EmojiFace";
import { richBlocks, type RichBlock } from "../richtext";
import { Under } from "../Under";
import { kindOf, markOf } from "../fileKinds";
import { upload } from "../useAttachments";
import type { Words } from "../words";
import { dayWords, today, written } from "./days";
import { HOLDS, textOf, valueOf, words, type Choice, type Column, type Item, type Named } from "./model";
import type { CellChange, CellValue } from "./useListData";
import { clockShape } from "../myPrefs";
import { CellPeople } from "./CellPeople";
import { PickEditor } from "./PickEditor";
import { useWaiting, type Waiting } from "./waitingField";
import type { ListPerson } from "./people";
import { plain, richOf, richTogether } from "./cellWords";
import type { Lacking } from "./lacking";
import { MessageCell } from "./MessageCell";
import { listed } from "../namesSaid";

export type ListContextValue = {
  // The list's ID.
  id: string;
  t: Words;
  language: string;
  me: string;
  named: Named;
  channels: { id: string; name: string }[];
  writes: boolean;
  // Who may be put in a cell (people.ts), and everyone the list's items name.
  people: ListPerson[];
  seen: string[];
  // How many comments an item has.
  commentsOf: (item: string) => number;
  // Whether an item is marked done.
  done: (item: Item) => boolean;
  // Who of those shown can't open it (lacking.ts).
  lacking: Lacking;
  // Whether sharing it with someone just put in an item is being asked about.
  asking: boolean;
  // Its link, the workspace everyone with it is of, and saying what was done.
  link: string;
  workspace: string;
  say: (text: string) => void;
  openPerson: (id: string) => void;
  openChannel: (id: string) => void;
  openAddress: (address: string) => void;
  openCanvas: (id: string) => void;
  save: (item: Item, column: Column, given: CellValue, shown: unknown) => Promise<boolean>;
  // Several cells at once, drawn together and sent together.
  saveCells: (changes: CellChange[]) => Promise<boolean>;
  // What the reader last changed in the list taken back, or done again (listUndo.ts).
  takeBack?: (again: boolean) => void;
  addChoice: (column: Column, label: string) => Promise<Choice | null>;
  // An item's sharing window and its history at the list's right.
  shareItem: (item: Item) => void;
  historyOf: (item: Item) => void;
};
export const ListContext = createContext<ListContextValue | null>(null);
export const useList = () => useContext(ListContext)!;

/** What a choice is shown as. */
export const ChoiceChip = ({ choice }: { choice: Choice }) => <span className="m-pick-chip" data-color={choice.color ?? "gray"}>{choice.label}</span>;

// bare: its picture alone, larger, its name said as it is pointed at.
function FileMark({ id, bare }: { id: string; bare?: boolean }) {
  const { id: holder, openCanvas, t } = useList();
  const file = useCardFile(id, holder);
  // One deleted since leaves the cell; where its files are chosen it is still there to take out.
  if (!file) return bare && file === null ? null : <span className="m-cell-file">{file === null ? t("fileGone") : "…"}</span>;
  const open = (event: React.MouseEvent) => {
    event.stopPropagation();
    if (file.canvas) openCanvas(id);
    else if (file.list) broadcast({ type: "open_list", file: id });
    else openFileWindow(file.url);
  };
  return (
    <button type="button" className="m-cell-file" data-bare={bare ? "" : undefined} title={file.title} aria-label={bare ? file.title : undefined} onClick={open}>
      {bare && (file.canvas || file.list) ? <GivenFace kind={file.canvas ? "canvas" : "list"} /> : file.canvas ? <I.Canvas size={14} /> : file.list ? <I.ListTable size={14} />
        : file.mimetype.startsWith("image/") ? <img src={file.url} alt="" /> : <span className="m-file-mark" data-kind={kindOf(file)}>{markOf(file.name)}</span>}
      {!bare && <span>{file.title}</span>}
    </button>
  );
}

/** A cell's value as it is read. */
export function CellView({ column, item, whole }: { column: Column; item: Item; whole?: boolean }): ReactNode {
  const list = useList();
  useNamesInLines();
  const value = valueOf(column, item);
  const holds = HOLDS[column.type];
  if (holds === "vote") return <Vote column={column} item={item} />;
  if (value === undefined) return null;
  const by = column.type.endsWith("_by");
  // A field may show its people by their pictures alone ("이름 표시" off).
  const bare = !whole && column.options?.show_member_name === false;
  if (holds === "user" || by) return <CellPeople people={words(value)} bare={bare} />;
  switch (holds) {
    case "rich_text":
      return whole ? <RichBlocks blocks={richBlocks(value)} names={list.named.users} me={list.me} /> : <span className="m-cell-words">{plain(value, list.named.users)}</span>;
    case "select":
      return words(value).map((one) => {
        const choice = column.options?.choices?.find((other) => other.value === one);
        return choice ? <ChoiceChip key={one} choice={choice} /> : null;
      });
    case "date":
      return (
        <span className={overdue(column, item) && !list.done(item) ? "m-cell-day m-cell-late" : "m-cell-day"}>
          <I.Calendar size={14} /> {dayWords(list.language, words(value)[0] ?? "", column.options?.date_format)}
        </span>
      );
    case "channel":
      return words(value).map((id) => (
        <button key={id} type="button" className="m-cell-link" onClick={(event) => (event.stopPropagation(), list.openChannel(id))}>
          <ChannelWordsOf id={id} said={`# ${AT}`} name={list.named.channels(id) ?? list.t("privateChannel")} />
        </button>
      ));
    case "attachment":
      return words(value).map((id) => <FileMark key={id} id={id} bare />);
    case "canvas":
      return words(value).map((id) => <FileMark key={id} id={id} />);
    case "rating": {
      const given = (value as number[])[0] ?? 0;
      return <span aria-label={String(given)}>{Array.from({ length: Number(given) }, (_, at) => <EmojiFace key={at} name={column.options?.emoji ?? ":star:"} />)}</span>;
    }
    case "number":
      return <span className="m-cell-number">{new Intl.NumberFormat(list.language, column.options?.precision === undefined
        ? {}
        : { minimumFractionDigits: column.options.precision, maximumFractionDigits: column.options.precision }).format((value as number[])[0] ?? 0)}</span>;
    case "email":
      return <a href={`mailto:${words(value)[0]}`} onClick={(event) => event.stopPropagation()}>{words(value)[0]}</a>;
    case "phone":
      return <a href={`tel:${words(value)[0]}`} onClick={(event) => event.stopPropagation()}>{words(value)[0]}</a>;
    case "link":
      return (value as { originalUrl: string; displayName?: string }[]).map((link) => (
        linkTarget(link.originalUrl) ? (
          <a key={link.originalUrl} href={linkTarget(link.originalUrl)!} target="_blank" rel="noreferrer noopener" onClick={(event) => event.stopPropagation()}>{link.displayName || link.originalUrl.replace(/^https?:\/\//, "")}</a>
        ) : <span key={link.originalUrl}>{link.displayName || link.originalUrl}</span>
      ));
    case "message":
      return (value as { value: string }[]).map((message) => (
        <MessageCell key={message.value} link={message.value} names={list.named.users} fallback={list.t("openMessage")} onOpen={() => list.openAddress(message.value)} />
      ));
    case "":
      return <span>{new Intl.DateTimeFormat(list.language, { month: "short", day: "numeric", ...clockShape() }).format(new Date(((value as number[])[0] ?? 0) * 1000))}</span>;
    default:
      return <span>{textOf(column, item, list.named)}</span>;
  }
}

const overdue = (column: Column, item: Item) => {
  if (!["todo_due_date", "due_date"].includes(column.type)) return false;
  const last = (words(item.cells[column.id])[0] ?? "").split(":").pop() ?? "";
  return last !== "" && last < today();
};

function Vote({ column, item }: { column: Column; item: Item }) {
  const list = useList();
  const votes = words(item.cells[column.id]);
  const mine = votes.includes(list.me);
  const press = (event: React.MouseEvent) => {
    event.stopPropagation();
    const next = mine ? votes.filter((id) => id !== list.me) : [...votes, list.me];
    void list.save(item, column, { vote: !mine }, next.length > 0 ? next : undefined);
  };
  return (
    <button type="button" className="m-reaction" aria-pressed={mine} disabled={!list.writes} title={listed(votes.map((id) => list.named.users[id] ?? id))} onClick={press}>
      <EmojiFace name={column.options?.emoji ?? ":+1:"} /> {votes.length}
    </button>
  );
}

/** Whether a press on a cell changes it, rather than opening a way to. */
export const pressed = (column: Column) => HOLDS[column.type] === "checkbox";
/** Whether a cell can be changed by hand. */
export const editable = (column: Column) => !["", "vote", "reference"].includes(HOLDS[column.type] ?? "");

/** Whether a letter typed on a cell chosen starts changing it: files are picked by Enter. */
export const typedInto = (column: Column) => editable(column) && !["checkbox", "attachment", "canvas"].includes(HOLDS[column.type] ?? "");
/** Those written in a field of the cell's own, which waits in a chosen one (waitingField.ts); a day and stars are picked. */
export const waitsFor = (column: Column) => typedInto(column) && !["date", "rating"].includes(HOLDS[column.type] ?? "");

/** What a cell's words are saved as; before, what they were typed over. */
export function given(column: Column, text: string, before?: unknown, names?: Record<string, string>): { given: CellValue; shown: unknown } | null {
  const typed = text.trim();
  const holds = HOLDS[column.type]!;
  if (holds === "rich_text") {
    const blocks = richOf(typed, before, names);
    return { given: { rich_text: blocks }, shown: typed ? blocks : undefined };
  }
  if (typed === "") return { given: { [holds]: [] }, shown: undefined };
  if (holds === "number") {
    const number = Number(typed.replace(/,/g, ""));
    return Number.isFinite(number) ? { given: { number: [number] }, shown: [number] } : null;
  }
  if (holds === "link") {
    const address = /^[a-z]+:/i.test(typed) ? typed : `https://${typed}`;
    return { given: { link: [{ originalUrl: address }] }, shown: [{ originalUrl: address }] };
  }
  if (holds === "message") return { given: { message: [typed] }, shown: [{ value: typed }] };
  return { given: { [holds]: [typed] }, shown: [typed] };
}

const asTyped = (column: Column, item: Item, named: Named) => {
  const value = valueOf(column, item);
  if (HOLDS[column.type] === "number") return value === undefined ? "" : String((value as number[])[0]);
  if (HOLDS[column.type] === "link") return value === undefined ? "" : (value as { originalUrl: string }[])[0]!.originalUrl;
  return textOf(column, item, named);
};

/** The way a cell is changed, over it; start is what was typed on it chosen,
 * which goes on after the words it has, or is looked for in its picker; done
 * says whether Enter went on. */
export function CellEditor({ column, item, start, wait, onDone }: { column: Column; item: Item; start?: string; wait?: Waiting; onDone: (next?: boolean) => void }) {
  const list = useList();
  const holds = HOLDS[column.type];
  if (holds === "select" || holds === "user" || holds === "channel") return <PickEditor column={column} item={item} start={start} wait={wait} onDone={onDone} />;
  if (holds === "date") return <DayEditor column={column} item={item} onDone={onDone} />;
  if (holds === "rating") return <RatingEditor column={column} item={item} onDone={onDone} />;
  if (holds === "attachment" || holds === "canvas") return <FileEditor column={column} item={item} onDone={onDone} />;
  return <TextEditor key={column.id} column={column} item={item} start={start} wait={wait} onDone={onDone} save={list.save} />;
}

function TextEditor({ column, item, start, wait, onDone, save }: { column: Column; item: Item; start?: string; wait?: Waiting; onDone: (next?: boolean) => void; save: ListContextValue["save"] }) {
  const list = useList();
  const field = useRef<HTMLTextAreaElement>(null);
  useWaiting(field, wait);
  const before = asTyped(column, item, list.named), names = list.named.users;
  // What it said as it was opened, and by whose names: what someone else puts in the cell meanwhile, or a name read late, is nothing typed here.
  const opened = useRef({ words: before, value: valueOf(column, item), names });
  if (wait) opened.current = { words: before, value: valueOf(column, item), names };
  const [text, setText] = useState(before + (start ?? ""));
  const [bad, setBad] = useState(false);
  const latest = useRef(text);
  latest.current = text;
  const over = useRef(false);
  const keep = (next: boolean) => {
    if (over.current) return;
    const was = opened.current;
    if (latest.current.trim() !== was.words.trim()) {
      const made = given(column, latest.current, was.value, was.names);
      if (!made) return setBad(true);
      const both = "rich_text" in made.given && richTogether(made.given.rich_text as RichBlock[], was, { value: valueOf(column, item), names });
      if (both) void save(item, column, { rich_text: both }, both.length ? both : undefined);
      else void save(item, column, made.given, made.shown);
    }
    over.current = true;
    onDone(next);
  };
  const onKeyDown = (event: KeyboardEvent) => {
    if (wait) return;
    event.stopPropagation();
    if (imeComposing(event)) return;
    if (fieldEnter(event) && !event.shiftKey) {
      event.preventDefault();
      keep(true);
    } else if (fieldGivesUp(event)) {
      event.preventDefault();
      over.current = true;
      onDone();
    }
  };
  return (
    <textarea
      ref={field}
      autoFocus={!wait}
      rows={1}
      className="m-cell-box"
      data-waiting={wait ? "" : undefined}
      aria-label={column.name}
      aria-invalid={bad}
      value={wait ? before : text}
      onFocus={(event) => event.currentTarget.setSelectionRange(event.currentTarget.value.length, event.currentTarget.value.length)}
      onChange={(event) => (setBad(false), setText(event.target.value), wait?.typed())}
      onKeyDown={onKeyDown}
      onBlur={() => !wait && keep(false)}
      onClick={(event) => event.stopPropagation()}
    />
  );
}

function DayEditor({ column, item, onDone }: { column: Column; item: Item; onDone: () => void }) {
  const list = useList();
  const day = (words(item.cells[column.id])[0] ?? "").split(":")[0] ?? "";
  const [year, month, date] = day.split("-").map(Number);
  const save = (next: string) => {
    void list.save(item, column, { date: next ? [next] : [] }, next ? [next] : undefined);
    onDone();
  };
  return (
    <Under label={column.name} onClose={onDone} plain>
      <MonthPicker t={list.t} language={list.language} value={year && month && date ? new Date(year, month - 1, date) : []} takesKeys onPick={(at) => save(written(at))}
        foot={day && <button type="button" onClick={() => save("")}>{list.t("clearValue")}</button>} />
    </Under>
  );
}

function RatingEditor({ column, item, onDone }: { column: Column; item: Item; onDone: () => void }) {
  const list = useList();
  const given = (item.cells[column.id] as number[] | undefined)?.[0] ?? 0;
  const save = (next: number) => {
    void list.save(item, column, { rating: next ? [next] : [] }, next ? [next] : undefined);
    onDone();
  };
  return (
    <Under label={column.name} onClose={onDone}>
      <div className="m-cell-stars">
        {Array.from({ length: column.options?.max ?? 5 }, (_, index) => (
          <button key={index} type="button" aria-label={String(index + 1)} aria-pressed={index < given} onClick={() => save(index + 1 === given ? 0 : index + 1)}>
            <EmojiFace name={column.options?.emoji ?? ":star:"} />
          </button>
        ))}
      </div>
    </Under>
  );
}

function FileEditor({ column, item, onDone }: { column: Column; item: Item; onDone: () => void }) {
  const list = useList();
  const { t } = list;
  const held = words(item.cells[column.id]);
  const holds = HOLDS[column.type]!;
  const field = useRef<HTMLInputElement>(null);
  const [picking, setPicking] = useState(holds === "canvas" && held.length === 0);
  const [going, setGoing] = useState(false);
  const save = (next: string[]) => list.save(item, column, { [holds]: next }, next.length > 0 ? next : undefined);
  useEffect(() => {
    if (holds === "attachment" && held.length === 0) field.current?.click();
  }, []);
  const put = async (files: File[]) => {
    setGoing(true);
    const added: string[] = [];
    for (const file of files) {
      const went = await upload(file, file.name);
      const answer = "id" in went ? await callMethod("files.completeUploadExternal", { file: list.id, files: JSON.stringify([{ id: went.id, title: file.name }]) }) : null;
      // Named by its ID where the list is kept.
      if (answer?.ok && answer.files?.[0]) added.push(answer.files[0].id);
      else broadcast({ type: "refused", why: "id" in went ? (answer && !answer.ok ? answer.error : "network") : went.why });
    }
    if (added.length > 0) await save([...held, ...added]);
    onDone();
  };
  if (picking) return <GivenPick t={t} names={list.named.users} onClose={onDone} onPick={(id) => (void save([...held.filter((one) => one !== id), id]), onDone())} />;
  return (
    <Under label={column.name} onClose={onDone}>
      <input ref={field} type="file" multiple hidden onChange={(event) => void put([...(event.target.files ?? [])])} />
      {held.map((id) => (
        <span key={id} className="m-cell-held">
          <FileMark id={id} />
          <button type="button" className="m-icon-button" aria-label={t("removeFile")} onClick={() => void save(held.filter((one) => one !== id))}><I.Close size={14} /></button>
        </span>
      ))}
      <button type="button" disabled={going} onClick={() => (holds === "canvas" ? setPicking(true) : field.current?.click())}><I.Plus size={14} /> {t(going ? "processingUpload" : holds === "canvas" ? "addCanvasCard" : "addFile")}</button>
    </Under>
  );
}
