// A list's versions, "버전 내역 보기": the list as it stood at the one chosen,
// in its own place, every item of it, what that version changed marked; beside
// it each day's edits, with who made them and when; and under it whose version
// is shown, with putting it back — which says first what goes with it.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useEffect, useMemo, useRef, useState } from "react";

import { act, sayDone } from "../act";
import { callMethod, cursorOf } from "../api";
import { Confirm } from "../Confirm";
import { clearOfCard } from "../earlyCard";
import { ReadFailed } from "../FailedLine";
import * as I from "../icons";
import type { FileVersion, ListVersionAnswer } from "../listsWire.generated";
import { listed, noted } from "../namesSaid";
import { useSideUnder } from "../canvas/sideUnder";
import { ReadEnd } from "../ReadEnd";
import { useRead } from "../useRead";
import { useEscCloses, VersionDays, versionWhen, type Entry } from "../VersionDays";
import { CellView, useList } from "./Cell";
import { DoneMark } from "./LineParts";
import { useLineWindow } from "./lineWindow";
import { columnsOf, widthOf, worded, type Column, type Item, type View } from "./model";
import "../canvas/canvasSide.css";
import "./versions.css";

// A line 48 high, as the list's own.
const LINE = 48;

/** The items of a version in their order, each followed by those that stand in it. */
function nested(items: Item[]): Item[] {
  const under = new Map<string, Item[]>();
  for (const item of items) if (item.parent_record_id) under.set(item.parent_record_id, [...(under.get(item.parent_record_id) ?? []), item]);
  return items.filter((item) => !item.parent_record_id).flatMap((item) => [item, ...(under.get(item.id) ?? [])]);
}

const held = (item: Item | undefined, column: string) => JSON.stringify(item?.cells[column] ?? null);

/** The list as it stood, to read; before is how it stood at the version before, null for the first. */
function Past({ shown, before, view }: { shown: ListVersionAnswer; before: ListVersionAnswer | null; view: string }) {
  const list = useList();
  const { t } = list;
  const look = shown.views.find((one) => one.id === view) ?? shown.views[0] ?? ({ columns: [] } as unknown as View);
  const columns = columnsOf(look, shown.schema, shown.todo_mode).map((column) => worded(t, column));
  const done = shown.todo_mode ? shown.schema.find((column) => column.type === "todo_completed") : undefined;
  const items = useMemo(() => nested(shown.items), [shown]);
  const was = useMemo(() => new Map((before?.items ?? []).map((item) => [item.id, item])), [before]);
  const changed = (item: Item, column: string) => Boolean(before) && held(item, column) !== held(was.get(item.id), column);
  const told = (column: Column) => Boolean(before) && JSON.stringify(before!.schema.find((one) => one.id === column.id) ?? null) !== JSON.stringify(shown.schema.find((one) => one.id === column.id));
  // Only the lines in sight are drawn, however long the list was.
  const box = useRef<HTMLDivElement>(null);
  const sight = useLineWindow(box, items.map((item) => item.id), LINE, false);
  const widths = new Map((look.columns ?? []).map((column) => [column.id, column.width]));
  const grid = { gridTemplateColumns: columns.map((column) => `${widths.get(column.id) ?? widthOf(column)}px`).join(" ") };
  return (
    <div ref={box} className="m-list-table m-list-past-table" role="grid" aria-label={shown.title || t("untitledList")} aria-rowcount={items.length} aria-readonly="true">
      <div className="m-list-line m-list-heads" role="row" style={grid}>
        {columns.map((column) => (
          <div key={column.id} role="columnheader" className="m-list-head" data-changed={told(column) ? "" : undefined}><span className="m-list-past-head">{column.name}</span></div>
        ))}
      </div>
      <div style={{ height: sight.above }} />
      {items.slice(sight.first, sight.last).map((item) => {
        const marked = Boolean(done && item.cells[done.id] !== undefined);
        return (
          <div key={item.id} data-line={item.id} role="row" className="m-list-line" style={grid} data-done={marked ? "" : undefined}>
            {columns.map((column) => {
              const name = column.is_primary_column;
              return (
                <div key={column.id} role="gridcell" className={`m-cell${name ? " m-cell-name" : ""}`} data-under={name && item.parent_record_id ? "" : undefined}
                  data-changed={changed(item, column.id) || (name && done && changed(item, done.id)) ? "" : undefined}>
                  {name && done && <DoneMark t={t} on={marked} />}
                  <span className="m-cell-value">
                    {name && item.cells[column.id] === undefined ? <span className="m-cell-blank">{t("untitledItem")}</span> : <CellView column={column} item={item} />}
                  </span>
                </div>
              );
            })}
          </div>
        );
      })}
      <div style={{ height: sight.below }} />
    </div>
  );
}

