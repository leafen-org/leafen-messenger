// Why a file another organization's server keeps doesn't open here, as this
// server says it on the first line of its refusal: an address read on the
// way, this server's or the other's (federation_plain.go's plainServed), or
// that server not reached (serveHostFile).
const PLAIN = new Set(["plain_address", "peer_plain_address"]);
// …or a workspace the file is in, here or there, that keeps it from being
// opened where the reader is (fileStays.ts).
const STAYS = "file_downloads_off";
const UNREACHED = "remote_unreachable";
// This server's own reasons a call is refused for, under a name the Web API
// has: one the server isn't reached for, or one of a channel in several
// workspaces, that not every one of them lets, or one its keeper archived or
// lets nobody more into; or an account the server turned off, to be on again
// there first.
const OWN = new Set([...PLAIN, "outside_access_off", "closed_in_a_workspace", "every_workspace_admin_only", "archived_by_its_keeper",
  "nobody_more_by_its_keeper", "account_off_on_server", STAYS]);

/**
 * Why a call was refused, said by this server's own name for it: a reason the
 * Web API has no name for is answered under one it has, its own in detail
 * (slackapi's byKnownName).
 */
export function ownReason(answer: { error?: unknown; detail?: unknown }): string {
  const own = answer.detail;
  return typeof own === "string" && OWN.has(own) ? own : String(answer.error ?? "");
}

/** The refusal's code where an answer for a file's bytes is one for the server that keeps it, else "". */
export async function hostRefusalOf(answer: Response): Promise<string> {
  if (answer.status !== 403 && answer.status !== 502) return "";
  const code = (await answer.text()).split("\n", 1)[0]!.trim();
  return (answer.status === 403 ? PLAIN.has(code) || code === STAYS : code === UNREACHED) ? code : "";
}

/** Asks for a file's first byte only, to learn why it didn't open: "" where it isn't for the server that keeps it. */
export async function whyFileWontOpen(url: string): Promise<string> {
  try {
    return await hostRefusalOf(await fetch(url, { credentials: "same-origin", headers: { Range: "bytes=0-0" } }));
  } catch {
    return "";
  }
}
