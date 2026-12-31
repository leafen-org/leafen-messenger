// "계정 유형 변경": what a member is — an owner, an administrator, a member, or a
// guest of some channels or of one —, and, for a guest, which channels and until
// when. Those they are in now stand there to begin with, and private ones the
// administrator isn't in are only counted: whether they stay in those is asked,
// as they would leave them with nothing said; those another workspace alone has
// them in aren't this one's to change, and are counted too. A guest is made an administrator
// or an owner by way of a member. "채널 편집" and "만료 날짜 설정" of a guest are
// its last step, and its time alone.
import { useEffect, useState } from "react";

import { channelChoice, joinChoice } from "../channelMark";
import { Over } from "../Confirm";
import { ReadFailed } from "../FailedLine";
import { guestTimeOf, GuestTimeField, guestUntil, saysWhen } from "../guestTime";
import * as I from "../icons";
import { PeoplePicker, type Choice } from "../PeoplePicker";
import type { Word } from "../words";
import { callMethod } from "./adminCalls";
import type { AdminShared } from "./AdminPage";
import type { AdminUser as Member, AdminUserChannelsAnswer } from "../adminMembersWire.generated";

type Kind = "owner" | "admin" | "member" | "multi_channel_guest" | "single_channel_guest";

// What a member may be made, and the method that makes them so.
const KINDS: [Kind, string, Word, Word][] = [
  ["owner", "admin.users.setOwner", "roleOwner", "roleOwnerAbout"],
  ["admin", "admin.users.setAdmin", "roleAdmin", "roleAdminAbout"],
  ["member", "admin.users.setRegular", "roleMember", "roleMemberAbout"],
  ["multi_channel_guest", "admin.users.setGuest", "roleGuest", "roleGuestAbout"],
  ["single_channel_guest", "admin.users.setGuest", "roleSingleGuest", "roleSingleGuestAbout"],
];
const isGuest = (kind: string) => kind.endsWith("_guest");
const same = (one: string[], other: string[]) => [...one].sort().join() === [...other].sort().join();

/** What of a guest is changed: everything from what they are on, their channels, or their time. */
export type RoleAsk = "kind" | "channels" | "until";

