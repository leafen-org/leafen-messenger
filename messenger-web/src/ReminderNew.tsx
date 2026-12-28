// A reminder of the reader's own words ("/" › "리마인더 설정"): the window for a time with what it is about
// under it, the caret there. Saved, by its button or Enter in the field, it is a to-do due then, as one added among
// the to-dos is; refused, the window stays with what was written and says why.
import { useRef, useState } from "react";

import { KEPT } from "./askShare";
import { Composer } from "./Composer";
import { CustomTime } from "./CustomTime";
import type { Person } from "./Frame";
import { useLive } from "./liveBus";
import type { Taken } from "./useBoxSend";
import { reminderWords, type useTodos } from "./useTodos";
import type { Words } from "./words";

type Shown = {
  t: Words;
  language: string;
  people: Person[];
  names: Record<string, string>;
  add: ReturnType<typeof useTodos>["add"];
  // Tells of it once set, with the way to the to-dos.
  say: (words: string, view: boolean) => void;
};

export function ReminderNew(props: Shown) {
  const [open, setOpen] = useState(false);
  useLive((event) => {
    if (event.type === "open_reminder") setOpen(true);
  });
  return open && <ReminderWindow {...props} onClose={() => setOpen(false)} />;
}

function ReminderWindow({ t, language, people, names, add, say, onClose }: Shown & { onClose: () => void }) {
  const take = useRef<(() => Taken) | null>(null);
  const [written, setWritten] = useState(false);
  const going = useRef(false);
  const set = async (title: string, due: Date): Promise<string | null> => {
    if (going.current) return KEPT;
    going.current = true;
    const made = await add({ title }, due);
    going.current = false;
    if (!made.ok) return made.why;
    onClose();
    say(reminderWords(t, language, due), true);
    return null;
  };
  const save = async (due: Date) => {
    const words = take.current?.() ?? "empty";
    if (typeof words === "string") return;
    const why = await set(words.text, due);
    if (why) words.restore(why);
  };
  return (
    <CustomTime
      t={t}
      language={language}
      title={t("reminderTitle")}
      reminder
      about={{
        written,
        field: (when) => (
          <Composer t={t} language={language} people={people} names={names} placeholder={t("reminderAbout")} takeRef={take} todo field opensToWrite
            onDraft={(text) => setWritten(text.trim() !== "")}
            onSend={async (text) => {
              const due = when();
              return due ? await set(text, due) : KEPT;
            }} />
        ),
      }}
      onClose={onClose}
      onPick={(due) => void save(due)}
    />
  );
}
