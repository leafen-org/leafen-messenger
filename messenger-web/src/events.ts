// What the live line says, applied to the open screen: new, changed and
// deleted messages, replies, reactions, pins, saves, and changes to the
// conversations themselves (made, renamed, joined, left, read elsewhere).
import type { Dispatch, SetStateAction } from "react";

import type { MessageChangedEvent, MessageDeletedEvent } from "./chatWire.generated";
import type { PinEvent } from "./pinsWire.generated";
import type { ReactionEvent } from "./reactionsWire.generated";
import type { StarEvent } from "./starsWire.generated";
import { skinToneFrom } from "./emoji";
import { dropAlone, keepAlone } from "./aloneLines";
import { addToPage } from "./keptPages";
import { codeChannelsOf } from "./codeChannels";
import { withCodeEvent } from "./codeStates";
import { personOfBot } from "./botPeople";
import { cardsOf } from "./kit/MessageKit";
import { previewsOf } from "./LinkPreview";
import { broadcast, useLive } from "./liveBus";
import { editedShown, shownOf, withRepliesOf, type RawChannel, type RawMessage } from "./raw";
import type { Conversation, Person, ShownMessage } from "./Frame";
import { pressedSince, pressKeys } from "./inTurn";
import { inviteesGone, withWhoCame } from "./invitees";
import type { LiveEvent } from "./live";
import type { ShownReaction } from "./Message";
import { mentions } from "./mrkdwn";
import { isNews } from "./quietLines";
import type { UnreadCounts } from "./unreadCounts";
import { hidesNow } from "./hidePeople";
import { broadcastsHere } from "./useNotifyPrefs";
import { watching } from "./seen";
import { backIn, type ChangeMessages, type ChangeThread } from "./useMessageChange";

// The settings the people read are written by: how names show, and what profiles do.
const SHOWS_PEOPLE = new Set(["display_real_names", "display_real_names_in_mentions", "display_email_addresses", "display_phone_numbers", "allow_display_pronouns", "profile_hidden"]);

export type EventScope = {
  current: () => Conversation | null;
  known: (channel: string) => boolean;
  me: Person | null;
  shown: (raw: RawMessage) => ShownMessage;
  change: (ts: string, how: (message: ShownMessage) => ShownMessage | null) => void;
  setCurrent: Dispatch<SetStateAction<Conversation | null>>;
  setThread: ChangeThread;
  setMessages: ChangeMessages;
  // A new message put below the newest shown (unless newer are still to read).
  append: (message: ShownMessage) => void;
  // What waits unread everywhere, the App's alone.
  counts: UnreadCounts | null;
  // The counts read again soon; how far the reader read a conversation.
  recount?: () => void;
  readTo?: (channel: string) => string | undefined;
  // A conversation (and a person not known yet) read again alone soon,
  // each once for a burst; a change said in full made without reading.
  touchChannel: (channel?: string, user?: string) => void;
  patchChannel: (id: string, how: (channel: RawChannel) => RawChannel) => void;
  // A conversation's messages of before changed at once: read again.
  historyChanged: (channel: string) => void;
  // Marked unread from a time on, so many unread, or read to its end, here or in another window.
  marked: (channel: string, after: string, unread: number) => void;
  // Where the reader read a conversation to; every one to its end ("").
  setRead: (channel: string, ts?: string) => void;
  loadPins: (channel: string) => Promise<void>;
  // Everything read anew: the workspace changed as a whole.
  reload: () => void;
  loadSaved: () => Promise<void>;
  drafts: (event: LiveEvent) => void;
  todos: (event: LiveEvent) => void;
  // The reader's sidebar sections changed (in another window too).
  sections: () => void;
  // The reader's activity changed: how many items are unread.
  activity: (event: LiveEvent) => void;
  // One of the reader's other preferences changed (in another window too).
  prefs: (event: LiveEvent) => void;
  // Whether a conversation stays unread though it is before the reader: marked so, or its line not seen.
  holds?: (channel: string) => boolean;
};

