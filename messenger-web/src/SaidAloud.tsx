// A screen reader is told each new message of the conversation in front as it
// comes, by 환경설정 › 접근성 › 스크린 리더 공지 "현재 대화에서 새 메시지를
// 자동으로 읽음" (on as it comes): the newest message's sender and words, said
// once, the reader's own and those there as it opened not, nor one given no
// words (of a person the reader hid — MessageList.tsx).
import { useEffect, useRef, useState } from "react";

import { conversationLine } from "./conversationLine";
import { useLive } from "./liveBus";
import type { ShownMessage } from "./Message";
import { worded } from "./SystemLine";
import { wordsSaid } from "./wordsSaid";
import { useMyPref } from "./myPrefs";
import { useRetold } from "./useRetold";
import type { Words } from "./words";

/** What was done, told to a screen reader alone (act.ts's sayAloud): a message pinned, a conversation marked unread or
 * read. The same said again is told again. */
export function ToldAloud() {
  const [told, setTold] = useState("");
  useLive((event) => event.type === "aloud" && setTold((now) => (now === event.words ? `${now}\u00a0` : String(event.words))));
  return <div className="m-said-aloud" aria-live="polite">{told}</div>;
}

/** A message as it is read out: whose it is and its words, a line the messenger wrote in the reader's own language as it
 * is shown, the conversation it is in named with no "#" where that is an agent's code channel. */
export function aloudWords(t: Words, message: ShownMessage, names: Record<string, string>, place: { name: string; code?: boolean }): string {
  const who = message.name;
  const { subtype, text, user, room, frozen, agentViews: agent_views, canvas_title, editors, retention_days, inviter } = message;
  const line = conversationLine(t, { ...message.fields, subtype, text, user, room, frozen, agent_views, canvas_title, editors, retention_days, inviter, named: place.name }, names[user] ?? who);
  if (line === undefined) return `${who}: ${wordsSaid(worded(t, names, message), names)}`;
  return place.code ? line.replace(`#${place.name}`, () => place.name) : line;
}

export function SaidAloud({ newest }: { newest: { ts: string; mine: boolean; words: string } | null }) {
  const on = useMyPref("reader_new_messages") !== "false";
  const seen = useRef<string | null>(null);
  const [said, setSaid] = useState<{ ts: string; words: string } | null>(null);
  useEffect(() => {
    if (!newest) return;
    const before = seen.current;
    seen.current = newest.ts;
    if (before !== null && newest.ts > before && !newest.mine && on && newest.words) setSaid({ ts: newest.ts, words: newest.words });
  }, [newest?.ts]);
  // Taken back or edited, maybe while the line was down, what it said is read out no more.
  useRetold((_, ts) => ts === said?.ts, () => setSaid(null));
  return <div className="m-said-aloud" aria-live="polite">{on ? said?.words : ""}</div>;
}
