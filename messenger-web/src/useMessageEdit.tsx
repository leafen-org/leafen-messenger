// A message changed where it stands — in its conversation, or on the card a search found it by —:
// the box in its place while it is, what the server refused back in it, saying why. What is written in it is kept as it
// is typed (wordsLeft.ts): its conversation left, or the page loaded again, it is in the box as the message is there again.
import { useRef, useState, type ReactNode } from "react";

import type { MessageActions, ShownMessage } from "./Message";
import { MessageEditor, wordsAsWere, type RefusedEdit } from "./MessageEditor";
import { richBlocks } from "./richtext";
import type { Words } from "./words";
import { useChangeLeft, type Left } from "./wordsLeft";

export function useMessageEdit(o: {
  t: Words;
  language: string;
  message: ShownMessage;
  names: Record<string, string>;
  actions: Pick<MessageActions, "onEdit" | "onBroadcast">;
  // The channel a reply is offered to be sent to as well.
  to?: string;
  // The channel it stands in, and whether the reader may change it.
  channel: string;
  may: boolean;
}): { editing: boolean; edit: () => void; editor: ReactNode } {
  const { actions } = o;
  // The buttons under a workflow's words aren't the box's to change, and stay as the words do.
  const under = o.message.bot && Array.isArray(o.message.blocks) ? o.message.blocks.filter((one: { type?: string }) => one.type === "actions") : [];
  const message = under.length > 0 ? { ...o.message, blocks: richBlocks(o.message.blocks) } : o.message;
  const [editing, setEditing] = useState(false);
  // Whether its box came back by itself, with what was left in it.
  const [again, setAgain] = useState(false);
  const files = message.files ?? [];
  const asWere = (now: { id: string }[]) => now.map((file) => file.id).join() === files.map((file) => file.id).join();
  const comesBack = (was: Left) => setRefused({ ...was, blocks: was.blocks || undefined, files: was.files ?? [], also: Boolean(was.also), why: "" });
  const change = useChangeLeft(o.channel && `${o.channel}|changed|${message.ts}`, o.may, (was) => (comesBack(was), setAgain(true), setEditing(true)));
  // Whether what is in the box is being saved, and which time it is changed: begun again meanwhile, it isn't the earlier's.
  const saving = useRef(false), turn = useRef(0);
  // Where the focus was as the edit began — the message, or the box ⌘↑ was pressed in — has it again as it ends.
  const cameFrom = useRef<Element | null>(null);
  const edit = () => {
    cameFrom.current = document.activeElement;
    (saving.current = false, turn.current++);
    const was = change.begin();
    if (was) comesBack(was);
    setAgain(false);
    setEditing(true);
  };
  const endEdit = () => {
    setEditing(false);
    setRefused(null);
    requestAnimationFrame(() => document.activeElement === document.body && cameFrom.current instanceof HTMLElement && cameFrom.current.focus());
  };
  // An edit the server refused: what was written, back in the box, and why.
  const [refused, setRefused] = useState<RefusedEdit | null>(null);
  const editor = editing ? (
    <MessageEditor
      t={o.t}
      language={o.language}
      message={message}
      names={o.names}
      refused={refused ?? undefined}
      to={o.to}
      again={again}
      onWords={(what) => saving.current || change.keep(asWere(what.files ?? []) && wordsAsWere(message, what.blocks || undefined) ? null : what)}
      onCancel={() => (change.end(), endEdit())}
      onSave={async (text, blocks, files, shown, also) => {
        const same = asWere(files);
        if (same && wordsAsWere(message, blocks)) {
          (change.end(), endEdit());
          if (also) actions.onBroadcast?.(message, true);
          return null;
        }
        // It is let go of once the server has it: what it doesn't take is in the box again, wherever the reader is by then.
        const what = { text, blocks: blocks ?? "", files, also }, mine = turn.current;
        saving.current = true;
        change.keep(what);
        endEdit();
        const why = await actions.onEdit(message.ts, text, blocks && under.length > 0 ? JSON.stringify([...JSON.parse(blocks), ...under]) : blocks, same ? undefined : { files, shown }, also);
        if (turn.current !== mine) return null;
        saving.current = false;
        change.end(why ? what : undefined);
        if (why) {
          setRefused({ text, blocks, files, also, why });
          setAgain(false);
          setEditing(true);
        }
        return null;
      }}
    />
  ) : null;
  return { editing, edit, editor };
}
