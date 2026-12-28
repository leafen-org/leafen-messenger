// Someone taken out of the workspace may still open the server's other
// services: the notice of it names those the server said (still_uses), and
// where the account is closed to all of them — the server's own page, for its
// administrator —, or who does that.
import type { SlackAnswer } from "../api";
import { namesTogether } from "../namesSaid";
import { serviceName } from "../serviceCards";
import type { Say } from "../useRail";
import type { Words } from "../words";

/** Says that someone's account was deactivated, with what they still open. */
export function sayDeactivated(t: Words, say: Say, name: string, answer: SlackAnswer): void {
  const used = Array.isArray(answer.still_uses) ? (answer.still_uses as { service: string; name: string }[]) : [];
  if (used.length === 0) return say(t("adminDeactivated"));
  const said = t("adminStillUses", { name, services: namesTogether(used.map((one) => serviceName(t, one.service, one.name))) });
  if (typeof answer.server_account === "string") return say(said, false, false, { stays: { words: t("secOnServer"), address: answer.server_account } });
  say(answer.server_administrator === true ? said : `${said} ${t("adminStillUsesAsk")}`, false, false, { stays: true });
}
