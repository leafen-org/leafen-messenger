// The messages a message forwards, from the Web API's share attachments: whose
// each is, where and when it was written, what it says, and what it forwarded
// in turn.
import { cardsOf } from "./kit/MessageKit";
import type { SharedOriginal, ShownMessage } from "./Message";
import type { ShownFile } from "./MessageFiles";

type Card = Record<string, unknown>;
const cardsIn = (attachments: unknown): Card[] => (Array.isArray(attachments) ? (attachments as Card[]).filter((one) => one?.is_share === true) : []);
const filesOn = (card: Card) => new Set(Array.isArray(card.files) ? (card.files as { id?: string }[]).map((file) => String(file.id)) : []);

// The picture an app gave the message, its name being the card's.
function under(share: Card): SharedOriginal["under"] {
  const image = typeof share.author_icon === "string" ? share.author_icon : undefined, emoji = typeof share.author_icon_emoji === "string" ? share.author_icon_emoji : undefined;
  return image || emoji ? { image, emoji } : undefined;
}

/** The messages a message's attachments carry, their files those of the message (files) each names. */
export function sharedOf(attachments: unknown, files: ShownFile[]): SharedOriginal[] {
  return cardsIn(attachments).map((share) => {
    const blocks = (Array.isArray(share.message_blocks) ? (share.message_blocks[0] as { message?: { blocks?: unknown } })?.message?.blocks : undefined) ?? share.blocks;
    const carried = sharedOf(share.attachments, files);
    return {
      channelID: String(share.channel_id ?? ""),
      channelName: typeof share.channel_name === "string" ? share.channel_name : undefined,
      ts: String(share.ts ?? ""),
      author: String(share.author_id ?? ""),
      authorName: String(share.author_name ?? ""),
      text: String(share.text ?? ""),
      blocks,
      private: share.is_private === true,
      brought: typeof share.from_url === "string",
      reply: share.is_reply_unfurl === true,
      cards: cardsOf(share.attachments),
      contact: contactOf(share.attachments),
      under: under(share),
      files: files.filter((file) => filesOn(share).has(file.id)),
      ...(carried.length > 0 && { carried }),
    };
  });
}

/** The files shown with a message forwarded, not again with the one that forwards it. */
export function shownInShares(attachments: unknown): Set<string> {
  return new Set(cardsIn(attachments).flatMap((one) => [...filesOn(one), ...shownInShares(one.attachments)]));
}

/** Someone's contact a message shares: by their ID here, when this server knows them. */
export function contactOf(attachments: unknown): ShownMessage["contact"] {
  const card = Array.isArray(attachments) ? (attachments as Record<string, unknown>[]).find((one) => one?.is_contact === true) : undefined;
  if (!card) return undefined;
  return { id: typeof card.author_id === "string" ? card.author_id : undefined, name: String(card.author_name ?? ""), org: String(card.author_subname ?? "") };
}

/** Whether a message is a reply in a thread, sent to its conversation as well or not. */
export const isReply = (message: Pick<ShownMessage, "thread" | "ts">) => Boolean(message.thread) && message.thread !== message.ts;
