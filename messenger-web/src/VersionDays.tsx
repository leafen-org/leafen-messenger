// The history of a canvas or a list as it stands beside it: each day a card,
// in it each sitting under its time, in that each edit — with who made it and
// when —, the one shown lit. Esc closes what it stands beside.
import { useEffect, useRef } from "react";

import { fieldEscape } from "@leafen/shared-web/fieldKeyBoundary";
import { dayLabel } from "./Message";
import { clockShape } from "./myPrefs";
import { useKeysBack } from "./paneKeys";
import { Avatar } from "./ui";
import type { Words } from "./words";

/** A line of the history: an edit — how the file stood once a person's edits in
 * a minute were in —, or a thread begun on it (said), over how it stood then. */
export type Entry = { key: string; version: number; user: string; at: Date; said: boolean };

// Edits and comments this close together stand under one time.
const SITTING = 10 * 60 * 1000;

/** The lines by day, and in a day by sitting. */
function daysOf(entries: Entry[]): Entry[][][] {
  const days: Entry[][][] = [];
  let last: Entry | null = null;
  for (const entry of entries) {
    if (last?.at.toDateString() !== entry.at.toDateString()) days.push([[entry]]);
    else if (last.at.getTime() - entry.at.getTime() > SITTING) days[days.length - 1]!.push([entry]);
    else days[days.length - 1]!.at(-1)!.push(entry);
    last = entry;
  }
  return days;
}

/** When a version was made, in words: "오늘 오후 3:31". */
export const versionWhen = (t: Words, language: string, at: Date) => `${dayLabel(t, language, at)} ${new Intl.DateTimeFormat(language, clockShape()).format(at)}`;

export function VersionDays(props: { t: Words; language: string; names: Record<string, string>; entries: Entry[]; shown: Entry | undefined; onChoose: (key: string) => void }) {
  const { t, language, names } = props;
  const clock = (when: Date) => new Intl.DateTimeFormat(language, clockShape()).format(when);
  return daysOf(props.entries).map((sittings) => (
    <section key={sittings[0]![0]!.key} className="m-history-day">
      <h3>{dayLabel(t, language, sittings[0]![0]!.at)}</h3>
      <div>
        {sittings.map((lines) => (
          <div key={lines[0]!.key} className="m-history-sitting">
            <p>{clock(lines[0]!.at)}</p>
            {lines.map((one) => (
              <button key={one.key} type="button" aria-current={one === props.shown} onClick={() => props.onChoose(one.key)}>
                <Avatar name={names[one.user] ?? ""} size={24} id={one.user || undefined} />
                <strong>{names[one.user] ?? ""}</strong>
                {one.said && <em>{t("commentAdded")}</em>}
                <span>{clock(one.at)}</span>
              </button>
            ))}
          </div>
        ))}
      </div>
    </section>
  ));
}

/** Esc closes a history — before the screen's own Esc (the conversation read),
 * and after whatever menu or window stands over it. Closed, the keys are back
 * at what it was opened from (paneKeys.ts). */
export function useEscCloses(onClose: () => void) {
  useKeysBack("history");
  const close = useRef(onClose);
  close.current = onClose;
  useEffect(() => {
    const keys = (event: KeyboardEvent) => {
      if (!fieldEscape(event) || event.defaultPrevented || event.shiftKey || event.metaKey || event.ctrlKey || event.altKey) return;
      if (document.querySelector(".m-menu-catch, .m-modal-back")) return;
      event.preventDefault();
      close.current();
    };
    window.addEventListener("keydown", keys, true);
    return () => window.removeEventListener("keydown", keys, true);
  }, []);
}
