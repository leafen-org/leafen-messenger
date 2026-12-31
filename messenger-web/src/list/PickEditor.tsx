// A cell of choices, people or channels being changed: what is typed in the
// cell itself finds among them, in a list under it that says which are in it,
// Enter taking the one lit; and all of them taken out at once.
import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";

import { fieldEnter, imeComposing } from "@leafen/shared-web/fieldKeyBoundary";
import { isNamedSo } from "@leafen/shared-web/soNamed";
import * as I from "../icons";
import { Namesake } from "../Namesake";
import { AT, ChannelWordsOf } from "../channelMark";
import { calledBy, soCalledFirst } from "../peopleNames";
import { Avatar } from "../ui";
import { Under } from "../Under";
import { ChoiceChip, useList } from "./Cell";
import { HOLDS, many, words, type Column, type Item } from "./model";
import { peopleFound } from "./people";
import { useWaiting, type Waiting } from "./waitingField";
import "./pick.css";

// The most listed at once: past them, typing finds.
const MOST = 50;

export function PickEditor({ column, item, start, wait, onDone }: { column: Column; item: Item; start?: string; wait?: Waiting; onDone: () => void }) {
  const list = useList();
  const { t } = list;
  const holds = HOLDS[column.type]!;
  const field = useRef<HTMLInputElement>(null);
  useWaiting(field, wait);
  const [find, setFind] = useState(start?.trimStart() ?? "");
  const [at, setAt] = useState(0);
  const picked = words(item.cells[column.id]);
  const wanted = find.trim().toLowerCase();
  const all: { id: string; name: string; show: ReactNode }[] =
    wait ? [] : holds === "select"
      ? (column.options?.choices ?? []).map((choice) => ({ id: choice.value, name: choice.label, show: <ChoiceChip choice={choice} /> }))
      : holds === "user"
        ? peopleFound(list.people, wanted, picked).map(({ id, name }) => ({
          id,
          name,
          show: <><Avatar name={name} size={20} id={id} /> <span>{id === list.me ? t("meMark", { name }) : name} <Namesake id={id} /></span></>,
        }))
        : list.channels.map(({ id, name }) => ({ id, name, show: <ChannelWordsOf id={id} said={`# ${AT}`} name={name} /> }));
  // The people it had as it was opened stand by the reader, and stay there as others are taken.
  const [had] = useState(picked);
  const place = (id: string) => (id === list.me ? 0 : had.includes(id) ? 1 : 2);
  if (holds === "user" && !wanted) all.sort((a, b) => place(a.id) - place(b.id));
  const found = soCalledFirst(all.filter((one) => calledBy(one, wanted)), find).slice(0, MOST);
  // Of the people offered, who can't open the list is said by their names.
  // Asked whether to share the list with one, the picking is over.
  useEffect(() => void (list.asking && !wait && onDone()), [list.asking]);
  const offered = holds === "user" ? found.map((one) => one.id).join(",") : "";
  useEffect(() => void (offered && list.lacking.ask(offered.split(","))), [offered, list.lacking.ask]);
  const fresh = holds === "select" && list.writes && wanted !== "" && !all.some((one) => isNamedSo(one.name, find));
  const save = (next: string[]) => void list.save(item, column, { [holds]: next }, next.length > 0 ? next : undefined);
  const take = (id: string) => {
    const has = picked.includes(id);
    save(many(column) ? (has ? picked.filter((one) => one !== id) : [...picked, id]) : has ? [] : [id]);
    setFind("");
    if (!many(column)) onDone();
  };
  const add = async () => {
    const choice = await list.addChoice(column, find.trim());
    if (choice) take(choice.value);
  };
  const onKeyDown = (event: KeyboardEvent) => {
    if (wait) return;
    event.stopPropagation();
    if (imeComposing(event)) return;
    if (event.key === "Escape") onDone();
    else if (event.key === "ArrowDown") setAt((now) => Math.min(now + 1, found.length - (fresh ? 0 : 1)));
    else if (event.key === "ArrowUp") setAt((now) => Math.max(now - 1, 0));
    else if (fieldEnter(event)) {
      if (found[at]) take(found[at]!.id);
      else if (fresh) void add();
    } else return;
    event.preventDefault();
  };
  const enter = <kbd>{t("enterKey")}</kbd>;
  return (
    <>
      <input
        ref={field}
        autoFocus={!wait}
        className="m-cell-box m-cell-find"
        data-waiting={wait ? "" : undefined}
        value={find}
        aria-label={column.name}
        placeholder={t(holds === "select" ? "findOrAddChoice" : holds === "user" ? "findPeople" : "findChannels")}
        onChange={(event) => (setFind(event.target.value), setAt(0), wait?.typed())}
        onClick={(event) => event.stopPropagation()}
        onKeyDown={onKeyDown}
      />
      {!wait && <Under label={column.name} className="m-cell-pick" onClose={onDone}>
        <div className="m-cell-choices" role="listbox" aria-multiselectable={many(column)}>
          {found.map((one, index) => (
            <button key={one.id} type="button" role="option" aria-selected={picked.includes(one.id)} data-at={index === at ? "" : undefined} onMouseMove={() => setAt(index)} onClick={() => take(one.id)}>
              {one.show}
              {holds === "user" && list.lacking.of(one.id) && <small className="m-cell-lacking">{t("notInList")}</small>}
              <span className="m-pick-end">{picked.includes(one.id) && <I.Check size={14} />}{index === at && enter}</span>
            </button>
          ))}
          {fresh && (
            <button type="button" role="option" aria-selected="false" data-at={at === found.length ? "" : undefined} onClick={() => void add()}>
              <I.Plus size={14} /> <span>{t("addChoiceNamed", { name: find.trim() })}</span>{at === found.length && <span className="m-pick-end">{enter}</span>}
            </button>
          )}
          {found.length === 0 && !fresh && <p className="m-menu-note">{t("nothingFound")}</p>}
        </div>
        {picked.length > 0 && <button type="button" className="m-pick-clear" onClick={() => (save([]), onDone())}>{t("clearPicked")}</button>}
      </Under>}
    </>
  );
}
