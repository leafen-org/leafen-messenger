// A Work Object's comments in its pane, which its app keeps: asked of it a
// page at a time (entity_comments_requested), each as it says — by someone
// here or someone of its own, in rich text or in words —, and those of a
// comment's thread as it is opened. What is written, edited or deleted is told
// it, and stands once it says so: what it doesn't take is back in its box, with
// why.
import { useContext, useEffect, useMemo, useRef, useState } from "react";

import { callMethod } from "./api";
import { leavesBox } from "./boxWords";
import { useCallable } from "./callable";
import { Composer } from "./Composer";
import type { EntityAsked } from "./EntityPane";
import { whyWords } from "./FailedLine";
import { broadcast, useLive } from "./liveBus";
import { fromMarkdown } from "./kit/Words";
import { linkTyped } from "./typedLinks";
import { MrkdwnText, RichBlocks } from "./MessageText";
import { PeopleContext } from "./usePeople";
import { ReadEnd } from "./ReadEnd";
import { richBlocks } from "./richtext";
import { useRead, type Page } from "./useRead";
import { messengerLanguage, type Words } from "./words";

/** A comment as its app gives it: the Web API's, whoever wrote it named by
 * their ID here or, outside, by words; what the reader may do with it; and its
 * thread — how many replies it has, or the comment it replies to. */
type Comment = {
  id: string;
  sender?: { user_id?: string; text?: string };
  timestamp?: number | string;
  comment?: { value?: string; format?: string; blocks?: unknown };
  can_delete?: boolean;
  can_edit?: boolean;
  can_reply?: boolean;
  reply_count?: number;
  thread_root_id?: string;
};
/** What the app said of something done: why it didn't take it ("" when it did), and the comment as it now is. */
type Done = { why: string; silent?: boolean; comment?: Comment };
type Shown = { t: Words; names: Record<string, string>; me: string; where: EntityAsked; onSignIn: (address: string) => void };

// How long an app may take to answer, before it is said that it didn't.
const WAIT = 10_000;
const newRequest = () => Math.random().toString(36).slice(2);
const wordsOf = (comment: Comment) => richBlocks([comment.comment?.blocks ?? []].flat());
/** A list with one put in it: in the place of what it was, else at its end. */
const withOne = (all: Comment[], one: Comment) => (all.some((each) => each.id === one.id) ? all.map((each) => (each.id === one.id ? one : each)) : [...all, one]);

export const EntityComments = (props: Shown) => <div className="m-wo-comments"><Talk {...props} /></div>;

/** The thing's comments, or those of one's thread: beside are the thing's own
 * IDs, given the thread's as they came with those, shown until it is read. */
