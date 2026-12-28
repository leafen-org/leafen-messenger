// What is done to the conversations the reader has — one renamed, starred,
// archived, opened or drawn before it is read — kept while any of them is
// being read, so an answer that was written before doesn't undo it
// (meanwhile.ts): the whole list (workspace.ts), those read again alone
// (useChannelRefresh.ts), and the one a window of details shows.
import { callMethod, type Answered, type Contracted } from "./api";
import { redone } from "./meanwhile";
import type { RawChannel } from "./raw";

export const channelChanges = redone<RawChannel[]>();

/** One conversation read (conversations.info), with what was done to it since it was asked for. */
export async function readConversation(channel: string, args: Record<string, string> = {}): Promise<Answered<Contracted["conversations.info"]>> {
  const reading = channelChanges.begin();
  const answer = await callMethod("conversations.info", { channel, ...args });
  const now = reading.end(answer.ok ? [answer.channel] : []).find((one) => one.id === channel);
  return answer.ok && now ? { ...answer, channel: now } : answer;
}
