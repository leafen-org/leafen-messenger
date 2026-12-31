// What a guest's screens offer: a guest — of some channels or of one — browses
// and joins no channel, builds no workflow, invites nobody, deletes no message
// and changes no channel's name, topic or place; a guest of many channels makes
// private channels where the workspace lets them, adds people to a private
// channel they are in and leaves one. The server refuses the rest whatever a
// screen asks (guests.go); these only keep it from being offered. A frontline
// member is kept from what is closed to them (useFrontline) the same way.
import { useContext } from "react";

import { useSignedInID } from "./kept";
import { useMyPref } from "./myPrefs";
import { PeopleContext } from "./usePeople";
import { isWithheld, useRules, useSoIn, type Where, type WorkspaceRules } from "./workspaceRules";

export type Guest = "" | "many" | "one";

/** Whether the reader is a guest: "" for a member, "many" of some channels,
 * "one" of one channel. */
export function useGuest(): Guest {
  const { users } = useContext(PeopleContext);
  const me = users[useSignedInID()];
  return me?.is_ultra_restricted ? "one" : me?.is_restricted ? "many" : "";
}

/** Whether the reader is a frontline member: they make, join and leave no channel, add and take out
 * nobody, rename and archive none, begin no huddle, write to nobody outside their channels and make
 * no workflow, canvas or list, install no app and let none act for them. The server says so in
 * their own preferences, and refuses it whatever a screen asks (frontline_limits.go). */
export function useFrontline(): boolean {
  return useMyPref("frontline") === "true";
}

/** Whether the reader builds workflows: neither a guest nor a frontline
 * member does; they run those shared with them. */
export function useMakesWorkflows(): boolean {
  return !useGuest() && !useFrontline();
}

/** Whether the reader invites anyone from outside — another organization's people, or someone new to the
 * workspace: neither a guest nor a frontline member does. */
export function useInvitesOutside(): boolean {
  return !useGuest() && !useFrontline();
}

/** Whether the reader may add people to a channel and leave it, as a guest
 * or not; a frontline member neither: the server refuses it (guests.go). */
export function mayAddAndLeave(guest: Guest, channel: { is_private?: boolean }, frontline: boolean): boolean {
  return !frontline && (guest === "" || (guest === "many" && Boolean(channel.is_private)));
}

/** What channels the reader makes in a workspace: "any" as a member, "private" as one whose kind of account makes no
 * public one any more (the account types) and as a guest of many channels where the workspace's owners
 * let them, "" as a guest otherwise and as a frontline member. */
function made({ guestPrivate, withheld }: WorkspaceRules, guest: Guest, frontline: boolean): "any" | "private" | "" {
  if (frontline) return "";
  return guest === "" ? (isWithheld(withheld, "create_public_channel") ? "private" : "any") : guest === "many" && guestPrivate ? "private" : "";
}
export function useChannelMaking(where: Where): "any" | "private" | "" {
  const guest = useGuest(), frontline = useFrontline();
  return made(useRules(where), guest, frontline);
}

/** Whether the reader makes channels in one of their workspaces, by its ID, or in any, said of none: a channel is offered
 * to be made where there is one, and which is picked as it is. */
export function useMakesChannels(): (place?: string) => boolean {
  const guest = useGuest(), frontline = useFrontline();
  return useSoIn((rules) => made(rules, guest, frontline) !== "");
}