export function RoleDialog(props: AdminShared & {
  member: Member; name: string; ask: RoleAsk; onClose: () => void; onSave: (method: string, args: Record<string, string>) => Promise<void>;
}) {
  const { t, member, ask } = props;
  const was = isGuest(member.role);
  const [kind, setKind] = useState((KINDS.find(([id]) => id === member.role)?.[0] ?? "member") as Kind);
  const [step, setStep] = useState<"kind" | "guest">(ask === "kind" ? "kind" : "guest");
  // The channels they are in, and how many private ones aren't the reader's to name.
  const [inside, setInside] = useState<AdminUserChannelsAnswer | null>(null);
  const [why, setWhy] = useState("");
  const [picked, setPicked] = useState<string[] | null>(null);
  const [keeps, setKeeps] = useState(was);
  const [time, setTime] = useState(guestTimeOf(member.expiration_ts ?? 0));
  const [going, setGoing] = useState(false);
  const read = () => {
    setWhy("");
    void callMethod("admin.users.channels", { user_id: member.id }).then((answer) => (answer.ok ? setInside(answer) : setWhy(answer.error)));
  };
  useEffect(read, []);
  const guest = isGuest(kind), one = kind === "single_channel_guest", channels = ask !== "until";
  const there = inside?.channels.map((channel) => channel.id) ?? [];
  // A guest of one channel alone has theirs, another picks it.
  const stands = one && there.length !== 1 ? [] : there;
  const chosen = picked ?? stands;
  // Those they are in that aren't among the reader's to pick — an archived one, another workspace's — are picked too.
  const choices: Choice[] = [
    ...props.channels.map((channel) => (there.includes(channel.id) ? channelChoice(channel) : joinChoice(t, channel))),
    ...(inside?.channels ?? []).filter((channel) => !props.channels.some((known) => known.id === channel.id)).map(channelChoice),
  ];
  const hidden = one ? 0 : inside?.hidden ?? 0;
  // One channel is all a guest of one has: how many others they leave — none another workspace has them in too.
  const leaves = one ? (inside?.channels ?? []).filter((channel) => !chosen.includes(channel.id) && !channel.is_elsewhere).length + (inside?.hidden ?? 0) : 0;
  // The time read stays the second it was, until another is chosen.
  const ends = time.until === "custom" && time.day === guestTimeOf(member.expiration_ts ?? 0).day ? (member.expiration_ts ?? 0) : guestUntil(time);
  const changed = kind !== member.role || !same(chosen, there) || (hidden > 0 && !keeps) || ends !== (member.expiration_ts ?? 0);
  const enough = !channels || (Boolean(inside) && (one ? chosen.length === 1 : chosen.length > 0 || (hidden > 0 && keeps)));
  const save = async () => {
    setGoing(true);
    if (!guest) await props.onSave(KINDS.find(([id]) => id === kind)![1], {});
    else if (ask === "until") await props.onSave("admin.users.setExpiration", { expiration_ts: String(ends) });
    else {
      await props.onSave("admin.users.setGuest", { channel_ids: chosen.join(","), is_ultra_restricted: String(one), expiration_ts: String(ends), ...(hidden > 0 ? { keep_private_channels: String(keeps) } : {}) });
    }
    setGoing(false);
  };
  const title = step === "kind" ? t("adminRoleOf", { name: props.name }) : t(channels ? "roleChannelsOf" : "roleTimeOf", { name: props.name });
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-admin-role" role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        {step === "kind" ? (
          <>
            {was && <p className="m-field-help">{t("roleGuestFirst")}</p>}
            <div className="m-kit-options" role="radiogroup" aria-label={t("adminRole")}>
              {KINDS.filter(([id]) => !was || (id !== "owner" && id !== "admin")).map(([id, , word, about]) => (
                <label key={id}><input type="radio" name="role" checked={kind === id} onChange={() => (setKind(id), setPicked(null))} /><span>{t(word)}<small>{t(about)}</small></span></label>
              ))}
            </div>
          </>
        ) : (
          <>
            {channels && why && <ReadFailed t={t} why={why} words={t("roleChannelsFailed")} onRetry={read} />}
            {channels && inside && (
              <div className="m-invite-field m-invite-channels">
                <span className="m-invite-label"><strong>{t("channelsWord")}</strong> {t("requiredWord")}</span>
                <PeoplePicker t={t} label={t("channelsWord")} placeholder={t("searchChannels")} choices={choices} picked={chosen} autoFocus onPick={(ids) => setPicked(one ? ids.slice(-1) : ids)} />
                {hidden > 0 && (
                  <label className="m-invite-more">
                    <input type="checkbox" checked={keeps} onChange={(event) => setKeeps(event.target.checked)} />
                    <span><strong>{t("roleKeepHidden", { count: hidden, name: props.name })}</strong><small>{t("roleKeepHiddenAbout", { name: props.name })}</small></span>
                  </label>
                )}
                {leaves > 0 && <p className="m-field-help">{t("roleLeavesOthers", { count: leaves })}</p>}
                {inside.elsewhere > 0 && <p className="m-field-help">{t("roleStaysElsewhere", { count: inside.elsewhere })}</p>}
              </div>
            )}
            {channels && !inside && !why && <div className="m-older" aria-busy="true" />}
            <GuestTimeField t={t} value={time} onChange={setTime} />
          </>
        )}
        <div className="m-modal-buttons">
          {ask === "kind" && step === "guest"
            ? <button type="button" className="m-plain" onClick={() => setStep("kind")}>{t("stepBack")}</button>
            : <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>}
          {step === "kind" && guest
            ? <button type="button" className="m-green" onClick={() => setStep("guest")}>{t("next")}</button>
            : <button type="button" className="m-green" disabled={going || !changed || (guest && (!enough || !saysWhen(time)))} onClick={() => void save()}>{t("save")}</button>}
        </div>
      </div>
    </Over>
  );
}
