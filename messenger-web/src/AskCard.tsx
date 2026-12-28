// What a window asks about — a canvas or a file to be deleted — on a card
// under its question: its mark, its name, whose it is and when it was made, or
// edited last.
import type { ReactNode } from "react";

import { dayLabel } from "./Message";
import { clockShape } from "./myPrefs";
import type { Words } from "./words";

export function AskCard(props: {
  t: Words;
  language: string;
  mark: ReactNode;
  name: string;
  // Whose it is, and when that was (seconds), where they are known.
  owner: string;
  at?: number;
  me: string;
  names: Record<string, string>;
}) {
  const { t, language, owner } = props;
  const at = props.at ? new Date(props.at * 1000) : null;
  const name = props.names[owner] ?? "";
  const who = owner === props.me && name ? t("meMark", { name }) : name;
  const when = at && t("canvasMadeWhen", { day: dayLabel(t, language, at), time: new Intl.DateTimeFormat(language, clockShape()).format(at) });
  return (
    <div className="m-ask-card">
      {props.mark}
      <span className="m-ask-card-words">
        <strong>{props.name}</strong>
        <small>{who}{who && when && <span aria-hidden="true">•</span>}{when}</small>
      </span>
    </div>
  );
}
