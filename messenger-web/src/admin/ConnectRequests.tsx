// What waits on the administrators before a channel is shared with another
// organization, in one table: a member's invitation not sent yet, and one
// another organization's person took. Each is approved or denied on its row, or
// several of them, ticked, at once.
import { useState } from "react";

import { decideShare } from "../connectDecide";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { broadcast, useLive } from "../liveBus";
import { ReadEnd } from "../ReadEnd";
import { useRead } from "../useRead";
import { AdminHead, type AdminShared } from "./AdminPage";
import { callMethod, list, sayCant } from "./adminCalls";
import type { ConnectInvite, ConnectInviteRequest } from "../connectWire.generated";

// As many as are decided at once.
const MOST = 25;

type Waiting = {
  id: string;
  taken: boolean;
  channel: { name: string; is_private: boolean };
  // Whom it is for, and their organization once they took it.
  who: string;
  organization: string;
  by: string;
  limited?: boolean;
  at: number;
};

const requested = (one: ConnectInviteRequest): Waiting => ({
  id: one.id, taken: false, channel: one.channel, who: one.target_user.name || one.recipient_email, organization: "", by: one.inviting_user.name, limited: one.is_external_limited, at: one.date_created,
});

const accepted = (one: ConnectInvite): Waiting => ({
  id: one.invite.id, taken: true, channel: one.channel, who: one.acceptances?.[0]?.accepting_user?.name ?? one.invite.recipient_email ?? "",
  organization: one.acceptances?.[0]?.accepting_team?.name ?? "", by: one.invite.inviting_user.name, at: one.date_last_updated,
});

export default function ConnectRequests(props: AdminShared) {
  const { t } = props;
  const [ticked, setTicked] = useState(new Set<string>());
  const [busy, setBusy] = useState(false);
  const read = useRead<Waiting>("connectRequests", async () => {
    const [asked, taken] = await Promise.all([callMethod("conversations.requestSharedInvite.list"), callMethod("conversations.listConnectInvites")]);
    if (!asked.ok) return { why: asked.error };
    if (!taken.ok) return { why: taken.error };
    const waiting = (list(taken, "invites") as ConnectInvite[] | null ?? []).filter((one) => one.direction === "outgoing" && one.status === "accepted" && one.may_decide);
    const items = [...(list(asked, "invite_requests") as ConnectInviteRequest[] | null ?? []).map(requested), ...waiting.map(accepted)];
    return { items: items.sort((a, b) => b.at - a.at), next: "" };
  }, true);
  useLive((event) => {
    if (event.type === "connect_invites_changed") read.reload();
  });
  const day = new Intl.DateTimeFormat(props.language, { dateStyle: "medium" });
  // Those ticked and still waiting: one decided elsewhere is ticked no more.
  const picked = read.items.filter((one) => ticked.has(one.id));
  const full = picked.length >= MOST;
  const tick = (id: string, on: boolean) => {
    const next = new Set(picked.map((one) => one.id));
    if (on) next.add(id);
    else next.delete(id);
    setTicked(next);
  };
  // One after another, the first refusal said once all were asked.
  const decide = async (those: Waiting[], approve: boolean) => {
    setBusy(true);
    let why = "";
    for (const one of those) {
      const answer = await callMethod(decideShare(one.taken, approve), { invite_id: one.id });
      if (!answer.ok) why ||= answer.error;
    }
    setBusy(false);
    setTicked(new Set());
    read.reload();
    if (why) sayCant(whyWords(t, why));
  };
  const all = picked.length > 0 && picked.length === Math.min(MOST, read.items.length);
  return (
    <>
      <AdminHead title={t("connectRequestsTitle")}
        help={<>{t("connectRequestsHelp")} <button type="button" className="m-link-button" onClick={() => broadcast({ type: "open_admin", part: "rules", place: props.place, tab: "permissions" })}>{t("connectRequestsSettings")}</button></>} />
      {picked.length > 0 && (
        <div className="m-admin-bar" role="status">
          <strong>{t("connectRequestsPicked", { count: picked.length })}</strong>
          <button type="button" className="m-green m-small" disabled={busy} onClick={() => void decide(picked, true)}>{t("adminApprove")}</button>
          <button type="button" className="m-plain m-small" disabled={busy} onClick={() => void decide(picked, false)}>{t("connectRequestDeny")}</button>
          {full && <span className="m-dim">{t("connectRequestsMost", { count: MOST })}</span>}
        </div>
      )}
      <div className="m-admin-table">
        {read.items.length > 0 && (
          <table>
            <thead>
              <tr>
                <th><input type="checkbox" aria-label={t("selectAll")} checked={all} disabled={busy}
                  onChange={(event) => setTicked(new Set(event.target.checked ? read.items.slice(0, MOST).map((one) => one.id) : []))} /></th>
                <th>{t("connectRequestFor")}</th><th>{t("fieldChannel")}</th><th>{t("connectRequestStands")}</th><th>{t("adminDate")}</th><th>{t("adminManageInvite")}</th>
              </tr>
            </thead>
            <tbody>
              {read.items.map((one) => (
                <tr key={one.id}>
                  <td><input type="checkbox" aria-label={one.who} checked={ticked.has(one.id)} disabled={busy || (full && !ticked.has(one.id))} onChange={(event) => tick(one.id, event.target.checked)} /></td>
                  <td>
                    <strong>{one.who}</strong><br />
                    <small className="m-dim">{one.organization && <>{one.organization} | </>}{t("adminInvitedBy", { name: one.by })}</small>
                  </td>
                  <td>
                    <span className="m-dir-invite-name">{one.channel.is_private ? <I.Lock size={14} /> : <I.Hash size={14} />}<bdi>{one.channel.name}</bdi></span>
                    {one.limited !== undefined && <small className="m-dim">{t(one.limited ? "connectPermPost" : "connectPermFull")}</small>}
                  </td>
                  <td>{t(one.taken ? "connectRequestTaken" : "connectRequestAsked")}</td>
                  <td>{day.format(new Date(one.at * 1000))}</td>
                  <td>
                    <span className="m-app-buttons">
                      <button type="button" className="m-green m-small" disabled={busy} onClick={() => void decide([one], true)}>{t("adminApprove")}</button>
                      <button type="button" className="m-plain m-small" disabled={busy} onClick={() => void decide([one], false)}>{t("connectRequestDeny")}</button>
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        <ReadEnd t={t} read={read} words={t("connectRequestsFailed")} />
        {read.known && read.items.length === 0 && <p className="m-empty">{t("connectRequestsNone")}</p>}
      </div>
    </>
  );
}