// Whether a message is a reply that stays in its thread (not also sent to
// the channel), which the channel's view leaves out.
function inThreadOnly(raw: { ts: string; thread_ts?: string; subtype?: string }): boolean {
  return Boolean(raw.thread_ts) && raw.thread_ts !== raw.ts && raw.subtype !== "thread_broadcast";
}

/** The reactions with one person's put on, or taken off. The count moves with who reacted alone: what the reader
 * pressed is drawn at once and told again by the live line, and is counted once. */
export function reacted(reactions: ShownReaction[] | undefined, name: string, user: string, add: boolean): ShownReaction[] {
  const now = reactions ?? [];
  const found = now.find((reaction) => reaction.name === name);
  if (!found) return add ? [...now, { name, users: [user], count: 1 }] : now;
  if (found.users.includes(user) === add) return now;
  const users = add ? [...found.users, user] : found.users.filter((who) => who !== user), count = found.count + (add ? 1 : -1);
  return count > 0 ? now.map((reaction) => (reaction === found ? { ...found, users, count } : reaction)) : now.filter((reaction) => reaction !== found);
}

/** What this screen says of a thread of the open conversation: read to its newest reply, or followed or
 * not from now on; whether it was such. */
function ofThread(event: LiveEvent, change: EventScope["change"]): boolean {
  if (event.type === "thread_seen") change(String(event.thread_ts), (old) => (old.threadUnread ? { ...old, threadUnread: undefined, threadRead: String(event.ts) } : old));
  // Marked unread from after that time on; it is followed from then on.
  else if (event.type === "thread_waits") change(String(event.thread_ts), (old) => ({ ...old, threadUnread: true, threadRead: String(event.ts), followed: true }));
  else if (event.type === "thread_followed") change(String(event.thread_ts), (old) => ({ ...old, followed: event.on === true, ...(event.on === true ? {} : { threadUnread: undefined }) }));
  else return false;
  return true;
}

/** The conversation an event of a message is of. */
export const placeOf = (event: LiveEvent): string => {
  const item = event.item as { channel?: string } | undefined;
  return typeof event.channel === "string" ? event.channel : item?.channel ?? "";
};

/** What an event does to messages, each by its time, wherever they show — the conversation, its thread, the threads'
 * page, the unreads —: one edited, written on by an app, deleted, reacted to, pinned, kept or replied to (me: the reader). */
