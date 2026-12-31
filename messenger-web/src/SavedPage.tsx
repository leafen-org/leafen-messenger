// 저장됨: a page of its own in the conversation's place — the files the reader
// saved, then the messages, each under the conversation it was said in, read on
// a page at a time as the list's end comes into view —, read again as it is
// opened.
import { useEffect } from "react";

import { AlikePlace, AT, ChannelWordsOf } from "./channelMark";
import { useChannelArchived } from "./channelNames";
import type { Conversation } from "./Frame";
import { Message, type MessageActions, type ShownMessage } from "./Message";
import { ReadEnd } from "./ReadEnd";
import type { Read } from "./useRead";
import { SavedFiles } from "./SavedFiles";
import type { Words } from "./words";

/** The conversation what follows was said in: an archived one keeps what was saved there, and says it is one by its mark. */
function Where({ id, name }: { id: string; name: string }) {
  return <div className="m-list-where"><ChannelWordsOf id={id} said={`# ${AT}`} name={name} archived={useChannelArchived(id)} /><AlikePlace id={id} /></div>;
}

export function SavedPage(props: {
  t: Words;
  language: string;
  names: Record<string, string>;
  saved: (ShownMessage & { channel: string; channelName: string })[];
  channelName: (id: string) => string | undefined;
  // What is done with each is done where it was said.
  actionsIn: (place: Conversation) => MessageActions;
  placeOf: (id: string) => Conversation | null;
  load: () => Promise<void>;
  read: Pick<Read<unknown>, "left" | "reading" | "why" | "next" | "again">;
}) {
  const { t, saved } = props;
  useEffect(() => void props.load(), []);
  // One the reader isn't in is a channel all the same.
  const placeOf = (item: (typeof saved)[number]): Conversation => props.placeOf(item.channel) ?? { kind: "channel", id: item.channel, name: item.channelName, members: 0, member: false };
  return (
    <>
      <div className="m-header">
        <span className="m-title">{t("saved")}</span>
      </div>
      <div className="m-messages">
        <SavedFiles t={t} none={saved.length === 0} />
        {saved.map((item) => (
          <div key={`${item.channel}-${item.ts}`}>
            <Where id={item.channel} name={props.channelName(item.channel) ?? item.channelName ?? ""} />
            <Message t={t} language={props.language} message={item} follows={false} actions={{ ...props.actionsIn(placeOf(item)), onThread: undefined }} names={props.names} />
          </div>
        ))}
        <ReadEnd t={t} read={props.read} words={t("savedItemsFailed")} />
      </div>
    </>
  );
}