function Talk(props: Shown & { root?: Comment; beside?: string[]; given?: Comment[]; onCount?: (replies: number) => void }) {
  const { t, where, root, onCount } = props;
  const [canPost, setCanPost] = useState(false);
  const [deleting, setDeleting] = useState("");
  // The one the app wouldn't delete, and why.
  const [kept, setKept] = useState({ id: "", why: "" });
  const asking = useRef<{ request: string; done: (page: Page<Comment>) => void } | null>(null);
  const told = useRef(new Map<string, (done: Done) => void>());
  const thread = root ? { thread_root_id: root.id } : undefined;
  // Asked by a call, answered on the live line: by its request, the last one's only.
  const read = useRead<Comment>(`${where.channel}${where.ts}${where.url}${root?.id ?? ""}`, (cursor) => new Promise((done) => {
    const request = newRequest();
    asking.current = { request, done };
    window.setTimeout(done, WAIT, { why: "app_did_not_answer" });
    void callMethod("entities.comments", { ...where, ...thread, request, cursor }).then((answer) => {
      // An app that hears no asking has none to show.
      if (!answer.ok) done({ why: answer.error });
      else if (!answer.asked) done({ items: [], next: "" });
    });
  }));
  useLive((event) => {
    if (event.type === "entity_comments" && event.request === asking.current?.request) {
      setCanPost(Boolean(event.can_post_comment));
      setDeleting(String(event.delete_action_id ?? ""));
      props.onSignIn(String(event.user_auth_url ?? ""));
      asking.current?.done({ items: (event.comments as Comment[] | null) ?? [], next: String(event.cursor ?? "") });
    } else if (event.type === "entity_comment_done") told.current.get(String(event.request))?.({ why: String(event.error ?? ""), comment: (event.comment as Comment | null) ?? undefined });
  });
  // Tells the app of something done, and what it says of it.
  const tell = async (args: Record<string, string>): Promise<Done> => {
    const request = newRequest();
    const done = await new Promise<Done>((say) => {
      told.current.set(request, say);
      window.setTimeout(say, WAIT, { why: whyWords(t, "app_did_not_answer"), silent: true });
      void callMethod("entities.comment", { ...where, ...thread, request, ...args }).then((answer) => answer.ok || say({ why: whyWords(t, answer.error) }));
    });
    told.current.delete(request);
    if (done.comment) read.put((now) => withOne(now, done.comment!));
    return done;
  };
  const replies = root && (read.known ? read.items.filter((one) => (one.thread_root_id ?? root.id) === root.id && !props.beside?.includes(one.id)) : props.given);
  const top = replies ?? read.items.filter((one) => !read.items.some((each) => each.id === one.thread_root_id));
  // Read to its end, a thread says how many replies it has.
  const count = root && read.known && !read.left ? top.length : null;
  useEffect(() => {
    if (count !== null) onCount?.(count);
  }, [count]);
  const remove = async (one: Comment) => {
    const at = read.items.indexOf(one);
    setKept({ id: "", why: "" });
    read.put((now) => now.filter((each) => each.id !== one.id));
    const { why, silent } = await tell({ delete: one.id, delete_action_id: deleting });
    // Not taken away in the app, it is there still. One that says nothing may have taken it.
    if (!why || silent) return;
    read.put((now) => (now.some((each) => each.id === one.id) ? now : [...now.slice(0, at), one, ...now.slice(at)]));
    setKept({ id: one.id, why });
  };
  return (
    <>
      {!read.known && !read.why && <p className="m-dim" aria-busy>{t("woLoading")}</p>}
      {top.map((one) => (
        <One key={one.id} {...props} one={one} why={kept.id === one.id ? kept.why : ""} inThread={Boolean(root)} beside={top.map((each) => each.id)}
          given={read.items.filter((each) => each.thread_root_id === one.id)}
          onCount={(replies) => read.put((now) => now.map((each) => (each.id === one.id ? { ...each, reply_count: replies } : each)))}
          onDelete={one.can_delete && deleting ? () => void remove(one) : undefined}
          onEdit={async (text, blocks) => {
            const { why, comment } = await tell({ comment_id: one.id, text, ...(blocks ? { blocks } : {}) });
            // Taken without being given back, it says what was written.
            if (!why && !comment) read.put((now) => withOne(now, { ...one, comment: blocks ? { blocks: JSON.parse(blocks) } : { value: text } }));
            return why;
          }} />
      ))}
      {(read.known || read.why) && <ReadEnd t={t} read={read} words={t("woCommentsFailed")} />}
      {(root ? root.can_reply : canPost) && <Write words={t(root ? "woWriteReply" : "woWriteComment")} now={Boolean(root)} onSay={async (text) => (await tell({ text })).why} />}
    </>
  );
}

/** The box one is written in; its words stay until the app has them. */
function Write({ words, now, onSay }: { words: string; now: boolean; onSay: (text: string) => Promise<string> }) {
  const [writing, setWriting] = useState("");
  const [why, setWhy] = useState("");
  const say = async () => {
    const text = writing.trim();
    if (!text) return;
    setWriting("");
    setWhy("");
    const said = await onSay(text);
    // Above what was written since.
    if (said) setWriting((since) => [text, since].filter(Boolean).join(" "));
    setWhy(said);
  };
  return (
    <form onSubmit={(event) => (event.preventDefault(), void say())}>
      {why && <p className="m-kit-wrong" role="alert">{why}</p>}
      <input autoFocus={now} value={writing} aria-label={words} placeholder={words} onChange={(event) => setWriting(event.target.value)} />
    </form>
  );
}

