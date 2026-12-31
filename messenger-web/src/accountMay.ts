// What the reader's kind of account does here (admin › roles and permissions): the rows of the account types' table it
// has no more, kept with the workspace's settings (workspaceRules.ts) and read again as an administrator changes them. A screen
// offers nothing of a row withheld; the server refuses it whatever is asked (account_permissions.go). Whether they take
// people out of a channel, archive it or change its workflows is with that channel's rules (channelRules.ts), and
// whether they make it private or public with the channel itself.
import { actsInNow } from "./adminPlaces";
import { callMethod } from "./api";
import { useFrontline, useGuest } from "./guest";
import { listen } from "./liveBus";
import { isWithheld, keepRules, rulesOf, useRules, type AccountRow, type Where } from "./workspaceRules";

/** Whether an event says the table was edited, or a rule a row of it goes by. */
export const accountsChanged = (event: { type: string; name?: unknown }) =>
  event.type === "team_pref_change" && (event.name === "account_permissions" || event.name === "rules");

listen((event) => {
  // quiet: what they were shown stands until the live line catches up; the server refuses what is no more theirs.
  if (accountsChanged(event)) void callMethod("team.prefs.get", { every: "true" }).then((answer) => answer.ok && keepRules(answer));
});

/** Whether the reader's kind of account has a row still, where what it does stands: a channel's as they act there
 * (useActsIn), what is of the whole organization in their own (HOME), their profile's in each of theirs (EVERY). */
export function useAccountMay(where: Where): (row: AccountRow) => boolean {
  const { withheld } = useRules(where);
  return (row) => !isWithheld(withheld, row);
}

/** The same of what is a member's to do: no guest does it, whatever the table says of members. */
export function useMemberMay(where: Where): (row: AccountRow) => boolean {
  const may = useAccountMay(where), guest = useGuest();
  return (row) => !guest && may(row);
}

/** Whether it has one still in a channel, where that is asked as something is pressed. */
export const accountMayNow = (channel: string, row: AccountRow): boolean => !isWithheld(rulesOf(actsInNow(channel)).withheld, row);

/** The same of channels: no frontline member does it either. */
export function useChannelMay(where: Where): (row: AccountRow) => boolean {
  const may = useMemberMay(where), frontline = useFrontline();
  return (row) => !frontline && may(row);
}
