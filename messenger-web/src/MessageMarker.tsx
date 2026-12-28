// What stands over a message of how it is: seen by the reader alone, pinned —
// by whom —, theirs to do, or kept for later. One at a time: a pin is
// everyone's, so it stays whatever the reader keeps of the message for
// themselves, and what is to do says more than that it is kept. A reply also
// sent to its conversation says that before it, on the same line.
import type { ReactNode } from "react";

import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import { AlsoSent, type AlsoIn } from "./Broadcast";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import type { MessageActions, ShownMessage } from "./Message";
import { TodoDue } from "./TodoDue";
import type { Words } from "./words";

type Asked = {
  t: Words; language: string; message: ShownMessage; actions: MessageActions; names: Record<string, string>;
  // Among the pinned messages alone nothing is marked.
  pins: boolean;
  // Where a reply also sent stands besides its thread.
  also?: AlsoIn;
};
type Lit = "m-highlight" | "m-saved" | "";
type Mark = { icon: ReactNode; words: ReactNode; look: string; lit: Lit };

/** The marker, and how the message is lit for it; none, null. */
export function markerOf(o: Asked): { marker: ReactNode; lit: Lit } | null {
  const mark = markOf(o);
  if (o.also) {
    const rest = mark && <> · <span className={mark.look}>{mark.words}</span></>;
    return { marker: <AlsoSent t={o.t} {...o.also} ts={o.message.ts}>{rest}</AlsoSent>, lit: mark?.lit || "m-highlight" };
  }
  return mark && { marker: <Marker {...mark} />, lit: mark.lit };
}

const Marker = ({ icon, words, look }: Omit<Mark, "lit">) => <div className="m-marker-row"><div className={`m-marker ${look}`}>{icon}<span>{words}</span></div></div>;

/** Over what the reader alone sees: an app's message, or what the messenger says itself. */
const alone = (t: Words): Mark => ({ icon: <I.Eye size={13} />, words: t("onlyYouSee"), look: "", lit: "" });
export const OnlyYou = ({ t }: { t: Words }) => <Marker {...alone(t)} />;

function markOf(o: Asked): Mark | null {
  const { t, message, actions } = o;
  if (message.ephemeral) return alone(t);
  if (message.pinnedBy && o.pins) {
    const name = <strong>{o.names[message.pinnedBy] ?? message.pinnedBy}</strong>;
    return {
      icon: <I.Pin size={13} filled />, look: "m-marker-pin", lit: "m-highlight",
      words: message.pinnedBy === actions.me ? t("pinnedByYou") : sentencePlaces({ name }, (at) => t("pinnedBy", at)),
    };
  }
  // Nor what the reader keeps of it: the card is what everyone pinned.
  if (!o.pins) return null;
  const todo = actions.todoAt?.(message.ts);
  if (todo) {
    return {
      icon: <I.CheckCircle size={13} filled />, look: "m-marker-saved", lit: "m-saved",
      words: <>{todo.due ? <TodoDue t={t} language={o.language} due={todo.due} /> : t("todoNoDue")}{" "}
        · <button type="button" className="m-marker-link" onClick={actions.onOpenTodos}>{t("viewTodos")}</button></>,
    };
  }
  if (!message.saved) return null;
  return {
    icon: <I.Bookmark size={13} filled />, look: "m-marker-saved", lit: "m-saved",
    words: <>{t("savedForLater")} · <button type="button" className="m-marker-link" onClick={() => broadcast({ type: "open_saved" })}>{t("viewSaved")}</button></>,
  };
}
