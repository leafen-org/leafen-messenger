// The window that asks before a message is deleted. The files it was sent with
// are files of their own, which stay in everyone's lists as it goes: those its
// deleter may have go with it are ticked to, those that are somewhere else as
// well said to be and left out, and what stays is named. Which are which the
// server says (chat.delete.files); until it has, the reader's own on it are
// shown as going, and the server never takes one that is somewhere else unless
// it is asked to.
import { useEffect, useState, type ReactNode } from "react";

import { callMethod } from "./api";
import type { ChatDeleteFilesAnswer } from "./chatWire.generated";
import { Confirm } from "./Confirm";
import { GIVEN_KINDS } from "./fileKinds";
import type { ShownMessage } from "./Message";
import type { Words } from "./words";

export function DeleteMessage(props: {
  t: Words;
  message: ShownMessage;
  channel: string;
  me: string;
  children: ReactNode;
  back?: () => HTMLElement | null | undefined;
  onClose: () => void;
  // files: which of its files go too, as chat.delete takes it; "" for none.
  onDelete: (files: string) => void;
}) {
  const { t, message } = props;
  const files = message.files ?? [];
  const [known, setKnown] = useState<Pick<ChatDeleteFilesAnswer, "here" | "elsewhere">>({
    here: files.filter((file) => file.user === props.me && !GIVEN_KINDS[file.mimetype]).map(({ id, name, title }) => ({ id, name: title || name })),
    elsewhere: [],
  });
  const [take, setTake] = useState({ here: true, elsewhere: false });
  useEffect(() => {
    if (files.length === 0 || !props.channel) return;
    let alive = true;
    // quiet: not told, they stay as they are shown, and the server decides as it is deleted.
    void callMethod("chat.delete.files", { channel: props.channel, ts: message.ts }).then((answer) => alive && answer.ok && setKnown(answer));
    return () => void (alive = false);
  }, []);
  const stay = files.filter((file) => ![...known.here, ...known.elsewhere].some((one) => one.id === file.id));
  const names = (some: { name: string; title?: string }[]) => some.map((one) => one.title || one.name).join(", ");
  const row = (which: "here" | "elsewhere", label: string, more: string) =>
    known[which].length > 0 && (
      <label className="m-unsend-quiet m-delete-files">
        <input type="checkbox" checked={take[which]} onChange={(event) => setTake({ ...take, [which]: event.target.checked })} />
        <span>{label}{more && <small>{more}</small>}</span>
      </label>
    );
  return (
    <Confirm t={t} title={t("deleteMessagePlain")} help={t("deleteConfirm")} yes={t("delete")} danger back={props.back} onClose={props.onClose}
      onYes={() => props.onDelete((["here", "elsewhere"] as const).filter((which) => known[which].length > 0 && take[which]).join(","))}>
      {props.children}
      {row("here", t("deleteItsFiles"), known.elsewhere.length > 0 ? names(known.here) : "")}
      {row("elsewhere", t("deleteFilesElsewhere"), t("deleteFilesElsewhereHelp", { names: names(known.elsewhere) }))}
      {stay.length > 0 && <p className="m-unsend-line">{t("deleteFilesStay", { names: names(stay) })}</p>}
    </Confirm>
  );
}
