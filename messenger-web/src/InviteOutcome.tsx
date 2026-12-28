// What became of those someone invited, said the same in the invite window
// (InviteDialog.tsx) and the step after a new workspace is named (StartTeam.tsx):
// how many invitations went out and how many people are in already, and who
// couldn't be, each by address or name with why.
import { whyWords } from "./FailedLine";
import type { InviteAccount, InviteSent } from "./invitesWire.generated";
import { labelled } from "./namesSaid";
import { sentences, type Words } from "./words";

/** What was done, "" for nothing. */
export function invitesSaid(t: Words, sent: InviteSent[]): string {
  const added = sent.filter((one) => one.added).length;
  const went = sent.filter((one) => one.ok).length - added;
  const asked = sent.some((one) => one.requested);
  return sentences(t, [went > 0 && t(asked ? "invitesAsked" : "invitesSent", { count: went }), added > 0 && t("invitesAdded", { count: added })]);
}

/** Of those picked from the server's accounts, who couldn't be added. */
export const stillOut = (accounts: InviteAccount[], refused: InviteSent[]) => accounts.filter((one) => refused.some((other) => other.account === one.id));

function why(t: Words, one: InviteSent): string {
  switch (one.error) {
    case "already_in_team": return t("alreadyHere");
    case "user_disabled": return t("inviteDeactivated");
    case "invalid_email": return t("notAnAddress");
    case "user_not_found": return t("inviteNoAccount");
    default: return whyWords(t, one.error ?? "");
  }
}

/** Who couldn't be invited or added; the accounts are those picked, by whose
 * names they are said. */
export function RefusedInvites({ t, refused, accounts }: { t: Words; refused: InviteSent[]; accounts: InviteAccount[] }) {
  return refused.map((one) => (
    <small key={one.account ?? one.email} className="m-wf-missing" role="alert">
      {labelled(one.account ? accounts.find((other) => other.id === one.account)?.name ?? "" : one.email, why(t, one))}
    </small>
  ));
}
