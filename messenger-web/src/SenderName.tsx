// A message's sender as its line names them: their name — pressed, their
// profile; hovered a moment, their card —, in their own color in the compact
// theme (looks.css), and the VIP mark after it for one on the reader's VIP
// list: drawn as the list changes, in an open thread too — but in their own
// direct message, whose head says it. An app's or a workflow's (bot) opens
// what it is.
import { useContext, type CSSProperties } from "react";

import * as I from "./icons";
import { KitPlaceContext } from "./kit/screen";
import { nameColor } from "./nameColors";
import { useBotOpens } from "./useBotOpens";
import { PeopleContext } from "./usePeople";
import { useVips } from "./vips";

export function SenderName({ id: writer, bot, who }: { id?: string; bot?: string; who: string }) {
  const id = bot ? undefined : writer;
  const opens = useBotOpens(bot, writer);
  const people = useContext(PeopleContext);
  const direct = useContext(KitPlaceContext)?.channel?.startsWith("D");
  const vip = useVips().ids.includes(id ?? "") && !direct;
  const hue = id ? ({ "--sender-color": nameColor(id) } as CSSProperties) : undefined;
  if (opens) return <button type="button" className="m-sender m-sender-button" onClick={(event) => opens(event.currentTarget)}>{who}</button>;
  const name = !id || !people.open ? (
    <span className="m-sender" style={hue}>{who}</span>
  ) : (
    <button
      type="button" style={hue}
      className="m-sender m-sender-button" data-person={id}
      onClick={() => people.open?.(id)}
      onMouseEnter={(event) => people.hover?.(id, event.currentTarget.getBoundingClientRect())}
      onMouseLeave={() => people.hover?.(null)}
    >
      {who}
    </button>
  );
  if (!vip) return name;
  return (
    <>
      {name}
      <span className="m-sender-vip" role="img" aria-label="VIP"><I.Vip size={18} filled /></span>
    </>
  );
}
