// A message edited in place: the box a message is written in, in the place of
// its words and files, holding both (its formatting tools above; +, Aa and
// emoji below; Cancel and Save on the right), Enter saving and Esc leaving it
// as it was. A file taken out of it comes off the message, and stays its
// owner's. A reply can be sent to its channel too as it is saved.
import { useMemo } from "react";

import { leavesBox } from "./boxWords";
import { useCallable } from "./callable";
import { AT, ChannelWords, useChannelLocked } from "./channelMark";
import { channelNameNow } from "./channelNames";
import { Composer } from "./Composer";
import { FailedLine } from "./FailedLine";
import { canonical } from "./joinedWords";
import type { ShownMessage } from "./Message";
import type { ShownFile } from "./MessageFiles";
import { richBlocks } from "./richtext";
import type { MessageEdits } from "./useBoxSend";
import type { WaitingFile } from "./waitingFiles";
import type { Words } from "./words";

/** A refused edit's words, files and why, back in the box. */
export type RefusedEdit = { text: string; blocks?: string; files: WaitingFile[]; also: boolean; why: string };

/** Its words as the box is given them: said without rich text, as they are. */
const written = ({ text, blocks }: { text: string; blocks?: unknown }) =>
  richBlocks(blocks).length > 0 || !text ? blocks : [{ type: "rich_text", elements: [{ type: "rich_text_section", elements: [{ type: "text", text }] }] }];
/** Whether the box still holds a message's words as they were. */
export const wordsAsWere = (message: ShownMessage, blocks?: string) => canonical(blocks ? JSON.parse(blocks) : null) === canonical(written(message) ?? null);

/** A message's files as the box holds those there already. */
const inBox = (files: ShownFile[] = []): WaitingFile[] => files.map(({ id, name, size, title, alt, mimetype, url, clip }) => ({
  id, name, size, title, alt_txt: alt, mimetype, url, picked: true,
  ...(clip && { media: { subtype: `slack_${clip.kind}`, duration_ms: clip.duration, audio_wave_samples: clip.samples } }),
}));

export function MessageEditor(props: {
  t: Words;
  language: string;
  message: ShownMessage;
  names: Record<string, string>;
  refused?: RefusedEdit;
  // The channel it is offered to be sent to.
  to?: string;
  onSave: MessageEdits;
  onCancel: () => void;
}) {
  const { t, message, refused } = props;
  const blocks = written(refused ? { text: refused.text, blocks: refused.blocks && JSON.parse(refused.blocks) } : message);
  const { to = "" } = props;
  const locked = useChannelLocked(to);
  const also = to && <ChannelWords said={t("alsoSend", { channel: AT })} name={channelNameNow(to) ?? ""} locked={locked} />;
  const everyone = useMemo(() => Object.entries(props.names).map(([id, name]) => ({ id, name })), [props.names]);
  const people = useCallable(everyone);
  return (
    <div className="m-edit" onKeyDown={(event) => leavesBox(event) && (event.preventDefault(), props.onCancel())}>
      {refused && <FailedLine t={t} why={refused.why} edit onClose={props.onCancel} />}
      <Composer t={t} language={props.language} people={people} names={props.names} draft={blocks} draftFiles={refused?.files ?? inBox(message.files)}
        placeholder={t("editPlaceholder")} startsAlso={refused?.also} inlineEdit={{ onSave: props.onSave, onCancel: props.onCancel, also }} />
    </div>
  );
}
