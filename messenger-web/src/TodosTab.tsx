// The to-dos tab as a whole: whether it is on, its list in the sidebar's place
// (at a width kept in this browser), which to-do is picked and what the right
// side shows for it — a message's conversation at the message, a canvas or a
// list itself (at the day or the item it is of), a to-do of one's own words, or
// the box a new one is added in; with nothing picked the list has the whole
// width — and what its tools and clean-up do.
import { Fragment, useState, type ReactNode } from "react";

import { callMethod } from "./api";
import { broadcast } from "./liveBus";
import type { Conversation, Person } from "./Frame";
import { TodoDetail, type TodoPick } from "./TodoDetail";
import { TodoList, type Tidy } from "./Todos";
import type { GivenView } from "./useGivenFiles";
import { reminderWords, type Todo, type useTodos } from "./useTodos";
import type { Say } from "./useRail";
import type { Words } from "./words";
import { keep, useKept } from "./kept";
import { closeBeside } from "./paneKeys";
import { goIn } from "./phone";

// What draws a canvas or a list open where it is asked for (useGivenFiles.tsx).
type GivenPane = (view: GivenView, onGone: () => void, part?: string, alone?: boolean, onClose?: () => void) => ReactNode;

const WIDTH = "todos-width";
const DAY = 86400;

export function useTodosTab(o: {
  t: Words;
  language: string;
  todos: ReturnType<typeof useTodos>;
  me: Person | null;
  names: Record<string, string>;
  people: Person[];
  placeName: (channel: string) => string;
  placeOf: (channel: string) => Conversation | null;
  // The conversation open now.
  current: () => Conversation | null;
  // The conversation opened at a message, on this tab or on Home.
  goTo: (channel: string, ts: string) => void;
  goHome: (channel: string, ts: string) => void;
  /** The first message of the thread open now, whether it is another than a message's, and closing it. */
  thread: { at: () => string | undefined; elsewhere: (ts: string) => boolean; close: () => void };
  loadSaved: () => Promise<void>;
  toast: Say;
}) {
  const { t, todos } = o;
  const [on, setOn] = useState(false);
  const [pick, setPick] = useState<TodoPick>(null);
  const width = Number(useKept(WIDTH)) || 683;
  const picked = pick?.kind === "todo" ? todos.todos.find((todo) => todo.id === pick.id) : undefined;

  const complete = (todo: Todo, done: boolean) => {
    void todos.complete(todo.id, done).then((went) => went && o.toast(t(done ? "todoMarkedDone" : "todoMarkedOpen")));
  };
  const remove = (todo: Todo) => {
    if (pick?.kind === "todo" && pick.id === todo.id) setPick(null);
    // Said once it went, "해야 할 일 지워짐".
    void todos.remove(todo.id).then((went) => went && o.toast(t("todoCleared"), false, false, { erased: true }));
  };
  // The message saved first, the to-do let go only once it is: whether it
  // moved.
  const save = async (todo: Todo) => {
    if (!todo.channel || !todo.ts) return false;
    const answer = await callMethod("stars.add", { channel: todo.channel, timestamp: todo.ts });
    if (!answer.ok && answer.error !== "already_starred") {
      broadcast({ type: "refused", why: answer.error });
      return false;
    }
    const moved = await todos.remove(todo.id);
    void o.loadSaved();
    return moved;
  };
  // What the clean-up menu does, to every to-do it names — stopping at the
  // first the server refuses, which says why; the rest stay as they are.
  const tidy = async (way: Tidy) => {
    const now = Date.now() / 1000;
    const all = todos.todos;
    if (way.kind === "save") {
      for (const todo of all.filter((todo) => todo.channel && !todo.done && (way.days === null || todo.created >= now - way.days * DAY))) if (!(await save(todo))) return;
    } else if (way.kind === "complete") {
      const due = (todo: Todo) => way.overdueDays === null || (todo.due !== undefined && todo.due < now - way.overdueDays * DAY);
      for (const todo of all.filter((todo) => !todo.done && due(todo))) if (!(await todos.complete(todo.id, true))) return;
    } else if (way.kind === "clear") {
      for (const todo of all.filter((todo) => way.which === "all" || (way.which === "done") === todo.done)) if (!(await todos.remove(todo.id))) return;
    } else {
      for (const todo of all.filter((todo) => todo.gone)) if (!(await todos.remove(todo.id))) return;
    }
    if (way.kind !== "complete") setPick(null);
  };

  const pickOne = (todo: Todo) => {
    setPick({ kind: "todo", id: todo.id });
    if (!todo.channel || !todo.ts) return;
    // Its conversation stands at the message, a reply's in its thread: one open there is Home's, and comes back with it (useRail.ts).
    if (o.thread.at() === todo.ts || o.thread.elsewhere(todo.ts)) o.thread.close();
    o.goTo(todo.channel, todo.ts);
  };
  // Come back to, the picked one's conversation is beside it again, whatever
  // was opened meanwhile, another message's thread too.
  const show = () => {
    setOn(true);
    if (picked?.channel && (o.current()?.id !== picked.channel || (picked.ts && o.thread.elsewhere(picked.ts)))) pickOne(picked);
  };
  const remind = (todo: Todo, due: Date | null) =>
    void todos.update(todo.id, { due }).then((went) => went && due && o.toast(reminderWords(t, o.language, due)));
  const list = on ? (
    <TodoList
      t={t}
      language={o.language}
      todos={todos.todos}
      me={o.me?.id ?? ""}
      names={o.names}
      placeName={o.placeName}
      placeOf={o.placeOf}
      picked={pick?.kind === "todo" ? pick.id : undefined}
      onPick={pickOne}
      onAdd={() => (goIn(), setPick({ kind: "add" }))}
      onComplete={complete}
      onRemind={remind}
      onRemove={remove}
      onSave={(todo) => void save(todo)}
      onHome={(todo) => {
        if (!todo.channel || !todo.ts) return;
        setOn(false);
        o.goHome(todo.channel, todo.ts);
      }}
      onTidy={(way) => void tidy(way)}
    />
  ) : undefined;
  const close = () => closeBeside(() => setPick(null));
  // The right side, unless it is a message's conversation: a canvas or a list
  // it is of stands there itself, to be worked in.
  const page = (pane: GivenPane) => {
    const of = picked?.file;
    if (!of || of.kind === "file") return detail;
    return <Fragment key={picked.id}>{pane(`${of.kind}:${of.id}`, close, picked.record, false, close)}</Fragment>;
  };
  const detail =
    on && !(picked?.channel && picked.ts) ? (
      <TodoDetail
        t={t}
        language={o.language}
        pick={pick}
        todo={picked}
        me={o.me}
        names={o.names}
        people={o.people}
        onClose={close}
        onAdd={async (title, due) => {
          const made = await todos.add({ title }, due);
          if (made.ok) o.toast(t("todoAdded"));
          return made.ok ? null : made.why;
        }}
        onComplete={complete}
      />
    ) : undefined;
  return {
    on,
    list,
    page,
    width,
    setWidth: (next: number) => keep(WIDTH, String(next)),
    // Nothing is picked: there is nothing to show beside the list.
    alone: on && pick?.kind !== "add" && !picked,
    show,
    hide: () => setOn(false),
    close,
    pickOne,
  };
}