export function ListVersions(props: { id: string; view: string; now: { items: Item[]; columns: Column[] }; onClose: () => void }) {
  const list = useList();
  const { t, language } = list;
  const names = list.named.users;
  const read = useRead<FileVersion>(props.id, async (cursor) => {
    const answer = await callMethod("slackLists.versions.list", { list_id: props.id, ...(cursor ? { cursor } : {}) });
    return answer.ok ? { items: answer.versions ?? [], next: cursorOf(answer) } : { why: answer.error };
  });
  const entries = useMemo(() => read.items.map((one): Entry => ({ key: `v${one.version}`, version: one.version, user: one.user ?? "", at: new Date(one.edited * 1000), said: false })), [read.items]);
  const [chosen, setChosen] = useState("");
  const entry = entries.find((one) => one.key === chosen) ?? entries[0];
  const at = entry?.version;
  // The one kept before it, not always the number before: of those long ago only some are kept.
  const last = entry && (entries[entries.indexOf(entry) + 1]?.version ?? entry.version - 1);
  const [shown, setShown] = useState<{ version: number; state: ListVersionAnswer; before: ListVersionAnswer | null } | null>(null);
  const [why, setWhy] = useState("");
  const [turn, setTurn] = useState(0);
  const [asking, setAsking] = useState(false);
  useEscCloses(props.onClose);
  // Those read, as each is shown and then what the next is marked against.
  const kept = useRef(new Map<number, ListVersionAnswer>());
  const stateOf = async (version: number) => {
    const known = kept.current.get(version);
    if (known) return { ok: true as const, state: known };
    const answer = await callMethod("slackLists.versions.get", { list_id: props.id, version: String(version) });
    if (!answer.ok) return { ok: false as const, error: answer.error };
    // The newest goes on changing with the list.
    if (version !== entries[0]?.version) kept.current.set(version, answer);
    return { ok: true as const, state: answer as ListVersionAnswer };
  };
  useEffect(() => {
    if (at === undefined) return;
    let alive = true;
    setWhy("");
    void Promise.all([stateOf(at), last ? stateOf(last) : null]).then(([state, before]) => {
      if (!alive) return;
      if (!state.ok) return setWhy(state.error);
      // The oldest kept has none before it, and marks nothing.
      setShown({ version: at, state: state.state, before: before?.ok ? before.state : null });
    });
    return () => {
      alive = false;
    };
  }, [at, last, props.id, turn]);
  const whose = entry && { name: names[entry.user] ?? "", when: versionWhen(t, language, entry.at) };
  // The newest is how it stands now: nothing to put back.
  const past = at !== undefined && at !== read.items[0]?.version && shown?.version === at;
  // What putting it back takes out of the list as it stands: the fields it has
  // since, and the cells that hold something it had nothing in.
  const goes = () => {
    if (!shown) return "";
    const fields = props.now.columns.filter((column) => !shown.state.schema.some((one) => one.id === column.id));
    const then = new Map(shown.state.items.map((item) => [item.id, item]));
    const cells = props.now.items.reduce((sum, item) => sum + props.now.columns.filter((column) => item.cells[column.id] !== undefined && then.get(item.id)?.cells[column.id] === undefined).length, 0);
    const parts = [fields.length > 0 && t("restoreFields", { count: fields.length, names: listed(fields.map((column) => column.name)) }), cells > 0 && t("restoreCells", { count: cells })].filter(Boolean);
    return parts.join(" · ");
  };
  const removed = asking ? goes() : "", under = useSideUnder();
  return (
    <div className="m-canvas-with m-list-past" {...under}>
      <div className="m-list-past-main">
        <h1 className="m-list-past-title">{shown?.state.title || t("untitledList")}</h1>
        <div className="m-list-past-body" aria-busy={!why && at !== undefined && shown?.version !== at}>
          {why ? <ReadFailed t={t} why={why} words={t("listFailed")} onRetry={() => setTurn((n) => n + 1)} /> : shown && <Past key={shown.version} shown={shown.state} before={shown.before} view={props.view} />}
        </div>
        {whose && (
          <div className="m-canvas-whose" ref={clearOfCard}>
            <p>{sentencePlaces({ version: <strong>{noted(whose.name, whose.when)}</strong> }, (at) => t("versionShown", at))}</p>
            {past && list.writes && <button type="button" className="m-green" onClick={() => setAsking(true)}>{t("restoreVersion")}</button>}
          </div>
        )}
      </div>
      <aside className="m-canvas-side" aria-label={t("versionHistory")}>
        <div className="m-canvas-side-head">
          <h2>{t("versionHistory")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-canvas-side-body">
          <VersionDays {...{ t, language, names, entries }} shown={entry} onChoose={setChosen} />
          <ReadEnd t={t} read={read} words={t("versionsFailed")} />
          {read.known && read.items.length === 0 && <p className="m-empty">{t("noVersions")}</p>}
        </div>
      </aside>
      {asking && whose && (
        <Confirm t={t} title={t("restoreVersionAsk")} yes={t("restoreVersion")} onClose={() => setAsking(false)}
          onYes={() => (setAsking(false), void act("slackLists.versions.restore", { list_id: props.id, version: String(at) }).then((went) => went && (sayDone(t("listRestored")), props.onClose())))}>
          <p><strong>{whose.when}</strong>{removed && <><br />{t("restoreRemoves", { what: removed })}</>}</p>
          <p>{t("restoreKept")}</p>
        </Confirm>
      )}
    </div>
  );
}