export function doneTo(event: LiveEvent, me: string): [ts: string, how: Parameters<EventScope["change"]>[1]][] {
  if (event.type === "message" && event.subtype === "message_changed") {
    // An edit, or its link previews coming or going (no edit: no "edited"),
    // or its files' bytes come from elsewhere (a bridged channel's).
    const message = (event as unknown as MessageChangedEvent).message as RawMessage;
    const { text = "", blocks, attachments, assistant_app_thread: talk, room, hidden_by: hiddenBy } = message;
    const files = Array.isArray(message.files) ? { files: shownOf(message, {}).files } : {};
    return [[message.ts, (old) => ({
      ...old, text, blocks, edited: editedShown(message), hidden: Boolean(hiddenBy), previews: previewsOf(attachments), cards: cardsOf(attachments),
      codeChannels: codeChannelsOf(attachments), talk, room, ...files,
      // One more said by a line there: who else updated a canvas, another tab an agent added.
      editors: message.editors, canvas_title: message.canvas_title, agentViews: message.agent_views,
    })]];
  }
  // What an app adds to a message it is writing: its words go on from
  // where they ended. Behind, it comes whole with its next writing down.
  if (event.type === "message_stream") {
    const { block = 0, from = 0, text = "" } = event as { block?: number; from?: number; text?: string };
    return [[String(event.ts ?? ""), (old) => {
      const blocks = Array.isArray(old.blocks) ? (old.blocks as { type?: string; text?: string }[]) : [];
      const had = blocks[block]?.text ?? "";
      if (had.length !== from) return old;
      return { ...old, text: old.text + text, blocks: blocks.map((one, at) => (at === block ? { ...one, text: had + text } : one)) };
    }]];
  }
  if (event.type === "message" && event.subtype === "message_deleted") {
    const { deleted_ts: gone, thread } = event as unknown as MessageDeletedEvent;
    const it: ReturnType<typeof doneTo> = [[gone, (old) => ((old.replyCount ?? 0) > 0 ? { ...old, subtype: "tombstone", text: "", reactions: [] } : null)]];
    // A reply: its thread counts it no more.
    return thread ? [...it, [thread.ts, (old) => withRepliesOf(old, thread as RawMessage)]] : it;
  }
  if (event.type === "message" && typeof event.ts === "string") {
    const raw = event as unknown as RawMessage;
    if (raw.is_ephemeral || !raw.thread_ts || raw.thread_ts === raw.ts) return [];
    const user = raw.user ?? personOfBot(raw.bot_id), own = user === me;
    // A reply counts in its thread, also sent to the conversation or not.
    return [[raw.thread_ts, (parent) => {
      // Read with it in already, it isn't counted again.
      if (Number(parent.latestReply ?? 0) >= Number(raw.ts)) return parent;
      // One the reader began, answered or is called in is followed, unless they said otherwise.
      const followed = own || parent.followed || mentions(raw.text ?? "", me, false) || (parent.followed === undefined && parent.user === me);
      return {
        ...parent,
        replyCount: (parent.replyCount ?? 0) + 1,
        replyUsers: [...new Set([...(parent.replyUsers ?? []), user])],
        latestReply: raw.ts,
        followed,
        ...(own ? { threadUnread: undefined, threadRead: raw.ts } : followed ? { threadUnread: true } : {}),
      };
    }]];
  }
  if (event.type === "reaction_added" || event.type === "reaction_removed") {
    const { ts } = (event as unknown as ReactionEvent).item, add = event.type === "reaction_added";
    return ts ? [[ts, (old) => ({ ...old, reactions: reacted(old.reactions, String(event.reaction), String(event.user), add) })]] : [];
  }
  if (event.type === "pin_added" || event.type === "pin_removed") {
    const ts = (event as unknown as PinEvent).item.message?.ts, by = event.type === "pin_added" ? String(event.user) : undefined;
    return ts ? [[ts, (old) => ({ ...old, pinnedBy: by })]] : [];
  }
  if (event.type === "star_added" || event.type === "star_removed") {
    const ts = (event as unknown as StarEvent).item.message?.ts, saved = event.type === "star_added";
    return ts ? [[ts, (old) => ({ ...old, saved })]] : [];
  }
  return [];
}

/** Hears it for the App's conversation, whose own events come from the server alone. */
export function useThreadMarks(current: { current: { id: string } | null }, change: EventScope["change"]) {
  useLive((event) => void (event.channel === current.current?.id && ofThread(event, change)));
}

/** What the reader pressed on or off, told back by the live line: its key, and which. */
function ownPress(event: LiveEvent, me: string): [key: string, on: boolean] | null {
  if (event.user !== me) return null;
  if (event.type === "file_reaction") return [pressKeys.onCanvas(String(event.file_id), String(event.anchor), String(event.name)), event.added === true];
  if (event.type === "reaction_added" || event.type === "reaction_removed") {
    const { item, reaction } = event as unknown as ReactionEvent;
    return [pressKeys.reaction(item.channel, item.ts, reaction), event.type === "reaction_added"];
  }
  const key = event.type === "star_added" || event.type === "star_removed" ? pressKeys.saved : event.type === "pin_added" || event.type === "pin_removed" ? pressKeys.pinned : null;
  const { channel, message } = (event as unknown as StarEvent).item ?? {};
  return key && channel && message ? [key(channel, message.ts), event.type.endsWith("_added")] : null;
}

export function onLiveEvent(event: LiveEvent, scope: EventScope): void {
    const own = scope.me && ownPress(event, scope.me.id);
    if (own && pressedSince(...own)) return;
    // Whatever listens beside the App hears every event too.
    broadcast(event);
    applyLive(event, scope);
}

/** What one event does to the screen: to the conversation open in a scope —
 * the App's, or a split view's beside it, whose scope leaves what all
 * conversations share to the App's — and to what is known of them all. */
