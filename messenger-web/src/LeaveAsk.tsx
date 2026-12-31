// Leaving a private channel: whichever way the reader leaves it — its row's
// menu, its header's, its details, /leave, the channel directory — a window
// asks first, naming it with its lock and saying they then read none of it and
// come back only if invited; Cancel, Esc or a press beside it keeps them in. The
// last one who can open it can't leave it, or no one could open it again: the
// window offers to archive it instead, which leaves it theirs to read and to
// bring back. A public channel is left at once, and leaving several together (the
// sidebar's bulk management) asks only of one it would archive. Which channels
// are private, and whose the reader is alone, is the workspace's reading's
// (channelNames.ts).
import { useEffect, useState } from "react";

import { accountMayNow } from "./accountMay";
import { callMethod } from "./api";
import { AT, ChannelWords, channelText } from "./channelMark";
import { channelAloneNow, channelArchivedNow, channelLockedNow, channelNameNow } from "./channelNames";
import { actsNow } from "./channelRules";
import { Confirm } from "./Confirm";
import { mayAddAndLeave, useFrontline, useGuest } from "./guest";
import { broadcast, useLive } from "./liveBus";
import type { Words } from "./words";

/** How a channel is gone out of: left, or — by its last member — archived. */
export type WayOut = "conversations.leave" | "conversations.archive";

// The answer the open window owes; "" keeps them in.
let answer: ((way: WayOut | "") => void) | null = null;
// Whether the reader archives channels — no guest or frontline member does —, and this one, by their kind of account
// where it is and the channel's rules: the last one in it who doesn't is offered nothing in place of leaving, and the
// server says why they can't.
let archives = true;
const mayArchive = (id: string) => archives && accountMayNow(id, "archive_channel") && actsNow(id, "can_archive");

/** How the reader goes out of a channel, "" when they stay after all: leaving
 * it at once where it isn't private; for a private one, as its window is
 * answered. */
export function askLeave(id: string, last = channelAloneNow(id)): Promise<WayOut | ""> {
  // One archived already is nothing to archive: the server says why it can't be left.
  if (!channelLockedNow(id) || (last && (channelArchivedNow(id) || !mayArchive(id)))) return Promise.resolve("conversations.leave");
  answer?.("");
  return new Promise((done) => {
    answer = done;
    broadcast({ type: "ask_leave", id, last });
  });
}

/** Goes out of a channel that way: how the reader went, or "" with why they
 * couldn't — no why when they stay after all. Only the server knows that apps
 * alone would be left in it: it is asked about again then, and archived. */
export async function goOut(id: string, way: WayOut): Promise<{ went: WayOut | ""; why: string }> {
  const said = await callMethod(way, { channel: id });
  if (said.ok) return { went: way, why: "" };
  if (said.error !== "last_member" || channelArchivedNow(id) || !mayArchive(id)) return { went: "", why: said.error };
  const other = await askLeave(id, true);
  // Not theirs to archive, it can't be left: that is why.
  if (other !== "conversations.archive") return { went: "", why: other && said.error };
  const archived = await callMethod(other, { channel: id });
  return archived.ok ? { went: other, why: "" } : { went: "", why: archived.error };
}

/** The window, wherever the messenger is open. */
export function LeaveAsk({ t }: { t: Words }) {
  const [asked, setAsked] = useState<{ id: string; last: boolean } | null>(null);
  const guest = useGuest(), frontline = useFrontline(), member = !guest && !frontline;
  useEffect(() => void (archives = member), [member]);
  const close = (way: WayOut | "") => {
    const done = answer;
    answer = null;
    setAsked(null);
    done?.(way);
  };
  // One who can't leave it is asked nothing: the server says why they stay.
  useLive((event) => {
    if (event.type !== "ask_leave") return;
    if (!mayAddAndLeave(guest, { is_private: true }, frontline)) return close("conversations.leave");
    setAsked({ id: String(event.id), last: event.last === true });
  });
  if (!asked) return null;
  const name = channelNameNow(asked.id) ?? "";
  if (asked.last)
    return (
      <Confirm t={t} title={t("leaveLastTitle", { channel: name })} yes={t("leaveLastYes")} onClose={() => close("")} onYes={() => close("conversations.archive")}>
        <div className="m-confirm-body m-leave-last">
          <p>{t("leaveLastHelp")}</p>
          <ul>
            <li>{t("archiveHelp2")}</li>
            <li>{t("archiveHelp3")}</li>
          </ul>
          <p>{t("archiveHelp5")}</p>
        </div>
      </Confirm>
    );
  const said = t("leavePrivateTitle", { channel: AT });
  return (
    <Confirm
      t={t}
      title={channelText(said, name, true)}
      head={<ChannelWords said={said} name={name} locked marking="always" size={22} />}
      help={t("leavePrivateHelp")}
      yes={t("leavePrivateYes")}
      danger
      onClose={() => close("")}
      onYes={() => close("conversations.leave")}
    />
  );
}
