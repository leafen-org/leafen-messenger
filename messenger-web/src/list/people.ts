// The people a list offers — for a cell, a field's default, a filter —: the
// reader first, then the workspace's own by name; those of another
// organization only once they are looked for. None who has left, and none
// known by an ID alone; an app's or a workflow's bot is no one to pick, and
// is told only where a list names it already.
import { useContext, useMemo } from "react";

import { inNameOrder } from "../nameOrder";
import { calledBy } from "../peopleNames";
import { PeopleContext } from "../usePeople";
import { valueOf, words, type Column, type Item } from "./model";

export type ListPerson = { id: string; name: string; apart: boolean; bot: boolean };

export function useListPeople(names: Record<string, string>, me: string, language: string): ListPerson[] {
  const { users } = useContext(PeopleContext);
  return useMemo(() => {
    const all = inNameOrder(names, language)
      .filter(([id, name]) => name !== id && users[id] && !users[id]!.deleted)
      .map(([id, name]) => ({ id, name, apart: Boolean(users[id]!.is_bot || users[id]!.is_external), bot: Boolean(users[id]!.is_bot) }));
    const place = (one: ListPerson) => (one.id === me ? 0 : one.apart ? 2 : 1);
    return all.sort((a, b) => place(a) - place(b));
  }, [names, users, me, language]);
}

/** Those what is typed (in lower case) finds; before anything is, the workspace's own and whoever is in the cell. */
export const peopleFound = (people: ListPerson[], typed: string, held: string[]) =>
  toPick(people, held).filter((one) => (typed ? calledBy(one, typed) : !one.apart || held.includes(one.id)));

/** The people among them, and a bot only where it is held. */
export const toPick = (people: ListPerson[], held: string[]) => people.filter((one) => !one.bot || held.includes(one.id));

/** Whether a column says who: people put in it, or who made or changed the item. */
export const saysWho = (column: Column) => column.type.endsWith("user") || column.type.endsWith("assignee") || column.type.endsWith("_by");

/** Everyone some items name. */
export function peopleIn(items: Item[], columns: Column[]): string[] {
  const who = columns.filter(saysWho);
  return [...new Set(items.flatMap((item) => who.flatMap((column) => words(valueOf(column, item)))))];
}
