// Who may post, answer in threads, call everyone, begin a huddle and change
// the tabs in a channel, and what the reader may there; and why a conversation
// only stays to be read: its people parted by an information barrier, whoever a
// direct message is with gone from the reader's workspaces, or its channel
// archived.
import { useEffect, useSyncExternalStore } from "react";

import { accountsChanged } from "./accountMay";
import { callMethod } from "./api";
import { channelFixedNow } from "./channelNames";
import type { ConversationPrefs, ConversationPrefsBot, ConversationRestricted } from "./conversationsWire.generated";
import { listen } from "./liveBus";
import { unheard } from "./unheard";

export type Who = ConversationRestricted;
type Stays = "" | "parted" | "left" | "archived";
export type Prefs = ConversationPrefs;
/** What a channel's members do themselves, each by its rule: off, it is left to those who manage the channel. */
export type MemberAct = "can_archive" | "can_invite_external" | "can_manage_workflows" | "can_set_purpose" | "can_set_topic" | "can_add_people";
// mayCall: which of @here, @channel and @everyone the reader makes there; the others go as their words.
// mayAct: which of what its members do themselves the reader does (can_archive, can_set_topic…, ChannelActs.tsx).
// mayTab: whether the reader changes its tabs, theirs alone who post there; what its folders hold is everyone's who does.
// mayRename: whether the reader gives it another name, its managers' to do: not offered until it is read.
// mayTakeOut: whether the reader takes its people and apps out of it, not offered until it is read either.
// bots: the workflows and apps its rules let post there, by their names.
// stays: why it only stays to be read, "" while it goes on.
// reacts: whether the messages there are reacted to: not where its people are parted, nor in a copy cut off from its keeper.
// mayReopen: whether direct messages that ended with another organization go on as the reader opens them again.
export type ChannelRules = {
  prefs: Prefs;
  mayPost: boolean;
  mayThread: boolean;
  mayTab: boolean;
  stays: Stays;
  reacts: boolean;
  mayReopen: boolean;
  mayCall: Record<string, boolean>;
  mayAct: Record<string, boolean>;
  mayRename: boolean;
  mayTakeOut: boolean;
  bots: ConversationPrefsBot[];
};

// Until they are read anyone may: the server says no to who may not.
export const ANYONE: ChannelRules = {
  prefs: {}, mayPost: true, mayThread: true, mayTab: true, stays: "", reacts: true, mayReopen: false, mayCall: {}, mayAct: {}, mayRename: false, mayTakeOut: false, bots: [],
};

// Those of the channels shown, read once for every part of the screen that
// goes by them — the messages, the tabs, the box, a thread — as the first of
// them shows it, and again as they change; what was read stays for the next.
type Kept = { rules: ChannelRules; shownBy: number; asked: number };
const kept = new Map<string, Kept>();
const drawn = new Set<() => void>();
const hear = (look: () => void) => (drawn.add(look), () => void drawn.delete(look));

/** How what a barrier keeps people from is refused. */
export const PARTED = "restricted_by_information_barrier";

function read(channel: string, one: Kept) {
  const turn = ++one.asked;
  void callMethod("conversations.rules", { channel }).then((answer) => {
    // quiet: what is known stands; the server says no to who may not.
    if (turn !== one.asked || !answer.ok) return;
    one.rules = {
      prefs: answer.prefs, mayPost: answer.may_post !== false, mayThread: answer.may_thread !== false, mayTab: answer.may_change_tabs !== false && answer.may_post !== false, stays: answer.stays ?? "",
      reacts: answer.stays !== "parted" && !answer.no_reactions, mayReopen: answer.may_reopen === true,
      mayCall: answer.may_call ?? {}, mayAct: answer.may_act ?? {}, mayRename: answer.may_rename === true, mayTakeOut: answer.may_take_out === true, bots: answer.bots ?? [],
    };
    drawn.forEach((look) => look());
  });
}

function follow(channel: string): () => void {
  const one = kept.get(channel) ?? { rules: ANYONE, shownBy: 0, asked: 0 };
  kept.set(channel, one);
  if (one.shownBy++ === 0) read(channel, one);
  return () => void one.shownBy--;
}

