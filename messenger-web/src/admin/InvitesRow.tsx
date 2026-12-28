// Who may invite, a line of the permissions: whether a member's invitations
// wait for an administrator, and then where their requests go — to every
// administrator in their messages, or to one channel, whose choosing the button
// waits for. Turning it on turns the links members made off: how many is said
// before it is saved. What waits before a channel is shared with another
// organization is told the same way, where a line of its own says.
import { useMemo } from "react";

import { ReadFailed } from "../FailedLine";
import { useLive } from "../liveBus";
import { channelsByName } from "../nameOrder";
import { SelectField, type Choice } from "../SelectField";
import { useRead } from "../useRead";
import { callMethod, useEvery } from "./adminCalls";
import type { Word, Words } from "../words";
import { SettingRow, Tick } from "./SettingRow";

type Channel = { id: string; name: string; is_private?: boolean; is_ext_shared?: boolean };
export type To = { to: "admins" | "channel"; channel: string };
type Asked = To & { on: boolean };

export function InvitesRow(props: { t: Words; place: string; asked: boolean; channel: string; loaded: boolean; save: (asked: boolean, channel: string) => Promise<boolean> }) {
  const { t } = props;
  // With none chosen yet a channel is what it opens on.
  const now: Asked = { on: props.asked, to: props.asked && !props.channel ? "admins" : "channel", channel: props.channel };
  return (
    <SettingRow t={t} title={t("permInvites")} help={t("permInvitesHelp")} value={props.loaded ? now : null}
      ready={(given) => !given.on || given.to === "admins" || Boolean(given.channel)}
      save={(given) => props.save(given.on, given.on && given.to === "channel" ? given.channel : "")}>
      {(given, put) => (
        <>
          <Tick label={t("permInvitesTick")} value={given.on} set={(on) => put({ ...given, on })} />
          {given.on && !props.asked && <LinksEnding t={t} place={props.place} />}
          {given.on && <Where t={t} title={t("permInvitesWhere")} place={props.place} given={given} put={put} />}
        </>
      )}
    </SettingRow>
  );
}

/** Where an invitation to another organization that waits on the administrators is told. */
export function ConnectRequestsRow(props: { t: Words; place: string; channel: string; save: (channel: string) => Promise<boolean> }) {
  const { t } = props;
  return (
    <SettingRow<To> t={t} title={t("permConnectWhere")} help={t("permConnectWhereHelp")} value={{ to: props.channel ? "channel" : "admins", channel: props.channel }}
      ready={(given) => given.to === "admins" || Boolean(given.channel)} save={(given) => props.save(given.to === "channel" ? given.channel : "")}>
      {(given, put) => <Where t={t} title={t("permConnectWhereTo")} place={props.place} given={given} put={put} />}
    </SettingRow>
  );
}

// The members' links that work now, as the server counts those it turns off:
// one made, used up or turned off while this is open changes how many.
function LinksEnding({ t, place }: { t: Words; place: string }) {
  const read = useRead<number>(`links-ending ${place}`, async () => {
    const answer = await callMethod("admin.rules.get", { team_id: place });
    return answer.ok ? { items: [Number(answer.member_invite_links ?? 0)], next: "" } : { why: answer.error };
  });
  useLive((event) => {
    if (event.type === "invites_changed") read.reload();
  });
  if (read.why) return <ReadFailed t={t} why={read.why} words={t("inviteLinksFailed")} onRetry={read.reload} />;
  const count = read.items[0] ?? 0;
  return count > 0 ? <p className="m-setting-warn" role="note">{t("permInvitesLinksEnd", { count })}</p> : null;
}

// The workspace's channels, but those other organizations are in: the
// requests name whom one means to invite.
export function Where<Given extends To>({ t, title, everyone = "permInvitesAdmins", place, given, put }: {
  t: Words;
  title: string;
  /** What telling each of them in their messages is called. */
  everyone?: Word;
  place: string;
  given: Given;
  put: (next: Given) => void;
}) {
  const read = useEvery<Channel>("conversations.list", "channels", { team_id: place, types: "public_channel,private_channel", exclude_archived: "true" });
  const choices = useMemo(() => {
    const part = (closed: boolean, name: string): Choice[] => channelsByName(read.items).filter((one) => Boolean(one.is_private) === closed && !one.is_ext_shared)
      .map((one) => ({ value: one.id, label: `${closed ? "" : "#"}${one.name}`, part: name }));
    return [...part(false, t("channelsWord")), ...part(true, t("privateChannel"))];
  }, [read.items, t]);
  return (
    <>
      <h4>{title}</h4>
      <div className="m-setting-choices" role="radiogroup" aria-label={title}>
        {(["admins", "channel"] as const).map((to) => (
          <label key={to}>
            <input type="radio" name={title} checked={given.to === to} onChange={() => put({ ...given, to })} />
            <span>{t(to === "admins" ? everyone : "permInvitesChannel")}</span>
          </label>
        ))}
      </div>
      {given.to === "channel" && (
        <div className="m-setting-under">
          {read.why && <ReadFailed t={t} why={read.why} words={t("channelsFailed")} onRetry={read.again} />}
          <SelectField label={t("permInvitesChannel")} value={given.channel} options={choices} placeholder={t("wfPickChannel")} search
            onChange={(channel) => put({ ...given, channel })} />
        </div>
      )}
    </>
  );
}
