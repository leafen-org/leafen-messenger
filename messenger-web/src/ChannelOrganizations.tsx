// A shared channel's organizations in its details' Settings tab: those of other
// servers connected in it, and, for an administrator of the workspace keeping
// it, at each one's ⋯, what its people may do there and removing it from this
// channel alone — asked first; the organization keeps its archived copy. In
// another organization's channel, its administrator removes their own
// organization the same way ("remove your organization"), keeping theirs.
import { useEffect, useState } from "react";

import { AT, channelTextOf, ChannelWordsOf } from "./channelMark";
import { act } from "./act";
import { callMethod, list } from "./api";
import type { Info } from "./ChannelEdit";
import { Confirm } from "./Confirm";
import * as I from "./icons";
import { OutsidePermission } from "./OutsidePermission";
import { Under } from "./Under";
import type { Words } from "./words";

export function ChannelOrganizations(props: {
  t: Words;
  channel: Pick<Info, "id" | "name" | "connected_team_ids" | "connected_limited_team_ids" | "conversation_host_id" | "context_team_id">;
  // Whether the reader looks after the workspace, and its name.
  admin: boolean;
  workspace: string;
  onRemoved: () => void;
  onAllowed: () => void;
}) {
  const { t, channel } = props;
  const ids = channel.connected_team_ids ?? [];
  const [names, setNames] = useState<Record<string, string>>({});
  const [menu, setMenu] = useState("");
  const [removing, setRemoving] = useState("");
  // Whose permission is being chosen, and the choice.
  const [choosing, setChoosing] = useState<{ id: string; limited: boolean } | null>(null);
  const limited = channel.connected_limited_team_ids ?? [];
  // Their names, as the administrator's list of connections has them.
  useEffect(() => {
    if (!props.admin || ids.length === 0) return;
    void callMethod("team.externalTeams.list").then((answer) => {
      const known = list(answer, "organizations") ?? [];
      setNames(Object.fromEntries(known.map((one) => [one.team_id, one.team_name])));
    });
  }, [props.admin, ids.join()]);
  if (!props.admin || ids.length === 0) return null;
  // The workspace keeping the channel removes another from it; one of
  // another organization's channel, itself alone.
  const keeps = !channel.conversation_host_id;
  const own = keeps ? "" : (channel.context_team_id ?? "");
  const rows = own ? [...ids, own] : ids;
  const mayRemove = (id: string) => (keeps ? true : id === own);
  // The server decides; one refused is said as any change is.
  const remove = async (team: string) => {
    setRemoving("");
    if (await act("admin.conversations.disconnectShared", { channel_id: channel.id, leaving_team_ids: team })) props.onRemoved();
  };
  const allow = async (team: string, only: boolean) => {
    setChoosing(null);
    if (only === limited.includes(team)) return;
    if (await act("conversations.externalInvitePermissions.set", { channel: channel.id, target_team: team, action: only ? "downgrade" : "upgrade" })) props.onAllowed();
  };
  const nameOf = (id: string) => (id === own ? props.workspace : (names[id] ?? id));
  const asked = removing === own ? t("connRemoveOwnAsk", { channel: AT }) : t("connRemoveAsk", { name: nameOf(removing), channel: AT });
  return (
    <div className="m-card" role="group" aria-label={t("connOrganizations")}>
      <div className="m-card-row"><strong>{t("connOrganizations")}</strong></div>
      {rows.map((id) => (
        <div key={id} className="m-card-row">
          <div>
            {nameOf(id)}
            {keeps && <p className="m-dim">{t(limited.includes(id) ? "connectPermPost" : "connectPermFull")}</p>}
          </div>
          {mayRemove(id) && (
            <span className="m-menu-holder">
              <button type="button" className="m-icon-button" aria-label={t("connActionsFor", { name: nameOf(id) })} aria-haspopup="menu" aria-expanded={menu === id}
                onClick={() => setMenu(id)}><I.Dots size={16} /></button>
              {menu === id && (
                <Under label={t("connActionsFor", { name: nameOf(id) })} onClose={() => setMenu("")}>
                  {keeps && <button type="button" role="menuitem" onClick={() => (setMenu(""), setChoosing({ id, limited: limited.includes(id) }))}>{t("connPermManage")}</button>}
                  <button type="button" role="menuitem" className="m-danger" onClick={() => (setMenu(""), setRemoving(id))}>{t("connRemove")}</button>
                </Under>
              )}
            </span>
          )}
        </div>
      ))}
      {choosing && (
        <Confirm t={t} title={t("connectPermTitle")} yes={t("save")} onClose={() => setChoosing(null)} onYes={() => void allow(choosing.id, choosing.limited)}>
          <OutsidePermission t={t} legend={t("connectPermOf", { name: nameOf(choosing.id) })} limited={choosing.limited} onLimited={(only) => setChoosing({ ...choosing, limited: only })} />
        </Confirm>
      )}
      {removing && (
        <Confirm t={t} danger title={channelTextOf(channel.id, asked, channel.name)}
          head={<ChannelWordsOf id={channel.id} said={asked} name={channel.name} size={18} />} help={t(removing === own ? "connRemoveOwnHelp" : "connRemoveHelp")} yes={t("connRemoveYes")}
          onClose={() => setRemoving("")} onYes={() => void remove(removing)} />
      )}
    </div>
  );
}
