// What is done to the workspace's people — one renamed, deactivated, come, or
// only invited and there no more — kept while any of them is being read, so an
// answer that was written before doesn't undo it (meanwhile.ts): everyone
// (workspace.ts, usePeople.tsx), and those read by their IDs (readPeople.ts,
// useChannelRefresh.ts). Their names, who has left and how a mention calls
// them are all told of the same list, so none of them goes back alone.
import type { InviteesGone } from "./invitees";
import { redone } from "./meanwhile";
import type { UserObject } from "./usersWire.generated";

export const peopleChanges = redone<UserObject[]>();

/** Some people as they are now, among those there are. */
export const withPeople = (them: UserObject[]) => (now: UserObject[]): UserObject[] => {
  const byID = new Map(them.map((one) => [one.id, one]));
  const kept = now.map((one) => byID.get(one.id) ?? one);
  now.forEach((one) => byID.delete(one.id));
  return byID.size > 0 ? [...kept, ...byID.values()] : kept;
};

/** The invited who are there no more: not among the people as who they invited
 * came, and one who left as their invitation was taken back. */
export const withoutInvited = (gone: InviteesGone) => (now: UserObject[]): UserObject[] =>
  gone.came ? now.filter((one) => !gone.ids.includes(one.id))
    : now.map((one) => (gone.ids.includes(one.id) ? { ...one, deleted: true, is_invited_user: undefined } : one));
