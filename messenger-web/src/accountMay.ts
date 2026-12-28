// What the reader's kind of account does here (admin › roles and permissions): the rows of the account types' table it
// has no more, kept with the workspace's settings (quick.ts) and read again as an administrator changes them. A screen
// offers nothing of a row withheld; the server refuses it whatever is asked (account_permissions.go). Whether they take
// people out of a channel, archive it or change its workflows is with that channel's rules (channelRules.ts), and
// whether they make it private or public with the channel itself.
import { callMethod } from "./api";
import { useFrontline, useGuest } from "./guest";
import { listen } from "./liveBus";
import { isWithheld, keepTeamPrefs, useNameRules, type AccountRow } from "./quick";

/** Whether an event says the table was edited, or a rule a row of it goes by. */
export const accountsChanged = (event: { type: string; name?: unknown }) =>
  event.type === "team_pref_change" && (event.name === "account_permissions" || event.name === "rules");

listen((event) => {
  // quiet: what they were shown stands until the live line catches up; the server refuses what is no more theirs.
  if (accountsChanged(event)) void callMethod("team.prefs.get").then((answer) => answer.ok && keepTeamPrefs(answer.prefs));
});

/** Whether the reader's kind of account has a row still. */
export function useAccountMay(): (row: AccountRow) => boolean {
  const { withheld } = useNameRules();
  return (row) => !isWithheld(withheld, row);
}

/** The same of what is a member's to do: no guest does it, whatever the table says of members. */
export function useMemberMay(): (row: AccountRow) => boolean {
  const may = useAccountMay(), guest = useGuest();
  return (row) => !guest && may(row);
}

/** The same of channels: no frontline member does it either. */
export function useChannelMay(): (row: AccountRow) => boolean {
  const may = useMemberMay(), frontline = useFrontline();
  return (row) => !frontline && may(row);
}
