// What of a file stays in the messenger for its reader, where they are (messenger/files_staying.go): the address they
// are given says it. One that stays whole is neither opened nor downloaded — its picture comes blurred, everything else
// of it not at all —; one that isn't to be downloaded opens as ever. The server decides again as an address is opened.
import { callMethod } from "./api";
import { listen } from "./liveBus";
import { keepRules } from "./workspaceRules";

export type Stays = "downloads" | "all";

export const staysOf = (address: string): Stays | undefined => /[?&]stays=(all|downloads)(?:&|$)/.exec(address)?.[1] as Stays | undefined;

/** Where a file is opened and downloaded at, with no address to download one that stays. */
export function addressed(url: string, download: string): { url: string; download: string; stays?: Stays } {
  const stays = staysOf(url);
  return { url, download: stays ? "" : download, stays };
}

/** Whether an event says a workspace changed what is downloaded of its files. */
export const staysChanged = (event: { type: string; name?: unknown }) => event.type === "team_pref_change" && event.name === "file_downloads_off";

listen((event) => {
  // quiet: what they were shown stands until the live line catches up; the server refuses what may be downloaded no more.
  if (staysChanged(event)) void callMethod("team.prefs.get", { every: "true" }).then((answer) => answer.ok && keepRules(answer));
});
