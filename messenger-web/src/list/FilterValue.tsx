// What a filter of a view takes by a field — one of a few, a day or a run of
// them that goes on with the calendar, a word typed — and how its chip says it.
import { useState, type ReactNode } from "react";

import { MonthPicker } from "../Calendar";
import * as I from "../icons";
import { ListPick } from "../ListPick";
import { Namesake } from "../Namesake";
import { listed } from "../namesSaid";
import { calledBy } from "../peopleNames";
import { emojiOf } from "../Presence";
import { Avatar } from "../ui";
import type { Word } from "../words";
import { ChoiceChip, useList } from "./Cell";
import { BY_DAY, dayWords, RELATIVE, written } from "./days";
import { AMONG, HOLDS, holdsDays, operatorsOf, VIEWER, type Column, type Filter } from "./model";
import "./pick.css";

type Here = ReturnType<typeof useList>;

type Taken = { id: string; name: string; show?: ReactNode };

/** What a filter by a column picks from, those named first found by what is typed; null where it is typed. */
function takes(list: Here, column: Column, typed = ""): Taken[] | null {
  const { t } = list;
  const holds = HOLDS[column.type];
  const found = (all: Taken[]) => all.filter((one) => calledBy(one, typed));
  if (holds === "select") return found((column.options?.choices ?? []).map((choice) => ({ id: choice.value, name: choice.label, show: <ChoiceChip choice={choice} /> })));
  if (holds === "channel") return found(list.channels.map((channel) => ({ id: channel.id, name: channel.name })));
  if (holds !== "user" && !column.type.endsWith("_by")) return null;
  // Whoever looks, then the people in the list; the others once they are looked for.
  const viewer = { id: VIEWER, name: t("viewerWord") };
  const people = list.people.filter((one) => list.seen.includes(one.id) || (typed && !one.apart));
  const offered = people.map(({ id, name }) => ({ id, name, show: <><Avatar name={name} size={20} id={id} /> <span>{name} <Namesake id={id} /></span></> }));
  return [...(viewer.name.toLowerCase().includes(typed) ? [viewer] : []), ...found(offered)];
}

/** What a value a filter takes is called. */
function calledOf(list: Here, column: Column, value: string): string {
  if (value === VIEWER) return list.t("viewerWord");
  if (HOLDS[column.type] === "checkbox") return list.t(value === "true" ? "checkedWord" : "uncheckedWord");
  if (HOLDS[column.type] === "user" || column.type.endsWith("_by")) return list.named.users[value] ?? value;
  return takes(list, column)?.find((one) => one.id === value)?.name ?? value;
}

// A day is before another or after it, not less or more.
const operatorWord = (column: Column, operator: string) => {
  if (holdsDays(column) && BY_DAY.includes(operator)) return `opDay_${operator}` as Word;
  // Of some of a few, an item has one of them or none.
  if (operatorsOf(column) === AMONG && operator === "is") return "op_contains";
  if (operatorsOf(column) === AMONG && operator === "is_not") return "op_not_contains";
  return `op_${operator}` as Word;
};

const DAYS_SAID: Record<string, Word> = { is_not: "filterDayNot", less: "filterDayBefore", greater: "filterDayAfter" };

/** A filter as its chip says it: "단계: 잠재 고객", "기한: 이번 주", what it does said where it isn't taking what it names. */
export function filterWords(list: Here, column: Column, filter: Filter): string {
  const how = list.t(operatorWord(column, filter.operator));
  if (filter.operator.endsWith("empty")) return `${column.name}: ${how}`;
  if (!filter.values?.length) return column.name;
  if (holdsDays(column) && BY_DAY.includes(filter.operator)) {
    const word = filter.values[0]!, relative = RELATIVE[word];
    const day = relative ? list.t(relative.word) : dayWords(list.language, word, column.options?.date_format);
    const said = DAYS_SAID[filter.operator];
    return `${column.name}: ${said ? list.t(said, { day }) : day}`;
  }
  const mark = HOLDS[column.type] === "rating" ? emojiOf(column.options?.emoji ?? ":star:") : "";
  const said = listed(filter.values.map((value) => (mark && mark.repeat(Number(value) || 0)) || calledOf(list, column, value)));
  return `${column.name}: ${["is", "contains"].includes(filter.operator) ? "" : `${how} `}${said}`;
}

