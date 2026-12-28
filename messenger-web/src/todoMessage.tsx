// The message a to-do is of, the same wherever the to-dos are listed (their
// tab, the rail's look into it): whose it is, with the face it has where it
// was said, where that is, and whether it can be found at all.
import { useEffect, type ReactNode } from "react";

import { AlikePlace, AT, ChannelWordsOf } from "./channelMark";
import type { Conversation } from "./Frame";
import { useCovered } from "./hidePeople";
import { broadcast } from "./liveBus";
import { noted } from "./namesSaid";
import { writerName, writerUnder } from "./raw";
import { MESSENGER } from "./ui";
import type { Todo } from "./useTodos";
import type { Words } from "./words";
import { WriterFace } from "./WriterFace";

/** Why a to-do's message can't be shown: its writer is hidden, or the reader
 * no longer reads its conversation ("lost"); it was deleted ("gone"); "" where
 * it can, and for a to-do of no message. */
export function useTodoLost(me: string): (todo: Todo) => "" | "lost" | "gone" {
  const covered = useCovered(me);
  return (todo) => (!todo.channel ? "" : todo.unreachable || covered(todo.writer) ? "lost" : todo.gone ? "gone" : "");
}

// Who wrote it, as its conversation names them.
const wrote = (todo: Todo) => ({ user: todo.writer, username: todo.under?.name, icons: todo.under?.icons });

/** Has whoever wrote some to-dos' messages and isn't known yet asked about,
 * never named by their ID. */
export function useWritersMet(todos: Todo[], names: Record<string, string>): void {
  const strangers = todos.flatMap(({ writer }) => (writer?.startsWith("U") && writer !== MESSENGER && !names[writer] ? [writer] : [])).join(" ");
  useEffect(() => {
    if (strangers) broadcast({ type: "meet_people", users: strangers.split(" ") });
  }, [strangers]);
}

/** Whose a to-do is: its message's writer, the reader for one of their own words. */
export function todoWriter(todo: Todo, me: string, names: Record<string, string>): { id?: string; name: string; mine: boolean } {
  const id = todo.channel ? todo.writer : me;
  return { id, name: todo.channel ? writerName(wrote(todo), names) : (names[me] ?? ""), mine: id === me };
}

export function TodoFace({ todo, me, names, size }: { todo: Todo; me: string; names: Record<string, string>; size: number }) {
  const { id, name } = todoWriter(todo, me, names);
  return <WriterFace under={todo.channel ? writerUnder(wrote(todo)) : undefined} name={name} id={id} size={size} />;
}

/** Their name as the to-do's row says it, the reader's marked as theirs. */
export function todoWriterSaid(t: Words, todo: Todo, me: string, names: Record<string, string>): string {
  const { name, mine } = todoWriter(todo, me, names);
  return mine ? noted(name, t("you")) : name;
}

type Placed = { t: Words; todo: Todo; me: string; placeOf: (id: string) => Conversation | null; placeName: (id: string) => string };

/** Whether it was said to people, in no channel. */
export const talked = ({ todo, placeOf }: Pick<Placed, "todo" | "placeOf">) => ["dm", "group"].includes(placeOf(todo.channel ?? "")?.kind ?? "");

/** Where it was said: a channel by its mark and name, a group by its name, a
 * direct message as one — with whom, where the reader wrote it. mark is what
 * stands before a public channel's name. */
export function TodoPlace({ t, todo, me, placeOf, placeName, mark = "#" }: Placed & { mark?: string }): ReactNode {
  const channel = todo.channel ?? "", place = placeOf(channel), name = placeName(channel);
  if (place?.kind === "group") return name;
  if (place?.kind === "dm") return todo.writer === me && place.person.id !== me ? t("dmWith", { name }) : t("directMessage");
  return <><ChannelWordsOf id={channel} said={`${mark}${AT}`} name={name} size={12} /><AlikePlace id={channel} /></>;
}
