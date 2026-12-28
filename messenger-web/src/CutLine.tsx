// Under a box, at its left, while the live line is down: that it is being
// opened again — and, with the server not reached and something written, that
// it can't be sent for now. What Enter then says is said at the corner.
import { sayCant } from "./act";
import * as I from "./icons";
import { lineNow, noteReach, useLine } from "./reach";
import type { Words } from "./words";

/** Whether nothing can be sent now: the line is down and the server isn't reached. */
export const cutOff = (): boolean => lineNow() === "away";

/** Says that what is written goes once the server is reached, and has that tried now. */
export function sayCutOff(t: Words) {
  sayCant(t("cutOffKept"));
  noteReach("wanted");
}

export function CutLine({ t, written }: { t: Words; written: boolean }) {
  const line = useLine();
  // What is stopped on the way is said over the conversation: the server is reached, and what is written goes.
  if (line === "up" || line === "stopped") return null;
  return (
    <div className={`m-cut-line${line === "away" ? "" : " m-cut-moment"}`} role="status">
      <I.Offline size={14} />
      <span>{t(line === "away" && written ? "cutOff" : "canvasReconnecting")}</span>
    </div>
  );
}
