// What a guest's profile says of their being one: under the photo which kind of
// guest they are, with what guests are told of behind its "?"; under how to
// reach them, who invited them, and the channels they are in — of those only
// the ones the reader finds, as the server answers them (users.conversations).
import { useContext, useEffect, useState } from "react";

import { callMethod } from "./api";
import { MarkOf } from "./channelMark";
import { GuideMark } from "./guide";
import * as I from "./icons";
import { useLive } from "./liveBus";
import { calledName } from "./personName";
import type { RawChannel } from "./raw";
import { PeopleContext, type User } from "./usePeople";
import type { Words } from "./words";

/** Which kind of guest someone here is, in words; "" for whoever is none. */
export const guestWords = (t: Words, user: User): string =>
  user.deleted || user.is_external ? "" : user.is_ultra_restricted ? t("roleSingleGuest") : user.is_restricted ? t("roleMultiGuest") : "";

/** The band at the foot of a guest's photo. */
export function GuestBand({ t, user }: { t: Words; user: User }) {
  const kind = guestWords(t, user);
  return kind && (
    <span className="m-profile-state m-profile-guest">
      <I.Stop size={12} filled /> <span>{kind}</span>
      <GuideMark to="guests" size={16} label={t("guestLearn")} />
    </span>
  );
}

type Channel = Pick<RawChannel, "id" | "name" | "is_private">;

/** The channels a guest is in that the reader finds, read again as they come into one or leave it. */
function useGuestChannels(user: string): Channel[] {
  const [channels, setChannels] = useState<Channel[]>([]);
  const [turn, setTurn] = useState(0);
  useEffect(() => {
    let alive = true;
    void (async () => {
      const found: Channel[] = [];
      let cursor = "";
      do {
        const answer = await callMethod("users.conversations", { user, types: "public_channel,private_channel", exclude_archived: "true", limit: "999", ...(cursor ? { cursor } : {}) });
        if (!alive || !answer.ok) return;
        found.push(...(answer.channels as Channel[]));
        cursor = answer.response_metadata?.next_cursor ?? "";
      } while (cursor);
      setChannels(found);
    })();
    return () => {
      alive = false;
    };
  }, [user, turn]);
  useLive((event) => {
    if ((event.type === "member_joined_channel" || event.type === "member_left_channel") && event.user === user) setTurn((now) => now + 1);
  });
  return channels;
}

/** Who invited a guest (by, where the reader sees them) and the channels they are in. */
export function GuestFacts({ t, user, by, onOpen }: { t: Words; user: User; by?: string; onOpen: (channel: string) => void }) {
  const people = useContext(PeopleContext);
  const channels = useGuestChannels(user.id);
  const inviter = by ? people.users[by] : undefined;
  return (
    <>
      {by && inviter && (
        <p className="m-own-field">
          <small>{t("invitedByWord")}</small>
          <button type="button" className="m-link-button" onClick={() => people.open?.(by)}>@{calledName(inviter)}</button>
        </p>
      )}
      {channels.length > 0 && (
        <div className="m-own-field">
          <small id="m-guest-channels">{t("channels")}</small>
          <div className="m-guest-channels" role="list" aria-labelledby="m-guest-channels">
            {channels.map((one) => (
              <span key={one.id} role="listitem">
                <button type="button" className="m-link-button" onClick={() => onOpen(one.id)}>
                  <MarkOf id={one.id} size={14} known={one.is_private} said /> {one.name}
                </button>
              </span>
            ))}
          </div>
        </div>
      )}
    </>
  );
}