/** A comment, what may be done with it, and its thread once it is opened. */
function One(props: Shown & {
  one: Comment; why: string; inThread: boolean; beside: string[]; given: Comment[]; onCount: (replies: number) => void; onDelete?: () => void;
  onEdit: (text: string, blocks?: string) => Promise<string>;
}) {
  const { t, one, names, me, given } = props;
  const [open, setOpen] = useState(false);
  // What its box begins with, and why what was saved wasn't taken.
  const [editing, setEditing] = useState<{ blocks: unknown[]; why: string } | null>(null);
  // Saved, and not yet said to be by the app.
  const [saving, setSaving] = useState<unknown[] | null>(null);
  const blocks = wordsOf(one);
  const plain = one.comment?.value ?? "";
  const count = one.reply_count ?? given.length;
  const save = async (text: string, written?: string) => {
    const said: unknown[] = written ? JSON.parse(written) : [];
    setEditing(null);
    setSaving(said);
    const why = await props.onEdit(text, written);
    setSaving(null);
    if (why) setEditing({ blocks: said, why });
    return null;
  };
  return (
    <div className="m-wo-comment">
      <strong><Sender sender={one.sender} names={names} /></strong>
      {one.timestamp && <small className="m-dim"> {new Date(Number(one.timestamp) * 1000).toLocaleString(messengerLanguage(), { dateStyle: "medium", timeStyle: "short" })}</small>}
      {editing ? (
        <Editor t={t} names={names} {...editing} onSave={save} onCancel={() => setEditing(null)} />
      ) : <Said comment={saving ? { ...one, comment: { blocks: saving } } : one} names={names} me={me} />}
      {!editing && !saving && (
        <div className="m-wo-acts">
          {count > 0 && <button type="button" className="m-link-button" aria-expanded={open} onClick={() => setOpen(!open)}>{t("woReplies", { count })}</button>}
          {count === 0 && one.can_reply && !props.inThread && <button type="button" className="m-link-button" aria-expanded={open} onClick={() => setOpen(!open)}>{t("woReply")}</button>}
          {one.can_edit && <button type="button" className="m-link-button" onClick={() => setEditing({ why: "", blocks: blocks.length > 0 ? blocks
            : [{ type: "rich_text", elements: [{ type: "rich_text_section", elements: [{ type: "text", text: plain }] }] }] })}>{t("edit")}</button>}
          {props.onDelete && <button type="button" className="m-link-button" onClick={props.onDelete}>{t("delete")}</button>}
        </div>
      )}
      {props.why && <p className="m-kit-wrong" role="alert">{props.why}</p>}
      {open && <div className="m-wo-thread"><Talk {...props} root={one} /></div>}
    </div>
  );
}

/** The box a comment is edited in: words alone, in rich text as they were. */
function Editor({ t, names, blocks, why, onSave, onCancel }: {
  t: Words; names: Record<string, string>; blocks: unknown[]; why: string; onSave: (text: string, blocks?: string) => Promise<null>; onCancel: () => void;
}) {
  const people = useCallable(useMemo(() => Object.entries(names).map(([id, name]) => ({ id, name })), [names]));
  return (
    <div onKeyDown={(event) => leavesBox(event) && onCancel()}>
      {why && <p className="m-kit-wrong" role="alert">{why}</p>}
      <Composer t={t} language={messengerLanguage()} people={people} names={names} placeholder={t("woWriteComment")} draft={blocks} inlineEdit={{ onSave, onCancel, wordsOnly: true }} />
    </div>
  );
}

/** Whoever wrote a comment: someone here by the name they go by, met now if
 * they weren't, or whom the app names. */
function Sender({ sender, names }: { sender: Comment["sender"]; names: Record<string, string> }) {
  const { users } = useContext(PeopleContext);
  const id = sender?.user_id ?? "";
  const name = names[id] || users[id]?.real_name || users[id]?.name;
  const unmet = Boolean(id) && !name;
  useEffect(() => {
    if (unmet) broadcast({ type: "meet_people", users: [id] });
  }, [id, unmet]);
  return <>{name || sender?.text || ""}</>;
}

/** What a comment says: its rich text, else its words, Markdown as Markdown. */
function Said({ comment, names, me }: { comment: Comment; names: Record<string, string>; me: string }) {
  const blocks = wordsOf(comment);
  if (blocks.length > 0) return <div className="m-text"><RichBlocks blocks={blocks} names={names} me={me} /></div>;
  const words = comment.comment?.value ?? "";
  if (comment.comment?.format === "markdown") return <div className="m-text"><MrkdwnText text={linkTyped(fromMarkdown(words))} names={names} me={me} /></div>;
  return <div className="m-text">{words}</div>;
}
