// The workspace's user groups (@design-team), as Slack's usergroups.list
// writes them: read once the workspace is and as the line comes back, and
// one at a time as the live line says they changed (subteam_created,
// subteam_updated). Kept outside any component: a message's words, the box
// and the directory all read them.
import { useSyncExternalStore } from "react";

import { callMethod, list } from "./api";
import { listen } from "./liveBus";
import { meanwhile } from "./meanwhile";
import type { SubteamEvent, Usergroup as UsergroupRecord } from "./usergroupsWire.generated";
import { words } from "./words";

/** A group, with what the screens read of it (contracts/messenger-usergroups-wire.json). */
export type Usergroup = Pick<UsergroupRecord, "id" | "name" | "handle"> & Partial<UsergroupRecord>;

let groups: Record<string, Usergroup> = {};
// What is told of them while they are read whole.
const since = meanwhile<Usergroup>();
const listeners = new Set<() => void>();

function put(next: Record<string, Usergroup>) {
  groups = next;
  for (const listener of listeners) listener();
}

export async function loadUsergroups() {
  const whole = since.begin();
  const answer = await callMethod("usergroups.list", { include_users: "true", include_disabled: "true" });
  const read = list(answer, "usergroups");
  if (read) put(whole(Object.fromEntries(read.map((group) => [group.id, group]))));
  else whole();
}

/** A group a call answered with, kept without waiting for the live line. */
export function keepUsergroup(group: Usergroup) {
  since.told(group.id, group);
  put({ ...groups, [group.id]: group });
}

listen((event) => {
  if ((event.type === "subteam_created" || event.type === "subteam_updated") && event.subteam) keepUsergroup((event as unknown as SubteamEvent).subteam);
  else if (event.type === "hello") void loadUsergroups();
});

/** Every group by ID, the disabled too. */
export function useUsergroups(): Record<string, Usergroup> {
  return useSyncExternalStore(
    (listener) => {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    },
    () => groups,
  );
}

/** The groups one may call on now, by name. */
export function enabledGroups(): Usergroup[] {
  return Object.values(groups)
    .filter((group) => !group.date_delete)
    .sort((a, b) => a.name.localeCompare(b.name));
}

// Those asked for once more, called on by a message newer than what was read.
const sought = new Set<string>();

/** Asks for a group a message calls on that isn't among those read: a guest is given those called on where they are alone. */
export function seekUsergroup(id: string) {
  if (groups[id] || sought.has(id)) return;
  sought.add(id);
  void loadUsergroups();
}

/** What a group is called in a message: its handle, or the one the message kept; one the reader isn't given has neither. */
export function handleOf(id: string, kept?: string): string {
  return groups[id]?.handle ?? (kept?.replace(/^@/, "") || words()("dirGroups"));
}

/** The names a group is found by where a message calls on it: its handle, and its own. */
export const groupNames = (id: string): string[] => (groups[id] ? [groups[id]!.handle, groups[id]!.name] : []);

/** Whether a person is in a group one may call on. */
export function inGroup(id: string, user: string): boolean {
  const group = groups[id];
  return Boolean(group && !group.date_delete && group.users?.includes(user));
}
