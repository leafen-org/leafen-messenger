// The canvases and lists a message links to, a card under it: what it is above,
// which folds it away, then its mark, its name and how it begins — a canvas's
// first words, a list's first items. Pressed, it opens here. A workflow's link
// has its card to start it by, a shared section's the one that adds it. One deleted says so; one the reader may not open has no card.
import { useContext, useState } from "react";

import { CanvasBegins } from "./CanvasBegins";
import { useGivenCard, wasDeleted, type GivenCard, type GivenLink } from "./givenLinks";
import { GivenFace } from "./GivenFace";
import * as I from "./icons";
import { KitPlaceContext } from "./kit/screen";
import { dayWords } from "./list/days";
import { columnsOf, HOLDS, textOf, worded } from "./list/model";
import { broadcast } from "./liveBus";
import { ScreenBoundary } from "./ScreenBoundary";
import { SharedSectionCard } from "./SharedSectionCard";
import type { Words } from "./words";
import { StartsOn, startsItself } from "./workflow/StartsOn";
import { WorkflowMark } from "./workflow/WorkflowMark";

type Shown = { t: Words; language: string; names: Record<string, string>; me: string };

function ListBegins({ t, language, card, names }: Shown & { card: Extract<GivenCard, { items: unknown }> }) {
  const columns = columnsOf(card.views[0] ?? ({} as never), card.columns, card.tasks).slice(0, 3).map((column) => worded(t, column));
  const completed = card.tasks ? card.columns.find((column) => column.type === "todo_completed") : undefined;
  const rest = card.count - card.items.length;
  const table = (
    <table className="m-given-list" style={{ gridTemplateColumns: columns.map((_, at) => `minmax(${at === 0 ? 88 : 48}px, auto)`).join(" ") }}>
      <thead>
        <tr>{columns.map((column) => <th key={column.id}>{column.name}</th>)}</tr>
      </thead>
      <tbody>
        {card.items.map((item) => (
          <tr key={item.id} data-done={completed && item.cells[completed.id] !== undefined ? "" : undefined}>
            {columns.map((column, at) => {
              const said = textOf(column, item, { users: names, channels: () => undefined });
              // A day, or the first and last of several, as the list itself shows it.
              const words = HOLDS[column.type] === "date" ? dayWords(language, said, column.options?.date_format) : said;
              return <td key={column.id} className={at === 0 && !words ? "m-dim" : undefined}>{words || (at === 0 ? t("untitledItem") : "")}</td>;
            })}
          </tr>
        ))}
      </tbody>
    </table>
  );
  return <>{table}{rest > 0 && <p className="m-given-rest">{t("moreItems", { count: rest })}</p>}</>;
}

/** How a canvas or a list begins, null for one with nothing in it yet. */
export function GivenBegins({ id, card, channelName, ...shown }: Shown & { id: string; card: GivenCard; channelName: (id: string) => string | undefined }) {
  if ("items" in card) return card.items.length > 0 ? <ListBegins {...shown} card={card} /> : null;
  if ("begins" in card) return card.begins.trim() ? <CanvasBegins {...shown} id={id} html={card.begins} channelName={channelName} /> : null;
  return null;
}

// One read as it is now: what can't be drawn of it is, once it has changed.
function Card(props: Shown & { one: GivenLink }) {
  const card = useGivenCard(props.one);
  if (card === null && wasDeleted(props.one))
    return <div className="m-given-card"><p className="m-given-box m-given-gone"><I.Trash size={18} /> {props.t(props.one.kind === "list" ? "listDeleted" : "canvasDeleted")}</p></div>;
  return card ? <ScreenBoundary t={props.t} card of={card}><CardOf {...props} card={card} /></ScreenBoundary> : null;
}

function CardOf(props: Shown & { one: GivenLink; card: GivenCard }) {
  const { t, one, card } = props;
  const channels = useContext(KitPlaceContext)?.channels;
  const [open, setOpen] = useState(true);
  if ("workflow" in card) {
    return (
      <div className="m-given-card m-wf-shown m-wf-given">
        <WorkflowMark workflow={card} size={36} />
        <span><strong>{card.title}</strong><small><StartsOn t={t} trigger={card.trigger} then={card.description} /></small></span>
        {!startsItself(card.trigger) && (
          <button type="button" className="m-green m-small" onClick={() => broadcast({ type: "start_workflow", title: card.title, ...(card.origin ? { link: card.link, origin: card.origin } : { workflow: card.workflow }) })}>
            <I.Play size={12} /> {t("wfStart")}
          </button>
        )}
      </div>
    );
  }
  const word = t(one.kind === "list" ? "listWord" : "canvas");
  const go = () => broadcast(one.kind === "list" ? { type: "open_list", file: one.id, item: one.part } : { type: "open_canvas", file: one.id });
  const filled = "items" in card ? card.items.length > 0 : card.begins.trim() !== "";
  return (
    <div className="m-given-card">
      <button type="button" className="m-files-fold" aria-expanded={open} onClick={() => setOpen(!open)}>{word} <I.Caret size={10} /></button>
      {open && (
        <div className={`m-given-box${filled && "begins" in card ? " m-given-wide" : ""}`}>
          <button type="button" className="m-given-card-head" onClick={go}>
            <GivenFace kind={one.kind === "list" ? "list" : "canvas"} />
            <span><strong>{card.title || t("untitled")}</strong><small>{word}</small></span>
          </button>
          {filled && (
            <div className="m-given-begins" data-list={"items" in card ? "" : undefined} onClick={(event) => !(event.target as HTMLElement).closest("a, button") && go()}>
              <GivenBegins {...props} id={one.id} channelName={(id) => channels?.find((channel) => channel.id === id)?.name} />
            </div>
          )}
        </div>
      )}
    </div>
  );
}

export function GivenCards({ given, ...shown }: Shown & { given: GivenLink[] }) {
  return <>{given.map((one) => one.kind === "section" ? <SharedSectionCard key={one.id} t={shown.t} id={one.id} /> : <Card key={one.id} {...shown} one={one} />)}</>;
}
