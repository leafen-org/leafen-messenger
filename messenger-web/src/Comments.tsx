// What people say of a canvas or a list, in threads at what they are about:
// a block of the canvas or an item of the list. Read whole as the file
// opens and kept as the live line tells of each.
import { useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import { useCallable } from "./callable";
import { Composer } from "./Composer";
import { Confirm } from "./Confirm";
import type { FileComment } from "./filesWire.generated";
import * as I from "./icons";
import { useLive } from "./liveBus";
import { filesOf, MessageFiles } from "./MessageFiles";
import { inBox, wordsAsWere, written } from "./MessageEditor";
import { MrkdwnText, RichBlocks } from "./MessageText";
import { richBlocks } from "./richtext";
import { useCommentsLater } from "./scheduledComments";
import { useBefore } from "./seen";
import type { SentFile } from "./sendFiles";
import { waitingArgs, type WaitingFile } from "./waitingFiles";
import { SentTime } from "./SentTime";
import { threadTime, useMinute } from "./threadTime";
import { Avatar } from "./ui";
import { PeopleContext } from "./usePeople";
import { watch } from "./watching";
import { leave, useChangeLeft, useLeft, type Left } from "./wordsLeft";
import type { Words } from "./words";

export type Comment = FileComment;
export type Talk = { first: Comment; replies: Comment[] };

/** A file's comments as threads, the oldest first; null until they are read,
 * with why when they couldn't be and a way to read them again. */
export function useComments(file: string): { talks: Talk[] | null; unread: string[]; at: (anchor: string) => Talk[]; put: (comment: Comment) => void; why: string; again: () => void } {
  const [all, setAll] = useState<Comment[] | null>(null);
  // The threads with something the reader hasn't read, as their activity has it.
  const [unread, setUnread] = useState<string[]>([]);
  const [why, setWhy] = useState("");
  const turn = useRef(0);
  const load = async () => {
    const mine = ++turn.current;
    const read: Comment[] = [];
    let cursor = "";
    do {
      const answer = await callMethod("files.comments.list", { file, ...(cursor ? { cursor } : {}) });
      // One that failed leaves what is shown, says why, and is read again
      // when asked or as the line comes back.
      if (mine !== turn.current) return;
      if (!answer.ok) return setWhy(answer.error);
      read.push(...answer.comments);
      setUnread(answer.unread);
      cursor = (answer.response_metadata as { next_cursor: string }).next_cursor;
    } while (cursor);
    setAll(read);
    setWhy("");
  };
  useEffect(() => {
    setAll(null);
    const leave = watch(file);
    void load();
    return () => {
      turn.current++;
      leave();
    };
  }, [file]);
  const put = (comment: Comment) => setAll((now) => (now ? [...now.filter((one) => one.id !== comment.id), comment].sort((a, b) => a.created - b.created || (a.id < b.id ? -1 : 1)) : now));
  useLive((event) => {
    if (event.type === "hello") void load();
    // What comes after the last one: nothing, but which are unread now.
    if (event.type === "activity_changed" && all?.length) {
      const mine = turn.current;
      void callMethod("files.comments.list", { file, cursor: all[all.length - 1]!.id }).then((answer) => mine === turn.current && answer.ok && setUnread(answer.unread));
    }
    if (event.type !== "file_comment" || event.file_id !== file) return;
    if (event.gone) setAll((now) => now?.filter((one) => one.id !== event.gone && one.thread !== event.gone) ?? now);
    else if (event.comment) {
      const comment = event.comment as Comment;
      put(comment);
      // A settled thread written in is open again.
      if (comment.thread) setAll((now) => now?.map((one) => (one.id === comment.thread ? { ...one, resolved: undefined, resolved_by: undefined } : one)) ?? now);
      // One with files another server keeps: read as that server answers them.
    } else void load();
  });
  const talks = useMemo(() => all?.filter((one) => !one.thread).map((first) => ({ first, replies: all.filter((one) => one.thread === first.id) })) ?? null, [all]);
  return { talks, unread, at: (anchor) => talks?.filter((talk) => talk.first.anchor === anchor) ?? [], put, why, again: () => void load() };
}

// face: how large each comment's picture is (a canvas's, 36).
type Shared = { t: Words; language: string; me: string; names: Record<string, string>; file: string; owner: boolean; face?: number };

/** Who may be named in a comment. */
function usePeopleHere() {
  const { users } = useContext(PeopleContext);
  return useCallable(useMemo(() => Object.values(users).filter((one) => !one.deleted && !one.is_bot).map((one) => ({ id: one.id, name: one.name || one.real_name || one.id })), [users]));
}

/** The words a thread is about, under who began it. */
export function Quoted({ names, user, words }: { names: Record<string, string>; user: string; words: string }) {
  const who = names[user] ?? user;
  return (
    <blockquote className="m-rt-quote m-talk-quote">
      <span className="m-talk-by"><Avatar name={who} size={16} id={user} /><strong>{who}</strong></span>
      {words}
    </blockquote>
  );
}

/** A thread: what started it and its replies, with a box to reply in; or,
 * with none yet, the box that starts one. */
export function TalkView(props: Shared & {
  talk?: Talk; anchor: string; quote?: string; onStarted?: (comment: Comment) => void; put: (comment: Comment) => void;
  // What the box says, where it differs (a list item's thread, a canvas's).
  placeholder?: string;
  // What stands between what it is about and its comments (a canvas's count of them).
  counted?: ReactNode;
  // Opened to be read beside the words it is about, which keep the caret.
  reads?: boolean;
}) {
  const { t, talk } = props;
  const people = usePeopleHere();
  const now = useMinute();
  const pane = useRef<HTMLElement>(null);
  // Its newest comment before the reader is read: its item on their activity waits no more.
  const end = useRef<HTMLDivElement>(null);
  const here = useBefore(end);
  const last = talk && (talk.replies.at(-1) ?? talk.first);
  useEffect(() => {
    if (!talk || !here || !end.current) return;
    const look = new IntersectionObserver((seen) => {
      if (!seen.some((one) => one.isIntersecting)) return;
      look.disconnect();
      // quiet: it stays on the activity, marked as it is opened there or as the next comment is seen.
      // Those of its comments that name the reader are items of their own; the server takes a thousand at a time.
      const keys = [`comment:${talk.first.id}`, ...[talk.first, ...talk.replies].slice(-999).filter((one) => one.text.includes(`<@${props.me}`)).map((one) => `comment-named:${one.id}`)];
      void callMethod("activity.mark", { keys: keys.join(","), mark: "read" }).then((answer) => answer.ok);
    });
    look.observe(end.current);
    return () => look.disconnect();
  }, [here, last?.id]);
  const { edited, ...later } = useCommentsLater({ file: props.file, thread: talk?.first.id ?? "", anchor: props.anchor, quote: props.quote });
  // What was being written in its box as another thread took its place, or the page went, is there again (wordsLeft.ts).
  const box = `comment|${props.file}|${talk?.first.id ?? props.anchor}`;
  const { left, known } = useLeft(box);
  // Held here alone: leaving the page asks first, as for any words not on the server (leaving.ts).
  const typed = (text: string, blocks: string, files: WaitingFile[]) => leave(box, { text, blocks, files });
  const keep = async (...what: Parameters<typeof typed>) => (typed(...what), false);
  const add = async (text: string, blocks?: string, files?: SentFile[]) => {
    const answer = await callMethod("files.comments.add", {
      file: props.file,
      text,
      ...(blocks ? { blocks } : {}),
      ...(files?.length ? { files: JSON.stringify(files) } : {}),
      ...(talk ? { thread: talk.first.id } : { anchor: props.anchor, ...(props.quote ? { quote: props.quote.slice(0, 300) } : {}) }),
    });
    if (!answer.ok) return answer.error;
    leave(box, null);
    props.put(answer.comment);
    if (!talk) props.onStarted?.(answer.comment);
    // The box goes on under what was said, in view.
    else requestAnimationFrame(() => pane.current?.querySelector(".m-composer")?.scrollIntoView({ block: "nearest" }));
    return null;
  };
  return (
    <section ref={pane} className="m-talk" aria-label={t("commentsWord")}>
      {talk?.first.quote && <Quoted names={props.names} user={talk.first.user} words={talk.first.quote} />}
      {talk && props.counted}
      {talk && [talk.first, ...talk.replies].map((comment) => <CommentLine key={comment.id} {...props} comment={comment} now={now} />)}
      <div ref={end} />
      {talk?.first.resolved && <p className="m-dim m-talk-settled"><I.CheckCircle size={14} /> {t("resolvedBy", { name: props.names[talk.first.resolved_by ?? ""] ?? "" })}</p>}
      <Composer
        key={edited ? `scheduled-${edited.id}` : (talk?.first.id ?? "new")}
        t={t}
        language={props.language}
        people={people}
        names={props.names}
        placeholder={props.placeholder ?? t(talk ? "replyPlaceholder" : "addComment")}
        thread
        opensToWrite={!props.reads}
        onSend={(text, _also, blocks) => add(text, blocks)}
        onSendFiles={edited ? undefined : (text, blocks, files) => add(text, blocks, files)}
        {...later} draft={edited ? edited.blocks : left?.blocks ? JSON.parse(left.blocks) : undefined} draftsKnown={known} draftFiles={edited ? undefined : left?.files}
        onDraft={edited ? undefined : keep} onTyped={typed} editing={edited?.editing}
      />
    </section>
  );
}

function CommentLine(props: Shared & { comment: Comment; now: Date }) {
  const { t, comment, names } = props;
  const people = usePeopleHere();
  const [editing, setEditing] = useState<{ was?: Left; again?: boolean } | null>(null);
  const [removing, setRemoving] = useState(false);
  const mine = comment.user === props.me;
  const change = useChangeLeft(`comment changed|${comment.id}`, mine, (was) => setEditing({ was, again: true }));
  const ends = () => (change.end(), setEditing(null));
  const who = names[comment.user] ?? comment.user;
  const blocks = richBlocks(comment.blocks);
  const files = useMemo(() => filesOf(comment.files) ?? [], [comment.files]);
  const at = new Date(comment.created);
  const words = blocks.length ? <RichBlocks blocks={blocks} names={names} me={props.me} /> : comment.text && <MrkdwnText text={comment.text} names={names} me={props.me} />;
  // What its box begins with: what was left of a change to it, else what it says.
  const begins = editing?.was ? { text: editing.was.text, blocks: editing.was.blocks && JSON.parse(editing.was.blocks) } : comment;
  const asWere = (now: WaitingFile[]) => now.length === files.length && now.every((one, at) => one.id === files[at]!.id);
  const keep = (what: Left) => change.keep(asWere(what.files ?? []) && wordsAsWere(comment, what.blocks || undefined) ? null : what);
  // The files it is to have go with its words, where they aren't those it has.
  const save = async (text: string, kept: string | undefined, now: WaitingFile[]) => {
    const same = asWere(now);
    const answer = await callMethod("files.comments.edit", {
      file: props.file, id: comment.id, text, ...(kept ? { blocks: kept } : {}), ...(!same && { files: waitingArgs(now).files ?? "[]" }),
    });
    if (answer.ok) ends();
    return answer.ok ? null : answer.error;
  };
  return (
    <div className="m-comment" role="listitem">
      <Avatar name={who} size={props.face ?? 28} id={comment.user} />
      <div>
        <strong>{who}</strong> <SentTime t={t} language={props.language} at={at}>{threadTime(t, props.language, at, props.now)}</SentTime>
        {editing ? (
          <Composer t={t} language={props.language} people={people} names={names} draft={written(begins)}
            draftFiles={editing.was?.files ?? inBox(files)} inlineEdit={{ onSave: save, onCancel: ends, onWords: keep, again: editing.again }} />
        ) : (words || comment.edited) && (
          <div className="m-text">
            {words}
            {comment.edited && <span className="m-edited"> {t("edited")}</span>}
          </div>
        )}
        {files.length > 0 && !editing && <MessageFiles t={t} language={props.language} files={files} me={props.me} sender={who} at={at} />}
      </div>
      <span className="m-comment-tools">
        {mine && <button type="button" className="m-icon-button" aria-label={t("edit")} title={t("edit")} onClick={() => setEditing({ was: change.begin() })}><I.Edit size={16} /></button>}
        {(mine || props.owner) && <button type="button" className="m-icon-button" aria-label={t("delete")} title={t("delete")} onClick={() => setRemoving(true)}><I.Trash size={16} /></button>}
      </span>
      {removing && (
        <Confirm
          t={t}
          title={t("deleteCommentConfirm")}
          help={t("deleteCommentHelp")}
          yes={t("delete")}
          danger
          onClose={() => setRemoving(false)}
          onYes={() => (setRemoving(false), void act("files.comments.delete", { file: props.file, id: comment.id }))}
        />
      )}
    </div>
  );
}
