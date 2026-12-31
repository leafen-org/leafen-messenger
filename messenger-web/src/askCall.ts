// Asking before words that call everyone — @channel, @here, @everyone — go to
// a channel of six or more: whatever way they go — a conversation's box or a
// thread's, now or at a time, or a draft sent — it asks mayCallAll first. The
// workspace says how often (관리 › 설정 및 권한 › 권한): each time, the first of a
// day, once, or never. What an agent or an app sends is asked of no one, and who
// may call at all is the channel's rules'. Nothing is asked of a sent message
// changed, which tells no one, nor of the words over what is forwarded or
// shared, which call none but people (callsHere, useSuggestions.tsx).
import { callMethod } from "./api";
import { channelKnownNow, channelPlacedNow, isDirect } from "./channelNames";
import { callsMadeIn } from "./channelRules";
import { prefNow, setMyPref } from "./myPrefs";
import { oneAsk } from "./oneAsk";
import { EVERY, rulesOf } from "./workspaceRules";

const LARGE = 6;
const ASKED_ON = "at_channel_warned";

/** What is asked: the calls ("@channel"), the channel's name and how many are in it; later: they go at a time. */
export type CallAsked = { calls: string[]; name: string; members: number; later: boolean };

const asking = oneAsk<CallAsked>("ask_call_all");
export const answerCall = asking.answered;

const today = () => {
  const now = new Date();
  return [now.getFullYear(), String(now.getMonth() + 1).padStart(2, "0"), String(now.getDate()).padStart(2, "0")].join("-");
};

/** The calls on everyone in a message's text, each once. */
const callsIn = (text: string) => [...new Set([...text.matchAll(/<!(here|channel|everyone)(?:\|[^>]*)?>/g)].map((found) => found[1]!))];

// A channel's name and how many are in it, asked for where the workspace's reading hasn't it.
async function known(channel: string): Promise<{ name: string; members: number }> {
  const now = channelKnownNow(channel);
  if (now) return now;
  // quiet: one that can't be read refuses what is sent there itself.
  const answer = await callMethod("conversations.info", { channel, include_num_members: "true" });
  return answer.ok ? { name: answer.channel.name ?? "", members: answer.channel.num_members ?? 0 } : { name: "", members: 0 };
}

/** Whether words may go to a conversation: asked where they call everyone in a large channel. */
export async function mayCallAll(text: string, channel: string, later = false): Promise<boolean> {
  const said = callsIn(text), often = rulesOf(channelPlacedNow(channel) || EVERY).callWarning;
  if (said.length === 0 || often === "never" || isDirect(channel)) return true;
  const asked = prefNow(ASKED_ON);
  if ((often === "once" && asked) || (often === "daily" && asked === today())) return true;
  const place = await known(channel);
  if (place.members < LARGE) return true;
  // One the writer may not make there goes as its words, calling no one.
  const calls = await callsMadeIn(channel, said);
  if (calls.length === 0) return true;
  const goes = await asking.ask({ ...place, calls: calls.map((one) => `@${one}`), later });
  if (goes && often !== "always") void setMyPref(ASKED_ON, today());
  return goes;
}
