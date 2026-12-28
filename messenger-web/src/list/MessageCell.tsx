// A message in a list's message field: a card with its writer's face, name and
// words, read once by its link — as its cell is drawn, so a long list reads
// those in sight — and kept; pressed, the message opens. Until it is read, or
// where it can't be, the link's words stand.
import { useEffect, useState } from "react";

import { ownAddress } from "../address";
import { callMethod } from "../api";
import { writerName, writerUnder, type RawMessage } from "../raw";
import { wordsSaid } from "../wordsSaid";
import { WriterFace } from "../WriterFace";

type Found = Omit<RawMessage, "channel"> | null;
const read = new Map<string, Promise<Found>>();

// Answers that say nothing of the message — no answer, the server busy —
// are not kept: the cell asks again when it is drawn again.
const passing = (why: string) => why === "network" || why === "ratelimited" || /^http_(5\d\d|429)$/.test(why);

async function find(link: string): Promise<Found> {
  const at = ownAddress(link);
  if (at.kind !== "message") return null;
  const asked = at.thread && at.thread !== at.ts
    ? await callMethod("conversations.replies", { channel: at.channel, ts: at.thread, latest: at.ts, oldest: at.ts, inclusive: "true", limit: "1" })
    : await callMethod("conversations.history", { channel: at.channel, latest: at.ts, oldest: at.ts, inclusive: "true", limit: "1" });
  if (!asked.ok && passing(asked.error)) read.delete(link);
  if (!asked.ok) return null;
  return ((asked.messages as RawMessage[]) ?? []).find((message) => message.ts === at.ts) ?? null;
}

export function MessageCell(props: { link: string; names: Record<string, string>; fallback: string; onOpen: () => void }) {
  const [found, setFound] = useState<Found>(null);
  useEffect(() => {
    let live = true;
    if (!read.has(props.link)) read.set(props.link, find(props.link));
    void read.get(props.link)!.then((one) => live && setFound(one));
    return () => void (live = false);
  }, [props.link]);
  const name = found ? writerName(found, props.names) : "";
  return (
    <button type="button" className={found ? "m-cell-message" : "m-cell-link"} onClick={(event) => (event.stopPropagation(), props.onOpen())}>
      {found ? (
        <>
          <WriterFace under={writerUnder(found)} name={name} id={found.user} size={20} />
          <span><strong>{name}</strong> {wordsSaid(found, props.names).split("\n")[0]}</span>
        </>
      ) : props.fallback}
    </button>
  );
}