/** What a filter asks of its field, and of what. */
export function FilterAsks({ column, filter, onChange }: { column: Column; filter: Filter; onChange: (next: Partial<Filter>) => void }) {
  const list = useList();
  const { t } = list;
  const values = filter.values ?? [], word = values[0] ?? "";
  const days = holdsDays(column) && BY_DAY.includes(filter.operator);
  // A day picked in the month rather than one that goes on with the calendar.
  const [picking, setPicking] = useState<boolean>(word !== "" && !RELATIVE[word]);
  const [year, month, date] = word.split("-").map(Number);
  const set = (value: string) => onChange({ values: value ? [value] : [] });
  const holds = HOLDS[column.type];
  const picks = takes(list, column) !== null;
  return (
    <div className="m-list-filter-asks">
      <div className="m-view-line">
        <ListPick value={filter.operator} aria-label={t("operatorWord")} onChange={(event) => onChange({ operator: event.target.value })}>
          {/* One a caller of the Web API gave, which this field isn't asked here, says itself. */}
          {[...new Set([...operatorsOf(column), filter.operator])].map((operator) => <option key={operator} value={operator}>{t(operatorWord(column, operator))}</option>)}
        </ListPick>
        {filter.operator.endsWith("empty") ? null : days ? (
          <ListPick value={picking ? "day" : word} aria-label={t("valueWord")} onChange={(event) => {
            const on = event.target.value === "day";
            setPicking(on);
            set(on ? "" : event.target.value);
          }}>
            <option value="">{t("pickValue")}</option>
            {Object.entries(RELATIVE).map(([name, { word: called }]) => <option key={name} value={name}>{t(called)}</option>)}
            <option value="day">{t("filterDayPick")}</option>
          </ListPick>
        ) : picks ? null : holds === "checkbox" ? (
          <ListPick value={word} aria-label={t("valueWord")} onChange={(event) => set(event.target.value)}>
            <option value="">{t("pickValue")}</option>
            {["true", "false"].map((one) => <option key={one} value={one}>{calledOf(list, column, one)}</option>)}
          </ListPick>
        ) : (
          <input type={holds === "number" || holds === "rating" ? "number" : "text"} value={word} aria-label={t("valueWord")} placeholder={t("valueWord")} onChange={(event) => set(event.target.value)} />
        )}
      </div>
      {picks && !filter.operator.endsWith("empty") && <FilterPicks column={column} values={values} onValues={(next) => onChange({ values: next })} />}
      {days && picking && <MonthPicker t={t} language={list.language} value={year && month && date ? new Date(year, month - 1, date) : []} onPick={(day) => set(written(day))} />}
    </div>
  );
}

/** Some of a few, each with its box: found by what is typed over them, those the filter has first. */
function FilterPicks({ column, values, onValues }: { column: Column; values: string[]; onValues: (values: string[]) => void }) {
  const list = useList();
  const { t } = list;
  const [find, setFind] = useState("");
  // Those it had as its window opened stand first, and stay where they are as others are taken.
  const [had] = useState(values);
  const typed = find.trim().toLowerCase();
  const some = takes(list, column, typed) ?? [];
  const lost = typed ? [] : had.filter((one) => !some.some(({ id }) => id === one)).map((id): Taken => ({ id, name: calledOf(list, column, id) }));
  const shown = [...lost, ...some.filter(({ id }) => had.includes(id)), ...some.filter(({ id }) => !had.includes(id))];
  return (
    <div className="m-filter-picks">
      <label className="m-dms-find">
        <I.Search size={14} />
        <input autoFocus value={find} placeholder={t("search")} aria-label={t("search")} onChange={(event) => setFind(event.target.value)} />
      </label>
      <div className="m-cell-choices" role="group" aria-label={t("valueWord")}>
        {shown.map((one) => (
          <label key={one.id} className="m-filter-pick">
            <input type="checkbox" checked={values.includes(one.id)} onChange={(event) => onValues(event.target.checked ? [...values, one.id] : values.filter((id) => id !== one.id))} />
            {one.show ?? <span>{one.name}</span>}
          </label>
        ))}
        {shown.length === 0 && <p className="m-menu-note">{t("nothingFound")}</p>}
      </div>
    </div>
  );
}