// Who manages one changes what they may there too. With no channel named, whom
// the barriers part may have changed anywhere; as the reader's own workspaces
// change, who has left them; and what each kind of account does (accountMay.ts).
listen((event) => {
  const changed = /^(channel_rules_changed|(channel|group)_(un)?archive)$/, moved = /^workspace_changed$/, back = /^(team_join|user_change)$/;
  const all = unheard(event, changed) || unheard(event, moved) || moved.test(event.type) || (event.type === "channel_rules_changed" && !event.channel) || accountsChanged(event);
  // Whoever left may be back.
  const met = back.test(event.type) || unheard(event, back);
  if (!all && !met && !changed.test(event.type)) return;
  for (const [channel, one] of kept) if (one.shownBy > 0 && (all || (met ? one.rules.stays === "left" : event.channel === channel))) read(channel, one);
});

/** Whether the reader does one of those there: anyone, until its rules say otherwise. */
export const acts = (rules: ChannelRules, act: MemberAct) => rules.mayAct[act] !== false;

/** Whether the reader says what a channel is about, its topic or its description: one in it, no guest, while it goes on. */
export const tells = (rules: ChannelRules, act: "can_set_topic" | "can_set_purpose", at: { guest: unknown; outside: boolean; archived?: boolean }) =>
  !at.guest && !at.outside && !at.archived && acts(rules, act);

/** The same of a channel shown now, where no hook runs. */
export const actsNow = (channel: string, act: MemberAct) => acts(kept.get(channel)?.rules ?? ANYONE, act) && !(act === "can_add_people" && channelFixedNow(channel));

/** What the reader may put at the top of a channel shown now, where no hook runs: a tab of its own, and what its folders hold. */
export function putsAtTopNow(channel: string): { tab: boolean; folder: boolean } {
  const { mayTab, mayPost, stays } = kept.get(channel)?.rules ?? ANYONE;
  return { tab: mayTab && !stays, folder: mayPost && !stays };
}

/** Whether the reader renames a channel shown now, where no hook runs. */
export const renamesNow = (channel: string) => Boolean(kept.get(channel)?.rules.mayRename);

/** Whether the reader takes others out of a channel shown now, where no hook runs. */
export const takesOutNow = (channel: string) => Boolean(kept.get(channel)?.rules.mayTakeOut);

/** Of some calls on everyone (here, channel, everyone), those the reader makes in a channel, asked for where it isn't
 * shown; all of them where that can't be read. */
export async function callsMadeIn(channel: string, calls: string[]): Promise<string[]> {
  const known = kept.get(channel)?.rules;
  // quiet: asked about once too often, never sent unasked.
  const answer = known && known !== ANYONE ? null : await callMethod("conversations.rules", { channel });
  const may = answer ? (answer.ok ? answer.may_call ?? {} : {}) : known!.mayCall;
  return calls.filter((one) => may[one] !== false);
}

/** A conversation's, asked for while it is shown; one not begun yet, by the person it would be with, has none. */
export function useChannelRules(conversation: string | undefined): ChannelRules {
  const channel = conversation?.startsWith("U") ? undefined : conversation;
  useEffect(() => (channel ? follow(channel) : undefined), [channel]);
  return useSyncExternalStore(hear, () => (channel ? kept.get(channel)?.rules : undefined) ?? ANYONE);
}

/** Whether the messages of a conversation are reacted to, for each of the many things drawn in it. */
export function useReacts(channel: string | undefined): boolean {
  return useSyncExternalStore(hear, () => (channel ? kept.get(channel)?.rules : undefined)?.reacts ?? true);
}

/** Why a conversation only stays to be read, as far as what shows it has asked: for each of the many things drawn in it.
 * One with someone who left keeps what is done to the messages there. */
export function useStays(channel: string | undefined): Exclude<Stays, "left"> {
  return useSyncExternalStore(hear, () => {
    const stays = channel ? kept.get(channel)?.rules.stays : undefined;
    return !stays || stays === "left" ? "" : stays;
  });
}
