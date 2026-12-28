// A message changed where it stands — in its conversation, or on the card a search found it by —:
// the box in its place while it is, what the server refused back in it, saying why.
import { useRef, useState, type ReactNode } from "react";

import type { MessageActions, ShownMessage } from "./Message";
import { MessageEditor, wordsAsWere, type RefusedEdit } from "./MessageEditor";
import { richBlocks } from "./richtext";
import type { Words } from "./words";

export function useMessageEdit(o: {
  t: Words;
  language: string;
  message: ShownMessage;
  names: Record<string, string>;
  actions: Pick<MessageActions, "onEdit" | "onBroadcast">;
  // The channel a reply is offered to be sent to as well.
  to?: string;
}): { editing: boolean; edit: () => void; editor: ReactNode } {
  const { actions } = o;
  // The buttons under a workflow's words aren't the box's to change, and stay as the words do.
  const under = o.message.bot && Array.isArray(o.message.blocks) ? o.message.blocks.filter((one: { type?: string }) => one.type === "actions") : [];
  const message = under.length > 0 ? { ...o.message, blocks: richBlocks(o.message.blocks) } : o.message;
  const [editing, setEditing] = useState(false);
  // Where the focus was as the edit began — the message, or the box ⌘↑ was pressed in — has it again as it ends.
  const cameFrom = useRef<Element | null>(null);
  const edit = () => {
    cameFrom.current = document.activeElement;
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
      onCancel={endEdit}
      onSave={async (text, blocks, files, shown, also) => {
        endEdit();
        const asWere = files.map((file) => file.id).join() === (message.files ?? []).map((file) => file.id).join();
        if (asWere && wordsAsWere(message, blocks)) {
          if (also) actions.onBroadcast?.(message, true);
          return null;
        }
        const why = await actions.onEdit(message.ts, text, blocks && under.length > 0 ? JSON.stringify([...JSON.parse(blocks), ...under]) : blocks, asWere ? undefined : { files, shown }, also);
        if (why) {
          setRefused({ text, blocks, files, also, why });
          setEditing(true);
        }
        return null;
      }}
    />
  ) : null;
  return { editing, edit, editor };
}
