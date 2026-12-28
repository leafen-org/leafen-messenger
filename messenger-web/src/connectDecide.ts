// The Web API's method that decides an invitation to share a channel with
// another organization that waits on the administrators here: one a person
// there took, or a member's not sent yet.
import { connectMethods } from "./connectWire.generated";

export function decideShare(taken: boolean, approve: boolean) {
  if (taken) return approve ? connectMethods.approveSharedInvite : connectMethods.declineSharedInvite;
  return approve ? connectMethods.requestSharedInviteApprove : connectMethods.requestSharedInviteDeny;
}
