// What the reader does to a message — react, open its thread, edit, delete,
// pin, save, forward — sent to the server, the screen changed at once and
// put back, saying why, when the server refuses it.
import { callMethod } from "./api";
import { decideShare } from "./connectDecide";
import { reacted } from "./events";
import { broadcast } from "./liveBus";
import type { Conversation, Person, ShownMessage } from "./Frame";
import { press, pressKeys } from "./inTurn";
import type { MessageActions } from "./Message";
import { toSlackText } from "./mrkdwn";
import { sayAlone } from "./remind";
import { picturesHere } from "./sendFiles";
import type { useTodos } from "./useTodos";
import { tellUnread } from "./leftMarks";
import { threadWaits, unreadFrom } from "./unreadMarks";
import { waitingArgs } from "./waitingFiles";
import { words } from "./words";

/** Changes a message where it shows; null takes it away. */
export type Change = (ts: string, how: (message: ShownMessage) => ShownMessage | null) => void;

// A message of a place of its own beside the open conversation (the split view's):
// its thread opened, one put back and one marked unread there.
export type InPlace = {
  openThread?: (ts: string) => void;
  putBack?: (message: ShownMessage) => void;
  unreadFrom?: (channel: string, ts: string) => { after: string; undo: () => void } | null;
};

export function messageActions(scope: {
  me: Person | null;
  open: () => Conversation | null;
  change: Change;
  // Puts a message taken away back where it stood, where the screen can: one
  // that can't takes it away once the server has.
  putBack?: (message: ShownMessage) => void;
  openThread: (ts: string) => void;
  loadSaved: () => Promise<void>;
  // The reader's to-dos, what a reminder set says, and the to-dos' page.
  todos: ReturnType<typeof useTodos>;
  onReminded: (due: Date) => void;
  // Says that a message was made a to-do — one saved moved there —, its to-do done or taken away, or that it was saved.
  onTodo: (what: "added" | "moved" | "done" | "cleared" | "saved") => void;
  // Says what was done to a screen reader, which the screen shows by itself.
  told: (what: "pinnedAloud" | "unpinnedAloud" | "unreadAloud") => void;
  openTodos: () => void;
  // The window a message is forwarded from.
  forward: (message: ShownMessage) => void;
  // Whether the reader left a draft in a thread of the open conversation.
  threadDraftAt: (ts: string) => boolean;
  // Those the reader scheduled in one.
  threadScheduledAt: MessageActions["threadScheduledAt"];
  // Says why something done to a message didn't go; copies a message's link.
  failed: (why: string) => void;
  // A conversation left unread from a message on, until it is opened again: read up to when, and what undoes it; null where nobody else wrote since.
  unreadFrom: (channel: string, ts: string) => { after: string; newest?: string; undo: () => void } | null;
  copyLink: (channel: string, ts: string) => void;
  // What is done with a message that wasn't sent, by the ID it has here.
  left: { again: (client: string) => void; drop: (client: string) => void };
}): MessageActions {
  const { me, change } = scope;
  // A change shown at once that the server then refused is put back and
  // said; a refusal saying it was already so changes nothing.
  const settle = async (call: Promise<{ ok: boolean; error?: string }>, already: string, putBack: () => void) => {
    const answer = await call;
    if (answer.ok || answer.error === already) return;
    putBack();
    scope.failed(answer.error ?? "network");
  };
  // The same of what is pressed on and off, one press after another: what was pressed since stays as it is shown.
  const pressed = async (key: string, on: boolean, ask: () => Promise<{ ok: boolean; error?: string }>, already: string, putBack: () => void) => {
    const { answer, last } = await press(key, on, ask);
    await settle(Promise.resolve(answer), already, last ? putBack : () => undefined);
  };
  // Kept for later or no more, as the server is told.
  const star = (where: string, ts: string, save: boolean) => {
    change(ts, (old) => ({ ...old, saved: save }));
    return pressed(pressKeys.saved(where, ts), save, () => callMethod(save ? "stars.add" : "stars.remove", { channel: where, timestamp: ts }), save ? "already_starred" : "not_starred", () =>
      change(ts, (old) => ({ ...old, saved: !save })),
    ).then(() => scope.loadSaved());
  };
  // A reply in the conversation too (or out of it) at once; back as it was where the server refuses.
  const inChannelToo = (channel: string, reply: ShownMessage, on: boolean) => {
    scope.putBack?.({ ...reply, subtype: on ? "thread_broadcast" : "" });
    void settle(callMethod("chat.update", { channel, ts: reply.ts, reply_broadcast: String(on) }), "", () => scope.putBack?.(reply));
  };
  const channelOf = () => scope.open()?.id ?? "";
  return {
    me: me?.id ?? "",
    channelOf,
    onReact: (ts, name, add) => {
      const open = scope.open();
      if (!open || !me) return;
      change(ts, (old) => ({ ...old, reactions: reacted(old.reactions, name, me.id, add) }));
      const ask = () => callMethod(add ? "reactions.add" : "reactions.remove", { channel: open.id, timestamp: ts, name });
      void pressed(pressKeys.reaction(open.id, ts, name), add, ask, add ? "already_reacted" : "no_reaction", () =>
        change(ts, (old) => ({ ...old, reactions: reacted(old.reactions, name, me.id, !add) })),
      );
    },
    onSendAgain: scope.left.again,
    onDropSend: scope.left.drop,
    onThread: scope.openThread,
    onForward: scope.forward,
    threadDraftAt: scope.threadDraftAt,
    threadScheduledAt: scope.threadScheduledAt,
    onEdit: async (ts, text, blocks, changed, toChannel) => {
      const open = scope.open();
      if (!open) return "channel_not_found";
      // The edit box holds the message's rich text, which takes its place
      // (shown at once); a refused edit puts what was there back.
      const kept: { message?: ShownMessage; now?: ShownMessage } = {};
      change(ts, (old) => {
        kept.message = old;
        const files = changed ? { files: changed.files.flatMap(({ id }) => [...(old.files ?? []), ...changed.shown].find((file) => file.id === id) ?? []) } : {};
        return (kept.now = { ...old, text, blocks: blocks ? JSON.parse(blocks) : undefined, ...files, edited: true });
      });
      const said: Record<string, string> = { channel: open.id, ts, text, blocks: blocks ?? "[]" };
      if (changed) said.files = waitingArgs(changed.files).files ?? "[]";
      for (const file of changed?.shown ?? []) if (file.mimetype.startsWith("image/") && file.url.startsWith("blob:")) picturesHere.set(file.id, file.url);
      const answer = await callMethod("chat.update", said);
      // The server takes the two apart: its words first.
      if (answer.ok && toChannel && kept.now) inChannelToo(open.id, kept.now, true);
      if (answer.ok) return null;
      const was = kept.message;
      if (was) change(ts, (old) => ({ ...old, text: was.text, blocks: was.blocks, files: was.files, edited: was.edited }));
      return answer.error;
    },
    onBroadcast: scope.putBack && ((reply, on) => {
      const open = scope.open();
      if (open) inChannelToo(open.id, reply, on);
    }),
    onDelete: (ts, files) => {
      const open = scope.open();
      if (!open) return;
      // Gone at once, as the live line takes it away: one with replies leaves its mark.
      const kept: { message?: ShownMessage } = {};
      if (scope.putBack) {
        change(ts, (old) => {
          kept.message = old;
          return (old.replyCount ?? 0) > 0 ? { ...old, subtype: "tombstone", text: "", reactions: [] } : null;
        });
      }
      // Refused after the reader went on to another conversation, it is there as theirs is read again.
      void settle(callMethod("chat.delete", { channel: open.id, ts, ...(files && { files }) }), "message_not_found", () => {
        if (kept.message && scope.open()?.id === open.id) scope.putBack?.(kept.message);
      });
    },
    onRemovePreview: (ts, id, block) => {
      const open = scope.open();
      if (!open) return;
      change(ts, (old) => ({ ...old, previews: old.previews?.filter((one) => one.id !== id) }));
      void callMethod("chat.deleteAttachment", { channel: open.id, ts, attachment: String(id), ...(block ? { block: block === "link" ? "link" : "true" } : {}) })
        .then((answer) => !answer.ok && scope.failed(answer.error));
    },
    onRemoveCard: (ts, url) => {
      const open = scope.open();
      if (open) void callMethod("chat.deleteAttachment", { channel: open.id, ts, link: url }).then((answer) => !answer.ok && scope.failed(answer.error));
    },
    onPress: async (ts, value, label, thread) => {
      const open = scope.open();
      if (!open) return;
      // A request to invite someone, told an administrator by the messenger's bot: approved or denied as on the
      // admin pages.
      if (value.startsWith("invite_request|")) {
        const [, id, what] = value.split("|");
        const answer = await callMethod(`admin.inviteRequests.${what === "approve" ? "approve" : "deny"}`, { invite_request_id: id });
        if (!answer.ok) scope.failed(answer.error === "user_disabled" ? "invite_deactivated" : answer.error);
        else if (answer.link) broadcast({ type: "invite_links", links: [{ email: answer.email ?? "", ok: true, link: answer.link, mailed: answer.mailed === true }] });
        return;
      }
      // A member's request for an app, told those who look after the apps the same way.
      if (value.startsWith("app_request|")) {
        const [, id, what] = value.split("|");
        const answer = await callMethod(what === "approve" ? "admin.apps.approve" : "admin.apps.restrict", { request_id: id });
        if (!answer.ok) scope.failed(answer.error);
        return;
      }
      // An invitation to share a channel with another organization, waiting on the administrators.
      const waits = /^connect_(request|taken)\|/.exec(value);
      if (waits) {
        const [, id, what] = value.split("|");
        const answer = await callMethod(decideShare(waits[1] === "taken", what === "approve"), { invite_id: id });
        if (!answer.ok) scope.failed(answer.error);
        return;
      }
      // A workflow's button, or a request for access's (another service's bot).
      // The run a workflow's goes on with is said before it does: a form it comes to opens here (workflow/Runs.tsx).
      if (!value.startsWith("access|")) broadcast({ type: "workflow_pressed", run: value.split("|")[0] });
      const answer = await callMethod(value.startsWith("access|") ? "links.requests.decide" : "workflows.steps.press", { channel: open.id, ts, value });
      if (!answer.ok) {
        // Which it was is said beside it, to the reader alone; one that was off says so to everyone, in its place.
        if (answer.error === "button_not_yours") sayAlone(open.id, words()("buttonNotYours", { button: toSlackText(label, {}) }), undefined, thread);
        else if (answer.error !== "button_off") scope.failed(answer.error);
        return answer.error;
      }
      // A button that stays goes on with a run of the reader's own, known by the answer.
      if ("run_id" in answer && answer.run_id && !value.startsWith(`${answer.run_id}|`)) broadcast({ type: "workflow_pressed", run: answer.run_id });
    },
    onPin: (ts, pin) => {
      const open = scope.open();
      if (!open || !me) return;
      const was: { by?: string } = {};
      change(ts, (old) => {
        was.by = old.pinnedBy;
        return { ...old, pinnedBy: pin ? me.id : undefined };
      });
      scope.told(pin ? "pinnedAloud" : "unpinnedAloud");
      void pressed(pressKeys.pinned(open.id, ts), pin, () => callMethod(pin ? "pins.add" : "pins.remove", { channel: open.id, timestamp: ts }), pin ? "already_pinned" : "no_pin", () =>
        change(ts, (old) => ({ ...old, pinnedBy: was.by })),
      );
    },
    todoAt: (ts) => {
      const open = scope.open();
      return open ? scope.todos.at(open.id, ts) : undefined;
    },
    // A reminder at a time, a to-do with none (undefined), or done (null).
    onRemind: (ts, due) => {
      const open = scope.open();
      if (!open) return;
      const todo = scope.todos.at(open.id, ts);
      if (due === null) {
        if (todo) void scope.todos.complete(todo.id).then((went) => went && scope.onTodo("done"));
        return;
      }
      // One kept for later is a to-do from then on: it stands in one place.
      const was: { saved?: boolean } = {};
      change(ts, (old) => ((was.saved = old.saved), old));
      void scope.todos.add({ channel: open.id, ts }, due).then((made) => {
        if (!made.ok) return scope.failed(made.why);
        if (was.saved) void star(open.id, ts, false);
        if (due) scope.onReminded(due);
        else scope.onTodo(was.saved ? "moved" : "added");
      });
    },
    onClearTodo: (ts) => {
      const open = scope.open();
      const todo = open && scope.todos.at(open.id, ts);
      if (todo) void scope.todos.remove(todo.id).then((went) => went && scope.onTodo("cleared"));
    },
    onOpenTodos: scope.openTodos,
    // Unread from this message on: the read cursor put just before it.
    onMarkUnread: (ts, thread) => {
      const open = scope.open();
      if (!open) return;
      if (thread && ts !== thread.ts) {
        void threadWaits(open.id, thread.ts, unreadFrom(thread.replies, ts, me?.id), thread.replies, me?.id)
          .then((answer) => (answer.waits ? scope.told("unreadAloud") : !answer.ok && scope.failed(answer.error ?? "network")));
        return;
      }
      const marked = scope.unreadFrom(open.id, ts);
      if (!marked) return;
      scope.told("unreadAloud");
      void settle(tellUnread(open.id, marked.after, marked.newest), "", marked.undo);
    },
    onCopyLink: (ts) => {
      const where = channelOf();
      if (where) scope.copyLink(where, ts);
    },
    onSave: (ts, save) => {
      const where = channelOf();
      if (!where) return;
      // A to-do put back among what is kept for later is one no more.
      const todo = save ? scope.todos.at(where, ts) : undefined;
      if (todo) void scope.todos.remove(todo.id);
      void star(where, ts, save);
      if (save) scope.onTodo("saved");
    },
  };
}
