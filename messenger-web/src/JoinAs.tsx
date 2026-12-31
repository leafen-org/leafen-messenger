// What someone new to the workspace comes in as when they are invited from a
// channel: a member, who sees every public channel, or a guest of this channel
// alone — each saying what they will see before anything is sent, and a channel
// that lets no guests in saying so in place of the second. Under the
// organization they are of, for an address (OutsideSteps.tsx), and under the
// field for an account of the server's (AddPeople.tsx).
import { useContext, useEffect, useState } from "react";

import { usePlace } from "./adminPlaces";
import { callMethod } from "./api";
import { PeopleContext } from "./usePeople";
import type { TeamInfo } from "./teamWire.generated";
import type { Word, Words } from "./words";

export type JoinsAs = "member" | "single_channel_guest";

const KINDS: [JoinsAs, Word, Word][] = [
  ["member", "roleMember", "joinMemberAbout"],
  ["single_channel_guest", "roleSingleGuest", "joinGuestAbout"],
];

export function JoinAs({ t, as, guests, onPick }: { t: Words; as: JoinsAs; guests: boolean; onPick: (as: JoinsAs) => void }) {
  return (
    <fieldset className="m-steps-set m-join-as">
      <legend>{t("inviteAs")}</legend>
      {KINDS.map(([kind, word, about]) => {
        const off = kind !== "member" && !guests;
        return (
          <label key={kind} className="m-steps-choice">
            <input type="radio" name="join-as" checked={as === kind} disabled={off} onChange={() => onPick(kind)} />
            <span><strong>{t(word)}</strong><br /><span className="m-dim">{t(off ? "guestAccessOff" : about)}</span></span>
          </label>
        );
      })}
    </fieldset>
  );
}

/** What a workspace says of inviting into it (at names it, where the reader
 * has several): the channels a newcomer comes into anyway, and whether a
 * member's invitations wait for an administrator. */
export function useInviteRules(at: Record<string, string>, asks = true): { newcomers: string[]; approval: boolean } {
  const [rules, setRules] = useState<{ newcomers: string[]; approval: boolean }>({ newcomers: [], approval: false });
  const place = at.team_id ?? "";
  useEffect(() => {
    if (!asks) return;
    let current = true;
    void callMethod("team.info", at).then((answer) => {
      if (!current) return;
      const team: Partial<TeamInfo> = answer.ok ? answer.team : {};
      setRules({ newcomers: team.newcomer_channels ?? [], approval: Boolean(team.invites_need_approval) });
    });
    return () => {
      current = false;
    };
  }, [place, asks]);
  return rules;
}

/** Whether what the reader (me) sends asks an administrator first: a member's
 * guests always, their members where the workspace has them approved — the one
 * named (at), else their own. */
export function useAsksFirst(me: string, as: JoinsAs, asks: boolean, at: Record<string, string>): boolean {
  const { approval } = useInviteRules(at, asks);
  const own = Boolean(useContext(PeopleContext).users[me]?.is_admin), there = usePlace(at.team_id);
  const admin = there ? there.admin : own;
  return !admin && (approval || as !== "member");
}
