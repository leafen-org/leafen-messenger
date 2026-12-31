// The band above a direct message's box while the other person has paused
// their notifications ("○○ 님이 알림을 일시 중지했습니다"), with "그래도
// 알리기" for what the reader wrote there meanwhile: its notice goes now, once.
import { useEffect, useState } from "react";

import { act } from "./act";
import * as I from "./icons";
import { keep, keptJSON } from "./kept";
import { isOutsider } from "./outsiders";
import { serverNow } from "./reach";
import { usePersonDnd } from "./useDnd";
import type { Words } from "./words";

// By conversation, the message written while the other was away: whether they were told of it anyway.
const OFFERED = "notify-anyway";
type Offered = Record<string, { ts: string; told?: true }>;
// How long ago one written now may say it was, by the server's clock.
const JUST = 120;

/** The same above the note of what is sent to them from elsewhere. */
export function PausedStrip({ t, user, name }: { t: Words; user: string; name: string }) {
  if (!usePersonDnd(user).paused) return null;
  return (
    <div className="m-paused-band m-paused-strip" role="status">
      <I.BellOff size={14} />
      <span>{t("pausedBanner", { name })}</span>
    </div>
  );
}

export function PausedBanner(props: { t: Words; user: string; name: string; channel: string; lastMine?: string }) {
  const { t, channel, lastMine } = props;
  const dnd = usePersonDnd(props.user);
  const [offered, setOffered] = useState(() => keptJSON<Offered>(OFFERED, {})[channel]);
  const [told, setTold] = useState(false);
  const put = (one: Offered[string]) => {
    keep(OFFERED, JSON.stringify({ ...keptJSON<Offered>(OFFERED, {}), [channel]: one }));
    setOffered(one);
  };
  const { paused } = dnd;
  useEffect(() => {
    if (!paused || !lastMine || offered?.ts === lastMine || Math.abs(serverNow() / 1000 - Number(lastMine)) > JUST) return;
    put({ ts: lastMine });
    setTold(false);
  }, [paused, lastMine, offered?.ts]);
  if (!paused) return null;
  // Someone of another organization's notices are their own server's to send.
  const waits = lastMine && offered?.ts === lastMine && !offered.told && !isOutsider(props.user);
  return (
    <div className="m-paused-band" role="status">
      <I.BellOff size={14} />
      <span>{t("pausedBanner", { name: props.name })}</span>
      {waits && (
        <button type="button" className="m-link-button" onClick={() => void act("chat.notifyAnyway", { channel, ts: lastMine }).then((went) => went && (put({ ts: lastMine, told: true }), setTold(true)))}>
          {t("notifyAnyway")}
        </button>
      )}
      {told && offered?.ts === lastMine && <span>{t("notifiedAnyway")}</span>}
    </div>
  );
}