export function applyLive(event: LiveEvent, scope: EventScope): void {
    if (event.type === "pref_change" && event.name === "preferred_skin_tone") {
      skinToneFrom(event.value);
      return;
    }
    if (event.type === "pref_change") {
      scope.prefs(event);
      // Names shown otherwise by the reader's own choice: written again.
      if (event.name === "names_author" || event.name === "names_mention") scope.reload();
      // One hidden calls on the reader nowhere, on what they wrote before too: the badges are counted again.
      if (event.name === "hidden_users") scope.recount?.();
      return;
    }
    if (event.type === "channel_sections_changed") {
      scope.sections();
      return;
    }
    if (event.type === "activity_changed") {
      scope.activity(event);
      return;
    }
    if (event.type === "draft_update" || event.type === "draft_delete" || event.type === "drafts_changed") {
      scope.drafts(event);
      return;
    }
    if (event.type === "todo_changed" || event.type === "todo_removed") {
      scope.todos(event);
      return;
    }
    const open = scope.current();
    const channel = typeof event.channel === "string" ? event.channel : "";
    if (open && placeOf(event) === open.id) for (const [ts, how] of doneTo(event, scope.me?.id ?? "")) scope.change(ts, how);
    if (event.type === "message" && event.subtype === "message_changed") {
      const message = (event as unknown as MessageChangedEvent).message as RawMessage;
      // A reply sent to its channel after it was written, or taken out of it: there, or no longer.
      const before = (event as unknown as MessageChangedEvent).previous_message as RawMessage | undefined;
      if (message.thread_ts && message.thread_ts !== message.ts && before && (before.subtype ?? "") !== (message.subtype ?? "") && open?.id === channel) {
        const shown = scope.shown(message);
        scope.change(message.ts, (old) => ({ ...old, subtype: shown.subtype }));
        scope.setMessages((now) => (shown.subtype === "thread_broadcast" ? backIn(now, shown) : now.filter((one) => one.ts !== shown.ts)));
      }
      return;
    }
    if (event.type === "message_stream") return;
    // Deleted under its people: they start anew from what is left.
    if (event.type === "workspace_deleted") return window.location.assign(import.meta.env.BASE_URL);
    // Someone only invited came, or their invitation was taken back: who came
    // stands where they did, nothing read again.
    const gone = inviteesGone(event);
    if (gone) {
      scope.setMessages((now) => withWhoCame(now, gone));
      scope.setThread((now) => withWhoCame(now, gone));
      scope.setCurrent((now) => withWhoCame(now, gone));
      return;
    }
    if (event.type === "workspace_changed" || event.type === "team_rename" || event.type === "team_icon_change") return scope.reload();
    // Names, or what profiles show, shown otherwise (admin › settings): the people are read again.
    if (event.type === "team_pref_change" && SHOWS_PEOPLE.has(String(event.name))) return scope.reload();
    if (open?.id === channel && ofThread(event, scope.change)) return;
    if (event.type === "ephemeral_gone") return dropAlone(String(event.ts ?? ""));
    // A file deleted leaves every message it was on.
    if (event.type === "file_deleted") {
      const gone = String(event.file_id ?? "");
      const drop = (list: ShownMessage[]) => list.map((one) => (one.files?.some((file) => file.id === gone) ? { ...one, files: one.files.filter((file) => file.id !== gone) } : one));
      scope.setMessages(drop);
      scope.setThread((open) => (open ? { ...open, parent: drop([open.parent])[0]!, replies: drop(open.replies) } : open));
      return;
    }
    if (event.type === "message" && event.subtype === "message_deleted") {
      const { deleted_ts: gone, deleted_user: user, deleted_subtype: subtype, thread } = event as unknown as MessageDeletedEvent;
      // One that waited unread waits no more.
      const waited = isNews({ user, subtype }, scope.me?.id) && !inThreadOnly({ ts: gone, thread_ts: thread?.ts, subtype }) && Number(gone) > Number(scope.readTo?.(channel) ?? 0);
      if (waited && scope.counts?.of(channel) && scope.counts.gone(channel)) scope.recount?.();
      return;
    }
    if (event.type === "message" && typeof event.ts === "string") {
      const raw = event as unknown as RawMessage;
      // A conversation the sidebar doesn't know yet: a new group direct
      // message, say.
      // So is someone met for the first time, in a channel shared with their
      // organization.
      if (channel) scope.touchChannel(scope.known(channel) ? undefined : channel, typeof event.user === "string" ? event.user : undefined);
      // Words for the reader alone: shown where they were said, counted nowhere.
      if (raw.is_ephemeral) return keepAlone(channel, scope.shown(raw), raw.thread_ts);
      if (raw.subtype === "channel_topic" && open?.id === channel) {
        scope.setCurrent((now) => (now?.kind === "channel" ? { ...now, topic: raw.topic ?? "" } : now));
      }
      if (open && open.id === channel) {
        const message = scope.shown(raw);
        // A reply stands in its thread; one also sent to the conversation there too.
        if (raw.thread_ts && raw.thread_ts !== raw.ts)
          scope.setThread((now) =>
            now && now.parent.ts === raw.thread_ts && !now.replies.some((r) => r.ts === message.ts)
              ? { ...now, replies: [...now.replies, message] }
              : now,
          );
        if (!inThreadOnly(raw)) scope.append(message);
      } else if (!inThreadOnly(raw)) addToPage(channel, scope.shown(raw));
      // It is the conversation's newest message now.
      if (!inThreadOnly(raw)) {
        scope.patchChannel(channel, (old) => (Number(old.latest_ts ?? 0) < Number(raw.ts)
          ? { ...old, latest_ts: raw.ts, ...(old.is_open === false && !old.record_channel ? { is_open: true } : {}) } : old));
      }
      // Unread until the reader sees it: the list of a conversation before
      // them says so as it draws it (seen.ts).
      if (isNews(raw, scope.me?.id) && !inThreadOnly(raw) && (!watching(channel) || scope.holds?.(channel))) {
        const named = Boolean(scope.me && !hidesNow(raw.user) && mentions(raw.text ?? "", scope.me.id, broadcastsHere(channel)));
        if (scope.counts?.came(channel, event.ts, named)) scope.recount?.();
      }
      return;
    }
    if (event.type === "reaction_added" || event.type === "reaction_removed") return;
    if (event.type === "pin_added" || event.type === "pin_removed") return open && placeOf(event) === open.id ? void scope.loadPins(open.id) : undefined;
    if (event.type === "star_added" || event.type === "star_removed") {
      const item = (event as unknown as StarEvent).item;
      // A conversation starred (or not): its place in the sidebar.
      if (item.type !== "message" && item.channel) {
        const on = event.type === "star_added";
        scope.patchChannel(item.channel, (old) => ({ ...old, is_starred: on }));
        return;
      }
      void scope.loadSaved();
      return;
    }
    if (event.type === "channel_rename" || event.type === "group_rename") {
      const renamed = event.channel as { id?: string; name?: string };
      scope.setCurrent((now) => (now?.kind === "channel" && now.id === renamed.id ? { ...now, name: renamed.name ?? now.name } : now));
      if (renamed.id && renamed.name) {
        const name = renamed.name;
        scope.patchChannel(renamed.id, (old) => ({ ...old, name }));
      }
    } else if (event.type.endsWith("_archive") || event.type.endsWith("_unarchive")) {
      const archived = event.type.endsWith("_archive");
      // A copy of another server's channel, cut off from it, is frozen: shared no more, never brought back; one its keeper archived comes back as that has it.
      const frozen = archived && event.is_frozen === true, byHost = archived && event.is_archived_by_host === true;
      scope.setCurrent((now) => (now?.kind === "channel" && now.id === channel ? { ...now, archived, frozen: frozen || byHost } : now));
      if (channel) scope.patchChannel(channel, (old) => ({ ...old, is_archived: archived, is_archived_by_host: byHost, ...(frozen ? { is_frozen: true, is_ext_shared: false } : {}) }));
    } else if (event.type === "channel_rules_changed" && typeof event.nobody_more_by_host === "boolean") {
      const nobody = event.nobody_more_by_host;
      if (channel) scope.patchChannel(channel, (old) => ({ ...old, nobody_more_by_host: nobody }));
    } else if (event.type === "mpim_rename") {
      // A group direct message named, or its name taken away.
      const renamed = event.channel as { id?: string; name?: string };
      if (renamed.id) scope.patchChannel(renamed.id, (old) => ({ ...old, name: renamed.name || undefined }));
    } else if (/^(channel_converted_to_p(rivate|ublic)|channel_deleted|group_deleted|channel_(un)?shared|channel_members_changed)$/.test(event.type)) {
      // Private, public, shared with another organization or no more, fewer in it, or gone now: read again (gone for those not in it).
      scope.touchChannel(channel);
    } else if (event.type === "group_converted_to_channel") {
      // A group direct message made a private channel: read again, and the
      // open one shown as the channel it is now.
      scope.touchChannel(channel);
      const name = String(event.name ?? "");
      scope.setCurrent((now) => (now?.kind === "group" && now.id === channel ? { kind: "channel", id: channel, name, members: now.people.length + 1 } : now));
    } else if (event.type === "channel_left" || event.type === "group_left") {
      scope.touchChannel(channel);
      // What they saved there is theirs to read no more, where they can't read it.
      void scope.loadSaved();
      // Out of the open public channel without leaving it here (a temporary
      // membership over, another window's leave): it shows as it would
      // opened anew, not joined — its join card in place of the box.
      if (event.type === "channel_left") {
        scope.setCurrent((now) => (now?.kind === "channel" && now.id === channel && now.member !== false ? { ...now, member: false } : now));
      }
    } else if (event.type === "channel_joined") {
      // In it for good now (a temporary membership kept): read again.
      scope.touchChannel((event.channel as { id?: string } | undefined)?.id);
    } else if (event.type === "channel_created" || event.type === "im_created") {
      // A direct message begun by someone else stands on the list at once, before anything is said in it.
      const made = event.channel as { id?: string } | undefined;
      scope.touchChannel(made?.id);
    } else if (event.type === "member_joined_channel" || event.type === "member_left_channel") {
      scope.touchChannel(channel, typeof event.user === "string" ? event.user : undefined);
      // The reader joined the channel open here in another window: its box in place of the join card.
      if (event.type === "member_joined_channel" && event.user === scope.me?.id) {
        // What they saved there, in it before, is theirs to read again.
        void scope.loadSaved();
        // Put there by another, it calls on them until they look, nothing in it unread.
        if (event.inviter && event.inviter !== event.user && !watching(channel)) scope.counts?.say(channel, scope.counts.of(channel), 1);
        scope.setCurrent((now) => (now?.kind === "channel" && now.id === channel && now.member === false ? { ...now, member: true } : now));
      }
    } else if (event.type === "agent_channel_changed" || (event.type === "agent_session" && !event.thread_ts)) {
      // How a code channel's work stands, or its pull request.
      scope.patchChannel(channel || String(event.channel_id), (old) => withCodeEvent(old, event));
    } else if (/^(im|mpim|code_channel)_(open|close)$/.test(event.type) && channel) {
      // Hidden from the sidebar, or opened again, here or on another screen;
      // one made just now, not known here yet, read.
      if (event.type.endsWith("_open") && !scope.known(channel)) scope.touchChannel(channel);
      else scope.patchChannel(channel, (old) => ({ ...old, is_open: event.type.endsWith("_open") }));
    } else if (event.type.endsWith("_history_changed") && channel) {
      scope.historyChanged(channel);
      if (scope.counts?.of(channel)) scope.recount?.();
    } else if (event.type === "all_marked") {
      scope.counts?.none();
      scope.setRead("");
    } else if (event.type === "all_unmarked") {
      // Taken back: how far each had been read is read anew.
      scope.reload();
    } else if (event.type.endsWith("_marked") && channel) {
      // Read up to where it was marked: what is left after it (some, when
      // a message was marked unread).
      const left = typeof event.unread_count_display === "number" ? event.unread_count_display : 0;
      scope.counts?.say(channel, left, left === 0 ? 0 : undefined);
      // Opened again, it opens from there.
      if (typeof event.ts === "string") scope.setRead(channel, event.ts);
      // Gone back there by the reader, or read to its end, wherever they did.
      if (left === 0 || event.back === true) scope.marked(channel, String(event.ts), left);
    }
}
